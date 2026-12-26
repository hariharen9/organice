package state

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// UndoOptions controls which session to undo and how.
type UndoOptions struct {
	SessionID string
	DryRun    bool
}

// UndoResult contains the outcome of an undo operation.
type UndoResult struct {
	Restored     int
	Removed      int
	Skipped      int
	RemovedDirs  int
	SessionKept  bool // true if session stayed in history due to partial errors
	Errors       []error
	Session      *Session
	Actions      []string
}

// Undo reverses the most recent session from ~/.organice/history.json.
func Undo(dryRun bool) (*UndoResult, error) {
	return UndoWithOptions(UndoOptions{DryRun: dryRun})
}

// UndoWithOptions reverses the specified (or latest) session from ~/.organice/history.json.
func UndoWithOptions(opts UndoOptions) (*UndoResult, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	return UndoAt(dir, opts)
}

// UndoAt reverses a session stored in historyDir/history.json.
func UndoAt(historyDir string, opts UndoOptions) (*UndoResult, error) {
	history, err := NewHistoryAt(historyDir)
	if err != nil {
		return nil, fmt.Errorf("loading history: %w", err)
	}

	var session *Session
	if opts.SessionID != "" {
		session = history.FindSession(opts.SessionID)
		if session == nil {
			return nil, fmt.Errorf("session %q not found — run 'organice sessions' to list recorded sessions", opts.SessionID)
		}
	} else {
		session = history.LatestSession()
		if session == nil {
			return nil, fmt.Errorf("no sessions to undo — nothing has been organized yet")
		}
	}

	result := &UndoResult{Session: session}

	// Process entries in reverse order (last operation first).
	for i := len(session.Entries) - 1; i >= 0; i-- {
		entry := &session.Entries[i]

		if entry.Status == "undone" || entry.Status == "failed" {
			result.Skipped++
			continue
		}

		if opts.DryRun {
			desc := describeUndoAction(*entry)
			result.Actions = append(result.Actions, desc)
			if entry.Operation == "dedup_skip" {
				result.Skipped++
			} else {
				result.Restored++
			}
			continue
		}

		if err := undoEntry(entry, result); err != nil {
			result.Errors = append(result.Errors, fmt.Errorf("undoing %s: %w", filepath.Base(entry.Source), err))
			continue
		}
		entry.Status = "undone"
	}

	if opts.DryRun {
		return result, nil
	}

	// Clean only empty directories that Organice recorded creating (deepest first).
	if len(session.CreatedDirs) > 0 {
		result.RemovedDirs = cleanCreatedDirs(session.CreatedDirs)
	} else {
		// Backward compatibility for sessions created before CreatedDirs existed.
		baseDir := session.OutputDir
		if baseDir == "" {
			baseDir = session.TargetDir
		}
		if baseDir != "" {
			result.RemovedDirs = cleanEmptyCategoryDirs(baseDir, session.Entries)
		}
	}

	// Only remove the session if every entry succeeded; otherwise keep it for retry.
	if len(result.Errors) > 0 {
		session.Status = "partial"
		result.SessionKept = true
		if saveErr := history.SaveSession(session); saveErr != nil {
			result.Errors = append(result.Errors, fmt.Errorf("updating session after partial undo: %w", saveErr))
		}
	} else {
		if removeErr := history.RemoveSession(session.ID); removeErr != nil {
			result.Errors = append(result.Errors, fmt.Errorf("removing session from history: %w", removeErr))
		}
	}

	return result, nil
}

func describeUndoAction(entry HistoryEntry) string {
	switch entry.Operation {
	case "copy":
		if entry.DeletedOriginal {
			return fmt.Sprintf("restore (move) %s -> %s", entry.Destination, entry.Source)
		}
		return fmt.Sprintf("remove copy %s", entry.Destination)
	case "move", "dedup_move":
		return fmt.Sprintf("restore (move) %s -> %s", entry.Destination, entry.Source)
	case "dedup_symlink":
		return fmt.Sprintf("remove symlink %s", entry.Source)
	case "dedup_skip":
		return fmt.Sprintf("skip (no change) %s", entry.Source)
	default:
		return fmt.Sprintf("unknown (%s) %s", entry.Operation, entry.Source)
	}
}

