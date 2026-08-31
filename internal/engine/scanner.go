package engine

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/hariharen9/organice/internal/config"
)

// Scanner walks a directory tree and emits FileInfo items into a channel.
type Scanner struct {
	cfg       *config.Config
	targetDir string
	recursive bool
	logger    *slog.Logger
}

// NewScanner creates a new directory scanner.
func NewScanner(cfg *config.Config, targetDir string, recursive bool) *Scanner {
	return &Scanner{
		cfg:       cfg,
		targetDir: targetDir,
		recursive: recursive,
		logger:    slog.Default(),
	}
}

// Scan walks the target directory and sends discovered files to the returned channel.
// It skips ignored files, hidden files, and category folders.
// The channel is closed when scanning is complete.
//
// Progress events during scanning use Done=running count, TotalFiles=0 (unknown).
// A final PhaseScanning event with TotalFiles=Done is sent after scan completes.
func (s *Scanner) Scan(ctx context.Context, progress chan<- ProgressEvent) <-chan FileInfo {
	out := make(chan FileInfo, 256)

	// Pre-compute category folder names to skip them
	categoryFolders := make(map[string]bool)
	for name := range s.cfg.Categories {
		categoryFolders[name] = true
	}
	categoryFolders["Other"] = true
	categoryFolders["Duplicates"] = true
	categoryFolders["Directories"] = true

	go func() {
		defer close(out)
		count := 0

		err := filepath.WalkDir(s.targetDir, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				s.logger.Debug("scan error", "path", path, "err", err)
				return nil // skip errors, don't abort
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			name := d.Name()

			// Skip hidden files and directories
			if strings.HasPrefix(name, ".") {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}

			// Skip ignored patterns
			if s.cfg.IsIgnored(name) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}

			rel, _ := filepath.Rel(s.targetDir, path)
			depth := len(strings.Split(rel, string(os.PathSeparator)))

			// Skip the target directory itself
			if path == s.targetDir {
				return nil
			}

			// Skip category folders at top level (prevent re-organizing already organized files)
			if d.IsDir() && depth == 1 && categoryFolders[name] {
				return filepath.SkipDir
			}

			// For non-recursive mode, skip content inside subdirectories
			// but still process top-level directories as items to organize
			if !s.recursive && d.IsDir() && depth > 1 {
				return filepath.SkipDir
			}

			// For non-recursive mode, only emit top-level items
			if !s.recursive && depth > 1 {
				return nil
			}

			info, err := d.Info()
			if err != nil {
				return nil
			}

			fi := FileInfo{
				Path:    path,
				Name:    name,
				Size:    info.Size(),
				ModTime: info.ModTime(),
				IsDir:   d.IsDir(),
				Mode:    info.Mode(),
			}

			count++

			// Send progress event: TotalFiles=0 during scan (unknown), Done=running count
			if progress != nil {
				select {
				case progress <- ProgressEvent{
					Phase:      PhaseScanning,
					FileName:   name,
					TotalFiles: 0, // unknown during scan
					Done:       count,
				}:
				default: // non-blocking
				}
			}

			select {
			case out <- fi:
			case <-ctx.Done():
				return ctx.Err()
			}

			return nil
		})

		if err != nil && err != context.Canceled {
			s.logger.Error("scan walk error", "err", err)
		}

		// Send a final scan event with the accurate total
		if progress != nil && count > 0 {
			select {
			case progress <- ProgressEvent{
				Phase:      PhaseScanning,
				FileName:   "",
				TotalFiles: count,
				Done:       count,
			}:
			default:
			}
		}
	}()

	return out
}
