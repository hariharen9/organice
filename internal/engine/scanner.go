package engine

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hariharen9/organice/internal/config"
)

// alwaysSkipHidden prevents walking VCS/IDE/system hidden directories even when include_hidden=true.
var alwaysSkipHidden = map[string]bool{
	".git":      true,
	".svn":      true,
	".hg":       true,
	".DS_Store": true,
	".organice": true,
	".vscode":   true,
	".idea":     true,
}

// Scanner walks targetDir and returns discovered FileInfo items plus any non-fatal warnings.
type Scanner struct {
	cfg       *config.Config
	targetDir string
	outputDir string
	recursive bool
	logger    *slog.Logger
}

// NewScanner creates a Scanner that safely skips outputDir (if nested inside targetDir)
// and previously created category folders.
func NewScanner(cfg *config.Config, targetDir, outputDir string, recursive bool) *Scanner {
	if outputDir == "" {
		outputDir = targetDir
	}
	return &Scanner{
		cfg:       cfg,
		targetDir: filepath.Clean(targetDir),
		outputDir: filepath.Clean(outputDir),
		recursive: recursive,
		logger:    slog.Default(),
	}
}

// ScanAll walks targetDir synchronously (emitting progress events) and returns discovered items and warnings.
func (s *Scanner) ScanAll(ctx context.Context, emit func(ProgressEvent)) ([]FileInfo, []OpError) {
	var items []FileInfo
	var warnings []OpError

	categoryFolders := make(map[string]bool, len(s.cfg.Categories)+4)
	for name := range s.cfg.Categories {
		categoryFolders[name] = true
	}
	for _, r := range s.cfg.Rules {
		if r.Category != "" {
			categoryFolders[r.Category] = true
		}
	}
	categoryFolders["Other"] = true
	categoryFolders["Duplicates"] = true
	categoryFolders["Directories"] = true

	// Skip outputDir if it is strictly inside targetDir (prevents self-recursion).
	skipOutputDir := ""
	if s.outputDir != s.targetDir {
		if rel, err := filepath.Rel(s.targetDir, s.outputDir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			skipOutputDir = s.outputDir
		}
	}

	err := filepath.WalkDir(s.targetDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			warnings = append(warnings, newOpError("scan", path, "walk", walkErr))
			s.logger.Debug("scan error", "path", path, "err", walkErr)
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		cleanPath := filepath.Clean(path)
		if cleanPath == s.targetDir {
			return nil
		}

		if skipOutputDir != "" && (cleanPath == skipOutputDir || strings.HasPrefix(cleanPath, skipOutputDir+string(os.PathSeparator))) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		name := d.Name()

		// Always skip VCS/IDE/internal dirs & temp files.
		if alwaysSkipHidden[name] || strings.HasPrefix(name, ".organice-tmp-") || strings.HasPrefix(name, ".organice-dir-") || strings.HasPrefix(name, ".history-tmp-") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip dotfiles unless user opted into include_hidden.
		if strings.HasPrefix(name, ".") && !s.cfg.Engine.IncludeHidden {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Respect ignore / exclude patterns.
		if s.cfg.IsIgnored(name) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		rel, _ := filepath.Rel(s.targetDir, cleanPath)
		depth := len(strings.Split(rel, string(os.PathSeparator)))

		// Skip top-level category folders so re-runs stay idempotent.
		if d.IsDir() && depth == 1 && categoryFolders[name] {
			return filepath.SkipDir
		}

		// Skip symlinks to avoid loops and unintended mutations.
		if d.Type()&os.ModeSymlink != 0 {
			warnings = append(warnings, OpError{
				Stage: "scan",
				Path:  cleanPath,
				Op:    "symlink",
				Msg:   "skipped symbolic link",
			})
			return nil
		}

		// In recursive mode, descend into directories and emit only files.
		if s.recursive && d.IsDir() {
			return nil
		}

		// In non-recursive mode, only emit top-level entries.
		if !s.recursive && depth > 1 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		// Apply optional include filter (files only).
		if !d.IsDir() && !s.cfg.MatchesInclude(name) {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			warnings = append(warnings, newOpError("scan", cleanPath, "stat", err))
			return nil
		}

		size := info.Size()
		if d.IsDir() {
			size = dirSize(ctx, cleanPath)
		}

		items = append(items, FileInfo{
			Path:    cleanPath,
			Name:    name,
			RelPath: rel,
			Size:    size,
			ModTime: info.ModTime(),
			IsDir:   d.IsDir(),
			Mode:    info.Mode(),
		})

		if emit != nil {
			emit(ProgressEvent{
				Phase:     PhaseScanning,
				FileName:  name,
				Done:      len(items),
				Timestamp: time.Now(),
			})
		}

		// In non-recursive mode, don't recurse into top-level directories we just emitted.
		if !s.recursive && d.IsDir() {
			return filepath.SkipDir
		}

		return nil
	})

	if err != nil && err != context.Canceled && err != context.DeadlineExceeded {
		warnings = append(warnings, newOpError("scan", s.targetDir, "walk", fmt.Errorf("walk aborted: %w", err)))
	}

	if emit != nil {
		emit(ProgressEvent{
			Phase:      PhaseScanning,
			TotalFiles: len(items),
			Done:       len(items),
			Important:  true,
			Timestamp:  time.Now(),
		})
	}

	return items, warnings
}

func dirSize(ctx context.Context, root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
