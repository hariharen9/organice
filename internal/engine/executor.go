package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/state"
)

// Executor executes an approved Plan with atomic file writes, strict verification,
// incremental undo journaling, and high-signal progress events.
type Executor struct {
	cfg     *config.Config
	history *state.History // optional; nil disables history persistence
	workers int
}

// NewExecutor creates an Executor. Passing a non-nil history enables crash-safe incremental journaling.
func NewExecutor(cfg *config.Config, history *state.History) *Executor {
	workers := cfg.Engine.Workers
	if workers < 1 {
		workers = 1
	}
	return &Executor{
		cfg:     cfg,
		history: history,
		workers: workers,
	}
}

// Execute runs plan (respecting plan.DryRun) and returns a complete ExecResult.
func (e *Executor) Execute(ctx context.Context, plan *Plan, emit func(ProgressEvent)) *ExecResult {
	started := time.Now()
	res := &ExecResult{
		TargetDir: plan.TargetDir,
		OutputDir: plan.OutputDir,
		DryRun:    plan.DryRun,
		MoveMode:  plan.MoveMode,
		StartedAt: started,
		Scanned:   len(plan.Items),
	}
	if plan.DryRun {
		res.Status = "dry_run"
	} else {
		res.Status = "completed"
	}
	if e.cfg.Engine.Verify && !plan.DryRun {
		if plan.MoveMode {
			res.VerifyMode = "size"
		} else {
			res.VerifyMode = "sha256"
		}
	}

	// Build list of actionable items.
	var actionable []PlanItem
	var skippedResults []ExecItemResult
	var totalBytes int64
	for _, it := range plan.Items {
		if it.UserSkipped || it.Action == ActionSkip {
			skippedResults = append(skippedResults, ExecItemResult{Item: it, Executed: false, VerifyMode: "none"})
			res.Skipped++
			continue
		}
		if it.Action == ActionDedupSkip {
			skippedResults = append(skippedResults, ExecItemResult{Item: it, Executed: false, VerifyMode: "none"})
			res.Duplicates++
			res.Skipped++
			continue
		}
		actionable = append(actionable, it)
		totalBytes += it.Size
	}
	res.TotalBytes = totalBytes

	if len(actionable) == 0 || plan.DryRun {
		for _, it := range actionable {
			if it.IsDuplicate {
				res.Duplicates++
				res.SavedBytes += it.Size
			} else {
				res.Organized++
			}
			if it.CollisionRenamed {
				res.Collisions++
			}
			skippedResults = append(skippedResults, ExecItemResult{Item: it, Executed: false, VerifyMode: "none"})
		}
		res.Items = skippedResults
		res.CompletedAt = time.Now()
		res.Duration = res.CompletedAt.Sub(started)
		if emit != nil {
			emit(ProgressEvent{
				Phase:      PhaseDone,
				TotalFiles: len(actionable),
				Done:       len(actionable),
				BytesDone:  totalBytes,
				BytesTotal: totalBytes,
				Important:  true,
				Timestamp:  time.Now(),
			})
		}
		return res
	}

	// Create undo session upfront for crash-safe incremental journaling.
	var session *state.Session
	var histMu sync.Mutex
	createdDirSet := make(map[string]bool)
	var createdDirs []string

	if e.history != nil {
		session = e.history.NewSession(plan.TargetDir, plan.OutputDir, false, plan.MoveMode, plan.Recursive, plan.DedupMode)
		res.SessionID = session.ID
		_ = e.history.SaveSession(session)
	}

	// Ensure a directory exists and record any directories created specifically by this run.
	ensureDir := func(dir string) error {
		dir = filepath.Clean(dir)
		histMu.Lock()
		defer histMu.Unlock()
		if _, err := os.Stat(dir); err == nil {
			return nil
		}
		// Walk upward to find which ancestor directories don't exist yet.
		var missing []string
		curr := dir
		for {
			if _, err := os.Stat(curr); err == nil {
				break
			}
			missing = append(missing, curr)
			parent := filepath.Dir(curr)
			if parent == curr {
				break
			}
			curr = parent
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for _, m := range missing {
			if !createdDirSet[m] {
				createdDirSet[m] = true
				createdDirs = append(createdDirs, m)
			}
		}
		return nil
	}

	// Stage 1: Execute file operations concurrently.
	var execDone atomic.Int64
	var bytesDone atomic.Int64
	var errCount atomic.Int64
	var errMu sync.Mutex
	var opErrors []OpError
	recordErr := func(oe OpError) {
		errCount.Add(1)
		errMu.Lock()
		opErrors = append(opErrors, oe)
		errMu.Unlock()
	}

	flushCounter := 0
	recordJournal := func(entry state.HistoryEntry) {
		if session == nil {
			return
		}
		histMu.Lock()
		session.Entries = append(session.Entries, entry)
		session.CreatedDirs = append([]string(nil), createdDirs...)
		flushCounter++
		shouldFlush := flushCounter%50 == 0
		histMu.Unlock()
		if shouldFlush {
			_ = e.history.SaveSession(session)
		}
	}

	execIn := make(chan PlanItem, e.workers*2)
	execPool := NewWorkerPool[PlanItem, ExecItemResult](
		"executor",
		e.workers,
		func(ctx context.Context, it PlanItem) (ExecItemResult, error) {
			ir := ExecItemResult{Item: it}
			opErr := executeItem(it, ensureDir)
			if opErr != nil {
				ir.Error = opErr
				recordErr(*opErr)
				if emit != nil {
					emit(ProgressEvent{
						Phase:      PhaseExecuting,
						FileName:   it.Name,
						Category:   it.Category,
						Action:     it.Action,
						Status:     "error",
						Detail:     opErr.Msg,
						TotalFiles: len(actionable),
						Done:       int(execDone.Add(1)),
						Errors:     int(errCount.Load()),
						BytesDone:  bytesDone.Load(),
						BytesTotal: totalBytes,
						Important:  true,
						Timestamp:  time.Now(),
					})
				}
				return ir, nil
			}

			ir.Executed = true
			bDone := bytesDone.Add(it.Size)
			done := int(execDone.Add(1))

			recordJournal(state.HistoryEntry{
				Source:           it.Path,
				Destination:      it.Destination,
				Category:         it.Category,
				Operation:        string(it.Action),
				Method:           it.Method,
				Reason:           it.Reason,
				SHA256:           it.SHA256,
				DuplicateOf:      it.DuplicateSource,
				CollisionRenamed: it.CollisionRenamed,
				IsDir:            it.IsDir,
				Size:             it.Size,
				Status:           "done",
			})

			status := "ok"
			if it.IsDuplicate {
				status = "dup"
			} else if it.CollisionRenamed {
				status = "collision"
			}

			if emit != nil {
				emit(ProgressEvent{
					Phase:      PhaseExecuting,
					FileName:   it.Name,
					Category:   it.Category,
					Method:     it.Method,
					Action:     it.Action,
					Status:     status,
					TotalFiles: len(actionable),
					Done:       done,
					Errors:     int(errCount.Load()),
					BytesDone:  bDone,
					BytesTotal: totalBytes,
					Timestamp:  time.Now(),
				})
			}

			return ir, nil
		},
		nil,
	)

	execOut := execPool.Run(ctx, execIn)
	go func() {
		defer close(execIn)
		for _, it := range actionable {
			select {
			case execIn <- it:
			case <-ctx.Done():
				return
			}
		}
	}()

	execResults := make([]ExecItemResult, 0, len(actionable))
	for ir := range execOut {
		execResults = append(execResults, ir)
	}

	// Stage 2: Verify executed items (if enabled and not cancelled).
	if e.cfg.Engine.Verify && ctx.Err() == nil {
		verifier := NewVerifier(false)
		var verDone atomic.Int64
		verifyTotal := 0
		for _, ir := range execResults {
			if ir.Executed {
				verifyTotal++
			}
		}

		verIn := make(chan int, e.workers*2)
		verPool := NewWorkerPool[int, struct{}](
			"verifier",
			e.workers,
			func(ctx context.Context, idx int) (struct{}, error) {
				ir := &execResults[idx]
				mode, err := verifier.Verify(ctx, ir.Item)
				ir.VerifyMode = mode
				if err != nil {
					oe := newOpError("verify", ir.Item.Path, mode, err)
					ir.Error = &oe
					recordErr(oe)
				} else {
					ir.Verified = true
				}
				done := int(verDone.Add(1))
				if emit != nil {
					st := "ok"
					detail := mode
					if err != nil {
						st = "error"
						detail = err.Error()
					}
					emit(ProgressEvent{
						Phase:      PhaseVerifying,
						FileName:   ir.Item.Name,
						Category:   ir.Item.Category,
						Status:     st,
						Detail:     detail,
						TotalFiles: verifyTotal,
						Done:       done,
						Errors:     int(errCount.Load()),
						BytesDone:  totalBytes,
						BytesTotal: totalBytes,
						Important:  err != nil,
						Timestamp:  time.Now(),
					})
				}
				return struct{}{}, nil
			},
			nil,
		)

		verOut := verPool.Run(ctx, verIn)
		go func() {
			defer close(verIn)
			for i, ir := range execResults {
				if !ir.Executed {
					continue
				}
				select {
				case verIn <- i:
				case <-ctx.Done():
					return
				}
			}
		}()
		for range verOut {
		}
	}

	// Tally final results.
	methodCounts := make(map[string]int)
	verifiedMap := make(map[string]bool, len(execResults))
	for _, ir := range execResults {
		if ir.Error != nil {
			res.Errors++
			if ir.Item.Action != ActionSkip && ir.Executed {
				res.VerifyFails++
			}
		}
		if ir.Executed {
			methodCounts[ir.Item.Method]++
			if ir.Item.IsDuplicate {
				res.Duplicates++
				res.SavedBytes += ir.Item.Size
			} else {
				res.Organized++
			}
			if ir.Item.CollisionRenamed {
				res.Collisions++
			}
			if ir.Verified {
				res.Verified++
				verifiedMap[ir.Item.Path+"|"+ir.Item.Destination] = true
			}
		}
	}

	res.Items = append(skippedResults, execResults...)
	res.ErrorList = opErrors
	res.CreatedDirs = createdDirs
	res.CompletedAt = time.Now()
	res.Duration = res.CompletedAt.Sub(started)

	switch {
	case ctx.Err() != nil:
		res.Status = "cancelled"
	case res.Errors > 0:
		res.Status = "partial"
	default:
		res.Status = "completed"
	}

	// Finalize undo session with exact verified flags & summary.
	if session != nil {
		histMu.Lock()
		for i := range session.Entries {
			k := session.Entries[i].Source + "|" + session.Entries[i].Destination
			if verifiedMap[k] {
				session.Entries[i].Verified = true
			}
		}
		session.CreatedDirs = append([]string(nil), createdDirs...)
		session.CompletedAt = res.CompletedAt
		session.DurationMs = res.Duration.Milliseconds()
		session.Status = res.Status
		session.Summary = state.SessionSummary{
			Scanned:      res.Scanned,
			Organized:    res.Organized,
			Duplicates:   res.Duplicates,
			Collisions:   res.Collisions,
			Verified:     res.Verified,
			Skipped:      res.Skipped,
			Errors:       res.Errors,
			TotalBytes:   res.TotalBytes,
			MethodCounts: methodCounts,
		}
		histMu.Unlock()
		_ = e.history.SaveSession(session)
	}

	if emit != nil {
		emit(ProgressEvent{
			Phase:      PhaseDone,
			TotalFiles: len(actionable),
			Done:       len(actionable),
			Errors:     res.Errors,
			BytesDone:  bytesDone.Load(),
			BytesTotal: totalBytes,
			Important:  true,
			Timestamp:  time.Now(),
		})
	}

	return res
}

func executeItem(it PlanItem, ensureDir func(string) error) *OpError {
	switch it.Action {
	case ActionCopy:
		if err := ensureDir(filepath.Dir(it.Destination)); err != nil {
			oe := newOpError("execute", it.Path, "mkdir", err)
			return &oe
		}
		if it.IsDir {
			if err := CopyDirAtomic(it.Path, it.Destination); err != nil {
				oe := newOpError("execute", it.Path, "copy_dir", err)
				return &oe
			}
			return nil
		}
		if err := CopyFileSafe(it.Path, it.Destination); err != nil {
			oe := newOpError("execute", it.Path, "copy", err)
			return &oe
		}
		return nil

	case ActionMove, ActionDedupMove:
		if err := ensureDir(filepath.Dir(it.Destination)); err != nil {
			oe := newOpError("execute", it.Path, "mkdir", err)
			return &oe
		}
		if it.IsDir {
			if err := MoveDir(it.Path, it.Destination); err != nil {
				oe := newOpError("execute", it.Path, "move_dir", err)
				return &oe
			}
			return nil
		}
		if err := MoveFile(it.Path, it.Destination); err != nil {
			oe := newOpError("execute", it.Path, "move", err)
			return &oe
		}
		return nil

	case ActionDedupSymlink:
		if runtime.GOOS == "windows" {
			oe := newOpError("execute", it.Path, "dedup_symlink",
				fmt.Errorf("symlink dedup is not supported on Windows without elevated privileges; use dedup: \"move\" or \"skip\""))
			return &oe
		}
		if err := os.Remove(it.Path); err != nil {
			oe := newOpError("execute", it.Path, "remove_dup", err)
			return &oe
		}
		if err := os.Symlink(it.DuplicateOf, it.Path); err != nil {
			oe := newOpError("execute", it.Path, "symlink", err)
			return &oe
		}
		return nil
	}

	return nil
}

// DeleteOriginalsResult reports the outcome of post-copy original cleanup.
type DeleteOriginalsResult struct {
	Deleted int
	Skipped int
	Errors  []OpError
}

// DeleteOriginalsAfterCopy safely removes originals for verified copy operations ONLY,
// and immediately updates those history entries to DeletedOriginal=true so undo restores
// instead of deleting the only remaining copy!
func DeleteOriginalsAfterCopy(execRes *ExecResult, history *state.History) DeleteOriginalsResult {
	var out DeleteOriginalsResult
	if execRes == nil || execRes.DryRun || execRes.MoveMode {
		return out
	}

	var session *state.Session
	if history != nil && execRes.SessionID != "" {
		session = history.FindSession(execRes.SessionID)
	}

	deletedKeys := make(map[string]bool)

	for _, ir := range execRes.Items {
		if !ir.Executed || ir.Item.Action != ActionCopy || ir.Error != nil {
			continue
		}
		// Refuse to delete original unless destination exists AND verification passed (when enabled).
		if execRes.VerifyMode != "" && !ir.Verified {
			out.Skipped++
			continue
		}
		if _, err := os.Stat(ir.Item.Destination); err != nil {
			out.Skipped++
			continue
		}
		var rmErr error
		if ir.Item.IsDir {
			rmErr = os.RemoveAll(ir.Item.Path)
		} else {
			rmErr = os.Remove(ir.Item.Path)
		}
		if rmErr != nil {
			out.Errors = append(out.Errors, newOpError("cleanup", ir.Item.Path, "delete_original", rmErr))
			continue
		}
		out.Deleted++
		deletedKeys[ir.Item.Path+"|"+ir.Item.Destination] = true
	}

	if session != nil && len(deletedKeys) > 0 {
		for i := range session.Entries {
			k := session.Entries[i].Source + "|" + session.Entries[i].Destination
			if deletedKeys[k] {
				session.Entries[i].DeletedOriginal = true
			}
		}
		_ = history.SaveSession(session)
	}

	return out
}
