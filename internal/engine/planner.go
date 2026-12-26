package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
)

// DestinationRegistry atomically reserves unique destination paths across concurrent planners
// and checks existing files on disk to eliminate collision races completely.
type DestinationRegistry struct {
	mu       sync.Mutex
	reserved map[string]bool
}

// NewDestinationRegistry creates an empty path reservation registry.
func NewDestinationRegistry() *DestinationRegistry {
	return &DestinationRegistry{
		reserved: make(map[string]bool),
	}
}

// Reserve returns a unique path in dir for filename, checking both disk and in-memory reservations.
func (r *DestinationRegistry) Reserve(dir, filename string) (dst string, renamed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	candidate := filepath.Join(dir, filename)
	key := normKey(candidate)
	if !r.reserved[key] && !pathExists(candidate) {
		r.reserved[key] = true
		return candidate, false
	}

	base, ext := splitBaseExt(filename)
	for i := 1; i <= 99999; i++ {
		alt := filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, i, ext))
		k := normKey(alt)
		if !r.reserved[k] && !pathExists(alt) {
			r.reserved[k] = true
			return alt, true
		}
	}

	fallback := filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, time.Now().UnixNano(), ext))
	r.reserved[normKey(fallback)] = true
	return fallback, true
}

func normKey(p string) string {
	return strings.ToLower(filepath.Clean(p))
}

func pathExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// AIStatusProvider optionally reports live AI telemetry.
type AIStatusProvider interface {
	Classifier
	CallsMade() int
	CacheHits() int
	SaveCache() error
}

// Planner builds a complete, inspectable Plan without modifying any files on disk.
type Planner struct {
	cfg        *config.Config
	targetDir  string
	outputDir  string
	classifier Classifier
	aiStatus   string
	aiActive   bool
}

// PlannerOption configures Planner.
type PlannerOption func(*Planner)

// WithAIStatus sets the human-readable AI readiness banner for the Plan.
func WithAIStatus(active bool, status string) PlannerOption {
	return func(p *Planner) {
		p.aiActive = active
		p.aiStatus = status
	}
}

