package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// DedupEngine detects and handles duplicate files using SHA-256.
type DedupEngine struct {
	action    DedupAction
	outputDir string
	dryRun    bool

	mu       sync.Mutex
	hashMap  map[string]string // hash -> first seen path
	dupCount int
}

// NewDedupEngine creates a new deduplication engine.
func NewDedupEngine(action DedupAction, outputDir string, dryRun bool) *DedupEngine {
	return &DedupEngine{
		action:    action,
		outputDir: outputDir,
		dryRun:    dryRun,
		hashMap:   make(map[string]string),
	}
}

// DedupResult contains the result of a deduplication check.
type DedupResult struct {
	Path     string
	IsDup    bool
	OrigPath string // path of the original (first seen)
	Action   string // "kept" | "moved" | "symlinked" | "skipped"
}

// Check determines if a file is a duplicate and handles it accordingly.
func (d *DedupEngine) Check(ctx context.Context, cf CategorizedFile) (*DedupResult, error) {
	if cf.IsDir {
		return &DedupResult{Path: cf.Path, IsDup: false, Action: "kept"}, nil
	}

	hash, err := hashFile(cf.Path)
	if err != nil {
		return &DedupResult{Path: cf.Path, IsDup: false, Action: "kept"}, nil
	}

	d.mu.Lock()
	origPath, exists := d.hashMap[hash]
	if !exists {
		d.hashMap[hash] = cf.Path
		d.mu.Unlock()
		return &DedupResult{Path: cf.Path, IsDup: false, Action: "kept"}, nil
	}
	// Both increment and unlock happen atomically inside the lock
	d.dupCount++
	d.mu.Unlock()

	result := &DedupResult{
		Path:     cf.Path,
		IsDup:    true,
		OrigPath: origPath,
	}

	if d.dryRun {
		result.Action = "would_" + d.actionString()
		return result, nil
	}

	switch d.action {
	case DedupMove:
		dupDir := filepath.Join(d.outputDir, "Duplicates")
		if err := os.MkdirAll(dupDir, 0o755); err != nil {
			return result, fmt.Errorf("creating Duplicates dir: %w", err)
		}
		dst := filepath.Join(dupDir, cf.Name)
		dst = resolveCollisionStatic(dst)
		// Try rename first; fall back to copy+delete for cross-device
		if err := os.Rename(cf.Path, dst); err != nil {
			if err2 := copyFileSafe(cf.Path, dst); err2 != nil {
				return result, fmt.Errorf("moving duplicate: %w", err2)
			}
			os.Remove(cf.Path)
		}
		result.Action = "moved"

	case DedupSymlink:
		// Warn on Windows where symlinks require elevated privileges
		if runtime.GOOS == "windows" {
			return result, fmt.Errorf(
				"symlink dedup is not supported on Windows without elevated privileges; "+
					"use dedup: \"move\" or dedup: \"skip\" instead")
		}
		if err := os.Remove(cf.Path); err != nil {
			return result, err
		}
		if err := os.Symlink(origPath, cf.Path); err != nil {
			return result, err
		}
		result.Action = "symlinked"

	case DedupSkip:
		result.Action = "skipped"
	}

	return result, nil
}

// DupCount returns the number of duplicates found.
func (d *DedupEngine) DupCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dupCount
}

func (d *DedupEngine) actionString() string {
	switch d.action {
	case DedupMove:
		return "move"
	case DedupSymlink:
		return "symlink"
	case DedupSkip:
		return "skip"
	default:
		return "unknown"
	}
}
