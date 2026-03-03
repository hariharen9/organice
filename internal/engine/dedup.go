package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// DedupEngine detects and handles duplicate files using SHA-256.
type DedupEngine struct {
	action    DedupAction
	targetDir string
	dryRun    bool

	mu       sync.Mutex
	hashMap  map[string]string // hash -> first seen path
	dupCount int
}

// NewDedupEngine creates a new deduplication engine.
func NewDedupEngine(action DedupAction, targetDir string, dryRun bool) *DedupEngine {
	return &DedupEngine{
		action:    action,
		targetDir: targetDir,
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
// Returns true if the file is a duplicate and was handled.
func (d *DedupEngine) Check(ctx context.Context, cf CategorizedFile) (*DedupResult, error) {
	if cf.IsDir {
		return &DedupResult{Path: cf.Path, IsDup: false, Action: "kept"}, nil
	}

	hash, err := HashFile(cf.Path)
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
		dupDir := filepath.Join(d.targetDir, "Duplicates")
		if err := os.MkdirAll(dupDir, 0755); err != nil {
			return result, fmt.Errorf("creating Duplicates dir: %w", err)
		}
		dst := filepath.Join(dupDir, cf.Name)
		// Handle collision in duplicates folder too
		dst = resolveCollisionStatic(dst)
		if err := os.Rename(cf.Path, dst); err != nil {
			// Fallback to copy + delete
			if err := copyFileWithHash(cf.Path, dst); err != nil {
				return result, err
			}
			os.Remove(cf.Path)
		}
		result.Action = "moved"

	case DedupSymlink:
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

// resolveCollisionStatic is a standalone collision resolver.
func resolveCollisionStatic(dst string) string {
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	dir := filepath.Dir(dst)
	ext := filepath.Ext(dst)
	base := filepath.Base(dst)
	base = base[:len(base)-len(ext)]
	for i := 1; ; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}