// NewPlanner creates a zero-mutation Planner.
func NewPlanner(cfg *config.Config, targetDir, outputDir string, classifier Classifier, opts ...PlannerOption) *Planner {
	if outputDir == "" {
		outputDir = targetDir
	}
	p := &Planner{
		cfg:        cfg,
		targetDir:  filepath.Clean(targetDir),
		outputDir:  filepath.Clean(outputDir),
		classifier: classifier,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Build executes Scan -> Categorize -> Two-Phase Dedup -> Destination Reservation.
// No files are created, copied, moved, or deleted during Build.
func (p *Planner) Build(ctx context.Context, emit func(ProgressEvent)) *Plan {
	start := time.Now()

	plan := &Plan{
		TargetDir: p.targetDir,
		OutputDir: p.outputDir,
		MoveMode:  p.cfg.Engine.MoveMode,
		Recursive: p.cfg.Engine.Recursive,
		DryRun:    p.cfg.Engine.DryRun,
		DedupMode: p.cfg.Engine.DedupMode,
		Template:  p.cfg.Engine.Template,
		AIActive:  p.aiActive,
		AIStatus:  p.aiStatus,
		CreatedAt: start,
	}

	workers := p.cfg.Engine.Workers
	if workers < 1 {
		workers = 1
	}

	// Stage 1: Scan
	scanner := NewScanner(p.cfg, p.targetDir, p.outputDir, p.cfg.Engine.Recursive)
	files, scanWarnings := scanner.ScanAll(ctx, emit)
	plan.Warnings = append(plan.Warnings, scanWarnings...)

	total := len(files)
	if total == 0 {
		plan.PlanDuration = time.Since(start)
		plan.RecomputeSummary()
		if emit != nil {
			emit(ProgressEvent{Phase: PhasePlanReady, Important: true, Timestamp: time.Now()})
		}
		return plan
	}

	// Stage 2: Categorize (parallel worker pool; AI runs only for ambiguous files)
	cat := NewCategorizer(p.cfg, p.classifier)
	var catDone atomic.Int64
	type catPair struct {
		idx int
		fi  FileInfo
		dec Decision
	}

	catIn := make(chan struct {
		idx int
		fi  FileInfo
	}, workers*2)

	catPool := NewWorkerPool(
		"categorizer",
		workers,
		func(ctx context.Context, item struct {
			idx int
			fi  FileInfo
		}) (catPair, error) {
			dec := cat.Categorize(ctx, item.fi)
			done := int(catDone.Add(1))
			if emit != nil {
				ev := ProgressEvent{
					Phase:      PhaseCategorizing,
					FileName:   item.fi.Name,
					Category:   dec.Category,
					Method:     dec.Method,
					TotalFiles: total,
					Done:       done,
					Timestamp:  time.Now(),
				}
				if sp, ok := p.classifier.(AIStatusProvider); ok {
					ev.AICalls = sp.CallsMade()
					ev.AICacheHits = sp.CacheHits()
				}
				emit(ev)
			}
			return catPair{idx: item.idx, fi: item.fi, dec: dec}, nil
		},
		nil,
	)

	catOut := catPool.Run(ctx, catIn)
	go func() {
		defer close(catIn)
		for i, fi := range files {
			select {
			case catIn <- struct {
				idx int
				fi  FileInfo
			}{idx: i, fi: fi}:
			case <-ctx.Done():
				return
			}
		}
	}()

	decisions := make([]Decision, total)
	for pair := range catOut {
		decisions[pair.idx] = pair.dec
	}

	// Persist AI classification cache if used.
	if sp, ok := p.classifier.(AIStatusProvider); ok {
		plan.AICalls = sp.CallsMade()
		plan.AICacheHits = sp.CacheHits()
		if err := sp.SaveCache(); err != nil {
			plan.Warnings = append(plan.Warnings, newOpError("ai_cache", "", "save", err))
		}
	}

	// Stage 3: Two-phase deterministic deduplication (zero disk writes!)
	dups, dedupWarnings := FindDuplicates(ctx, files, p.outputDir, p.cfg.Engine.DedupExisting, workers, emit)
	plan.Warnings = append(plan.Warnings, dedupWarnings...)

	// Stage 4: Reserve destinations deterministically.
	// Originals are ALWAYS reserved before duplicates so dedup_symlink targets the final path.
	registry := NewDestinationRegistry()
	finalDestBySource := make(map[string]string, total)

	defaultAction := ActionCopy
	if p.cfg.Engine.MoveMode {
		defaultAction = ActionMove
	}
	dedupAct := ParseDedupAction(p.cfg.Engine.DedupMode)

	items := make([]PlanItem, total)

	// Pass A: non-duplicates first.
	for i, fi := range files {
		dec := decisions[i]
		if _, isDup := dups[fi.Path]; isDup {
			continue
		}
		destDir := resolveTemplateDir(p.outputDir, p.cfg.Engine.Template, dec.Category, fi)
		dst, renamed := registry.Reserve(destDir, fi.Name)
		finalDestBySource[fi.Path] = dst

		reason := dec.Reason
		if renamed {
			reason = fmt.Sprintf("%s; renamed to avoid collision", reason)
		}
		items[i] = PlanItem{
			FileInfo: fi,
			Decision: Decision{
				Category:   dec.Category,
				Method:     dec.Method,
				Confidence: dec.Confidence,
				Reason:     reason,
				MIME:       dec.MIME,
				Label:      dec.Label,
				Cached:     dec.Cached,
			},
			Action:           defaultAction,
			Destination:      dst,
			IntendedName:     fi.Name,
			CollisionRenamed: renamed,
		}
	}

	// Pass B: duplicates.
	for i, fi := range files {
		dm, isDup := dups[fi.Path]
		if !isDup {
			continue
		}
		dec := decisions[i]

		// Determine where the kept original will reside after execution.
		origTarget := dm.DuplicateOf
		if p.cfg.Engine.MoveMode && !dm.IsExisting {
			if movedDst, ok := finalDestBySource[dm.DuplicateOf]; ok {
				origTarget = movedDst
			}
		}

		shortHash := dm.SHA256
		if len(shortHash) > 10 {
			shortHash = shortHash[:10]
		}
		reason := fmt.Sprintf("duplicate of %s (SHA-256: %s…)", filepath.Base(dm.DuplicateOf), shortHash)

		item := PlanItem{
			FileInfo: fi,
			Decision: Decision{
				Category:   "Duplicates",
				Method:     dec.Method,
				Confidence: 1.0,
				Reason:     reason,
				MIME:       dec.MIME,
				Label:      dec.Label,
			},
			IsDuplicate:     true,
			DuplicateOf:     origTarget,
			DuplicateSource: dm.DuplicateOf,
			SHA256:          dm.SHA256,
			IntendedName:    fi.Name,
		}

		switch dedupAct {
		case DedupMove:
			dupDir := filepath.Join(p.outputDir, "Duplicates")
			dst, renamed := registry.Reserve(dupDir, fi.Name)
			item.Action = ActionDedupMove
			item.Destination = dst
			item.CollisionRenamed = renamed
			if renamed {
				item.Reason += "; renamed to avoid collision"
			}
		case DedupSymlink:
			item.Action = ActionDedupSymlink
			item.Destination = origTarget
		case DedupSkip:
			item.Action = ActionDedupSkip
			item.Destination = ""
			item.Reason += "; skipped (left in place)"
		}

		items[i] = item
	}

	// Deterministic display order: category (Other/Duplicates/Directories last), then name.
	sort.SliceStable(items, func(i, j int) bool {
		ci, cj := catSortRank(items[i].Category), catSortRank(items[j].Category)
		if ci != cj {
			return ci < cj
		}
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})

	plan.Items = items
	plan.PlanDuration = time.Since(start)
	plan.RecomputeSummary()

	if emit != nil {
		emit(ProgressEvent{
			Phase:      PhasePlanReady,
			TotalFiles: total,
			Done:       total,
			Important:  true,
			Timestamp:  time.Now(),
		})
	}

	return plan
}

// RecomputeDestinations rebuilds all destination paths after interactive user edits
// (e.g., changing a file's category, toggling move/copy, or unskipping).
func (p *Plan) RecomputeDestinations() {
	registry := NewDestinationRegistry()
	finalDestBySource := make(map[string]string, len(p.Items))

	defaultAction := ActionCopy
	if p.MoveMode {
		defaultAction = ActionMove
	}
	dedupAct := ParseDedupAction(p.DedupMode)

	// Pass A: non-duplicates
	for i := range p.Items {
		it := &p.Items[i]
		if it.IsDuplicate {
			continue
		}
		if it.UserSkipped {
			it.Action = ActionSkip
			continue
		}
		it.Action = defaultAction
		dir := resolveTemplateDir(p.OutputDir, p.Template, it.Category, it.FileInfo)
		dst, renamed := registry.Reserve(dir, it.Name)
		it.Destination = dst
		it.CollisionRenamed = renamed
		finalDestBySource[it.Path] = dst
	}

	// Pass B: duplicates
	for i := range p.Items {
		it := &p.Items[i]
		if !it.IsDuplicate {
			continue
		}
		if it.UserSkipped {
			it.Action = ActionSkip
			continue
		}
		origTarget := it.DuplicateSource
		if p.MoveMode {
			if movedDst, ok := finalDestBySource[it.DuplicateSource]; ok {
				origTarget = movedDst
			}
		}
		it.DuplicateOf = origTarget
		switch dedupAct {
		case DedupMove:
			it.Action = ActionDedupMove
			dupDir := filepath.Join(p.OutputDir, "Duplicates")
			dst, renamed := registry.Reserve(dupDir, it.Name)
			it.Destination = dst
			it.CollisionRenamed = renamed
		case DedupSymlink:
			it.Action = ActionDedupSymlink
			it.Destination = origTarget
		case DedupSkip:
			it.Action = ActionDedupSkip
			it.Destination = ""
		}
	}

	p.RecomputeSummary()
}

func resolveTemplateDir(outputDir, tmpl, category string, fi FileInfo) string {
	safeCat := sanitizeSegment(category)
	if tmpl == "" {
		return filepath.Join(outputDir, safeCat)
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fi.Name)), ".")
	if ext == "" {
		ext = "no_ext"
	}

	rendered := tmpl
	rendered = strings.ReplaceAll(rendered, "{category}", safeCat)
	rendered = strings.ReplaceAll(rendered, "{year}", fi.ModTime.Format("2006"))
	rendered = strings.ReplaceAll(rendered, "{month}", fi.ModTime.Format("01"))
	rendered = strings.ReplaceAll(rendered, "{day}", fi.ModTime.Format("02"))
	rendered = strings.ReplaceAll(rendered, "{ext}", sanitizeSegment(ext))

	parts := strings.Split(strings.ReplaceAll(rendered, "\\", "/"), "/")
	cleanParts := []string{outputDir}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			continue
		}
		cleanParts = append(cleanParts, sanitizeSegment(part))
	}
	return filepath.Join(cleanParts...)
}

func sanitizeSegment(s string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_", ":", "_")
	out := strings.TrimSpace(replacer.Replace(s))
	if out == "" {
		return "Other"
	}
	return out
}

func catSortRank(cat string) int {
	switch cat {
	case "Duplicates":
		return 1
	case "Directories":
		return 2
	case "Other":
		return 3
	default:
		return 0
	}
}

// Compile-time check that ai.AIClassifier satisfies AIStatusProvider.
var _ AIStatusProvider = (*ai.AIClassifier)(nil)
