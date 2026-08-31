package engine

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/hariharen9/organice/internal/config"
)

// Pipeline orchestrates the Scanner → Categorizer → Copier → Verifier pipeline.
type Pipeline struct {
	cfg        *config.Config
	targetDir  string
	outputDir  string // optional separate output directory
	classifier Classifier
	dryRun     bool
	moveMode   bool
	workers    int
	dedup      bool
	recursive  bool
	logger     *slog.Logger

	// Stats
	totalScanned     atomic.Int64
	totalCategorized atomic.Int64
	totalCopied      atomic.Int64
	totalVerified    atomic.Int64
	totalErrors      atomic.Int64
	totalBytes       atomic.Int64
	totalDuplicates  atomic.Int64

	// Progress reporting
	progressCh chan ProgressEvent
	mu         sync.Mutex
	errors     []error
}

// PipelineResult contains the final results of a pipeline run.
type PipelineResult struct {
	Scanned       int
	Categorized   int
	Copied        int
	Verified      int
	Errors        int
	Duplicates    int
	TotalBytes    int64
	CopyResults   []CopyResult
	VerifyResults []VerifyResult
	ErrorList     []error
}

// NewPipeline creates a new processing pipeline.
func NewPipeline(cfg *config.Config, targetDir string, classifier Classifier, opts ...PipelineOption) *Pipeline {
	p := &Pipeline{
		cfg:        cfg,
		targetDir:  targetDir,
		outputDir:  targetDir, // default to same dir
		classifier: classifier,
		dryRun:     cfg.Engine.DryRun,
		moveMode:   cfg.Engine.MoveMode,
		workers:    cfg.Engine.Workers,
		dedup:      cfg.Engine.DedupMode != "skip",
		recursive:  cfg.Engine.Recursive,
		logger:     slog.Default(),
		progressCh: make(chan ProgressEvent, 256),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// PipelineOption is a functional option for Pipeline.
type PipelineOption func(*Pipeline)

// WithOutputDir sets a separate output directory.
func WithOutputDir(dir string) PipelineOption {
	return func(p *Pipeline) { p.outputDir = dir }
}

// WithLogger sets the logger for the pipeline.
func WithLogger(l *slog.Logger) PipelineOption {
	return func(p *Pipeline) { p.logger = l }
}

// ProgressChan returns the channel for receiving progress events.
func (p *Pipeline) ProgressChan() <-chan ProgressEvent {
	return p.progressCh
}

// Run executes the full pipeline and returns the result.
func (p *Pipeline) Run(ctx context.Context) *PipelineResult {
	defer close(p.progressCh)

	// Stage 1: Scan
	scanner := NewScanner(p.cfg, p.targetDir, p.recursive)
	scanCh := scanner.Scan(ctx, p.progressCh)

	// Collect scanned files (needed for total count and dedup)
	var scannedFiles []FileInfo
	for fi := range scanCh {
		scannedFiles = append(scannedFiles, fi)
		p.totalScanned.Add(1)
	}

	totalFiles := len(scannedFiles)
	if totalFiles == 0 {
		p.sendProgress(PhaseDone, "", "", 0, 0)
		return &PipelineResult{}
	}

	// Dedup pre-scan
	var dedupEngine *DedupEngine
	if p.dedup {
		dedupEngine = NewDedupEngine(
			ParseDedupAction(p.cfg.Engine.DedupMode),
			p.outputDir,
			p.dryRun,
		)
	}

	// Stage 2: Categorize (via worker pool)
	categorizer := NewCategorizer(p.cfg, p.classifier)
	catInputCh := make(chan FileInfo, p.workers*2)

	catPool := NewWorkerPool[FileInfo, CategorizedFile](
		"categorizer",
		p.workers,
		func(ctx context.Context, fi FileInfo) (CategorizedFile, error) {
			cf, err := categorizer.Categorize(ctx, fi)
			if err == nil {
				p.totalCategorized.Add(1)
				p.sendProgress(PhaseCategorizing, fi.Name, cf.Category, totalFiles,
					int(p.totalCategorized.Load()))
				if p.logger.Enabled(ctx, slog.LevelDebug) {
					p.logger.Debug("categorized", "file", fi.Name, "category", cf.Category, "method", cf.Method)
				}
			}
			return cf, err
		},
		func(fi FileInfo, err error) {
			p.totalErrors.Add(1)
			p.mu.Lock()
			p.errors = append(p.errors, err)
			p.mu.Unlock()
			p.logger.Error("categorize error", "file", fi.Name, "err", err)
		},
	)

	categorizedCh := catPool.Run(ctx, catInputCh)

	// Feed scanned files to categorizer
	go func() {
		defer close(catInputCh)
		for _, fi := range scannedFiles {
			select {
			case catInputCh <- fi:
			case <-ctx.Done():
				return
			}
		}
	}()

	// Collect categorized files (need to filter dups before copy)
	var categorizedFiles []CategorizedFile
	for cf := range categorizedCh {
		// Dedup check
		if dedupEngine != nil && !cf.IsDir {
			result, err := dedupEngine.Check(ctx, cf)
			if err != nil {
				p.logger.Error("dedup error", "file", cf.Name, "err", err)
			}
			if result != nil && result.IsDup {
				p.totalDuplicates.Add(1)
				continue // Skip this duplicate
			}
		}
		categorizedFiles = append(categorizedFiles, cf)
	}

	// Stage 3: Copy (via worker pool)
	copier := NewCopier(p.cfg, p.targetDir, p.outputDir, p.dryRun, p.moveMode)
	copyInputCh := make(chan CategorizedFile, p.workers*2)

	copyPool := NewWorkerPool[CategorizedFile, CopyResult](
		"copier",
		p.workers,
		func(ctx context.Context, cf CategorizedFile) (CopyResult, error) {
			result, err := copier.Copy(ctx, cf)
			if err == nil {
				p.totalCopied.Add(1)
				p.totalBytes.Add(cf.Size)
				p.sendProgress(PhaseCopying, cf.Name, cf.Category, len(categorizedFiles),
					int(p.totalCopied.Load()))
				if p.logger.Enabled(ctx, slog.LevelDebug) {
					p.logger.Debug("copied", "file", cf.Name, "dst", result.Destination)
				}
			}
			return result, err
		},
		func(cf CategorizedFile, err error) {
			p.totalErrors.Add(1)
			p.mu.Lock()
			p.errors = append(p.errors, err)
			p.mu.Unlock()
			p.logger.Error("copy error", "file", cf.Name, "err", err)
		},
	)

	copyResultCh := copyPool.Run(ctx, copyInputCh)

	// Feed categorized files to copier
	go func() {
		defer close(copyInputCh)
		for _, cf := range categorizedFiles {
			select {
			case copyInputCh <- cf:
			case <-ctx.Done():
				return
			}
		}
	}()

	// Collect copy results for verification
	var copyResults []CopyResult
	for cr := range copyResultCh {
		copyResults = append(copyResults, cr)
	}

	// Stage 4: Verify (via worker pool, if enabled)
	var verifyResults []VerifyResult
	if p.cfg.Engine.Verify && !p.dryRun {
		verifier := NewVerifier(p.dryRun, p.moveMode)
		verifyInputCh := make(chan CopyResult, p.workers*2)

		verifyPool := NewWorkerPool[CopyResult, VerifyResult](
			"verifier",
			p.workers,
			func(ctx context.Context, cr CopyResult) (VerifyResult, error) {
				vr, err := verifier.Verify(ctx, cr)
				if err == nil {
					p.totalVerified.Add(1)
					p.sendProgress(PhaseVerifying, cr.SourceName, cr.Category, len(copyResults),
						int(p.totalVerified.Load()))
				}
				return vr, err
			},
			func(cr CopyResult, err error) {
				p.totalErrors.Add(1)
				p.mu.Lock()
				p.errors = append(p.errors, err)
				p.mu.Unlock()
				p.logger.Error("verify error", "file", cr.SourceName, "err", err)
			},
		)

		verifyResultCh := verifyPool.Run(ctx, verifyInputCh)

		go func() {
			defer close(verifyInputCh)
			for _, cr := range copyResults {
				select {
				case verifyInputCh <- cr:
				case <-ctx.Done():
					return
				}
			}
		}()

		for vr := range verifyResultCh {
			verifyResults = append(verifyResults, vr)
		}
	}

	p.sendProgress(PhaseDone, "", "", totalFiles, totalFiles)

	return &PipelineResult{
		Scanned:       int(p.totalScanned.Load()),
		Categorized:   len(categorizedFiles),
		Copied:        int(p.totalCopied.Load()),
		Verified:      int(p.totalVerified.Load()),
		Errors:        int(p.totalErrors.Load()),
		Duplicates:    int(p.totalDuplicates.Load()),
		TotalBytes:    p.totalBytes.Load(),
		CopyResults:   copyResults,
		VerifyResults: verifyResults,
		ErrorList:     p.errors,
	}
}

// sendProgress sends a progress event in a non-blocking manner.
// Events are dropped if the buffer is full — progress accuracy is not critical.
func (p *Pipeline) sendProgress(phase Phase, fileName, category string, total, done int) {
	ev := ProgressEvent{
		Phase:      phase,
		FileName:   fileName,
		Category:   category,
		TotalFiles: total,
		Done:       done,
		Errors:     int(p.totalErrors.Load()),
		BytesDone:  p.totalBytes.Load(),
	}
	select {
	case p.progressCh <- ev:
	default:
		// Buffer full — drop this event to prevent pipeline stall
	}
}