func undoEntry(entry *HistoryEntry, result *UndoResult) error {
	switch entry.Operation {
	case "copy":
		if entry.Destination == "" {
			result.Skipped++
			return nil
		}
		if _, err := os.Lstat(entry.Destination); os.IsNotExist(err) {
			result.Skipped++
			return nil
		}
		// Critical safety: if the original was deleted after copy, restore it by moving back!
		if entry.DeletedOriginal {
			if err := moveBack(entry.Destination, entry.Source, entry.IsDir); err != nil {
				return err
			}
			result.Restored++
			return nil
		}
		if err := os.RemoveAll(entry.Destination); err != nil {
			return fmt.Errorf("removing copy at %s: %w", entry.Destination, err)
		}
		result.Removed++
		result.Restored++

	case "move", "dedup_move":
		if entry.Destination == "" {
			result.Skipped++
			return nil
		}
		if _, err := os.Lstat(entry.Destination); os.IsNotExist(err) {
			result.Skipped++
			return nil
		}
		if err := moveBack(entry.Destination, entry.Source, entry.IsDir); err != nil {
			return err
		}
		result.Restored++

	case "dedup_symlink":
		info, err := os.Lstat(entry.Source)
		if os.IsNotExist(err) {
			result.Skipped++
			return nil
		}
		if err != nil {
			return fmt.Errorf("stat symlink at %s: %w", entry.Source, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("refusing to remove %s: no longer a symlink", entry.Source)
		}
		if err := os.Remove(entry.Source); err != nil {
			return fmt.Errorf("removing symlink at %s: %w", entry.Source, err)
		}
		result.Removed++
		result.Restored++

	case "dedup_skip":
		result.Skipped++

	default:
		return fmt.Errorf("unknown operation type: %s", entry.Operation)
	}
	return nil
}

// moveBack moves a file or directory from dst back to src without overwriting src.
// Uses streaming atomic copy for cross-device fallback so large files never fill RAM.
func moveBack(dst, src string, isDir bool) error {
	srcDir := filepath.Dir(src)
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return fmt.Errorf("creating original directory: %w", err)
	}

	if _, err := os.Lstat(src); err == nil {
		return fmt.Errorf("original location already occupied: %s", src)
	}

	// Fast path: same-filesystem atomic rename.
	if err := os.Rename(dst, src); err == nil {
		return nil
	}

	// Cross-device streaming fallback.
	if isDir {
		if err := copyDirStreaming(dst, src); err != nil {
			return fmt.Errorf("cross-device directory restore: %w", err)
		}
		return os.RemoveAll(dst)
	}

	if err := copyFileStreaming(dst, src); err != nil {
		return fmt.Errorf("cross-device file restore: %w", err)
	}
	return os.Remove(dst)
}

func copyFileStreaming(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	info, err := srcFile.Stat()
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".organice-undo-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, srcFile); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpPath, info.Mode())
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	ok = true
	return nil
}

func copyDirStreaming(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, info.Mode()); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sp := filepath.Join(src, entry.Name())
		dp := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDirStreaming(sp, dp); err != nil {
				return err
			}
		} else {
			if err := copyFileStreaming(sp, dp); err != nil {
				return err
			}
		}
	}
	return nil
}

// cleanCreatedDirs removes empty directories that Organice created, deepest path first.
func cleanCreatedDirs(dirs []string) int {
	sorted := append([]string(nil), dirs...)
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i]) > len(sorted[j])
	})

	removed := 0
	for _, d := range sorted {
		entries, err := os.ReadDir(d)
		if err != nil || len(entries) != 0 {
			continue
		}
		if err := os.Remove(d); err == nil {
			removed++
		}
	}
	return removed
}

// cleanEmptyCategoryDirs is used only for legacy sessions missing CreatedDirs.
func cleanEmptyCategoryDirs(baseDir string, entries []HistoryEntry) int {
	seen := make(map[string]bool)
	for _, e := range entries {
		if e.Destination == "" {
			continue
		}
		dir := filepath.Dir(e.Destination)
		if strings.HasPrefix(filepath.Clean(dir), filepath.Clean(baseDir)+string(os.PathSeparator)) {
			seen[dir] = true
		}
	}
	dirs := make([]string, 0, len(seen))
	for d := range seen {
		dirs = append(dirs, d)
	}
	return cleanCreatedDirs(dirs)
}
