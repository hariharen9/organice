package engine

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hariharen9/organice/internal/config"
)


// Copier handles file copy/move operations with collision handling.
type Copier struct {
	cfg       *config.Config
	sourceDir string // original target directory (where files were scanned from)
	outputDir string // destination directory for category folders
	dryRun    bool
	moveMode  bool
}

// NewCopier creates a new file copier.
func NewCopier(cfg *config.Config, sourceDir, outputDir string, dryRun, moveMode bool) *Copier {
	return &Copier{
		cfg:       cfg,
		sourceDir: sourceDir,
		outputDir: outputDir,
		dryRun:    dryRun,
		moveMode:  moveMode,
	}
}

// Copy processes a categorized file — copies/moves it to the target category folder.
func (c *Copier) Copy(ctx context.Context, cf CategorizedFile) (CopyResult, error) {
	result := CopyResult{
		Source:     cf.Path,
		SourceName: cf.Name,
		Category:   cf.Category,
		Size:       cf.Size,
		DryRun:     c.dryRun,
	}

	// Build destination path inside outputDir
	catDir := filepath.Join(c.outputDir, cf.Category)
	dst := filepath.Join(catDir, cf.Name)

	// Handle collisions: invoice.pdf → invoice_1.pdf
	dst = c.resolveCollision(dst)
	result.Destination = dst

	if c.dryRun {
		return result, nil
	}

	// Check context cancellation before doing I/O
	select {
	case <-ctx.Done():
		return result, ctx.Err()
	default:
	}

	// Create category directory
	if err := os.MkdirAll(catDir, 0o755); err != nil {
		result.Error = fmt.Errorf("creating category dir %s: %w", catDir, err)
		return result, result.Error
	}

	// Copy or move
	if cf.IsDir {
		if err := copyDirRecursive(cf.Path, dst); err != nil {
			result.Error = fmt.Errorf("copying directory %s: %w", cf.Name, err)
			return result, result.Error
		}
		if c.moveMode {
			if err := os.RemoveAll(cf.Path); err != nil {
				result.Error = fmt.Errorf("removing original directory %s: %w", cf.Name, err)
				return result, result.Error
			}
		}
	} else {
		if c.moveMode {
			// Try rename first (fastest if same filesystem)
			if err := os.Rename(cf.Path, dst); err != nil {
				// Fall back to copy + delete (cross-device move)
				if err2 := copyFileSafe(cf.Path, dst); err2 != nil {
					result.Error = fmt.Errorf("moving file %s: %w", cf.Name, err2)
					return result, result.Error
				}
				if err2 := os.Remove(cf.Path); err2 != nil {
					// Non-fatal: file was copied successfully, original just wasn't removed
					result.Error = fmt.Errorf("removing original %s after copy: %w", cf.Name, err2)
				}
			}
		} else {
			if err := copyFileSafe(cf.Path, dst); err != nil {
				result.Error = fmt.Errorf("copying file %s: %w", cf.Name, err)
				return result, result.Error
			}
		}
	}

	return result, nil
}

// resolveCollision handles filename collisions by appending _1, _2, etc.
func (c *Copier) resolveCollision(dst string) string {
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}

	dir := filepath.Dir(dst)
	ext := filepath.Ext(dst)
	base := strings.TrimSuffix(filepath.Base(dst), ext)

	for i := 1; i <= 9999; i++ {
		newName := fmt.Sprintf("%s_%d%s", base, i, ext)
		candidate := filepath.Join(dir, newName)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	// Fallback with timestamp suffix
	return fmt.Sprintf("%s_%d%s", filepath.Join(dir, base), os.Getpid(), ext)
}

// copyFileSafe copies a file atomically using a temp file, then renames.
// Cleans up the temp/destination on failure to avoid leaving corrupt files.
func copyFileSafe(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening source: %w", err)
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("stat source: %w", err)
	}

	// Write to a temp file in the same directory for atomic rename
	dir := filepath.Dir(dst)
	tmpFile, err := os.CreateTemp(dir, ".organice-tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	// Cleanup temp file on failure
	success := false
	defer func() {
		if !success {
			tmpFile.Close()
			os.Remove(tmpPath)
		}
	}()

	// Copy content
	if _, err := io.Copy(tmpFile, srcFile); err != nil {
		return fmt.Errorf("copying data: %w", err)
	}

	// Sync to disk before rename
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("syncing temp file: %w", err)
	}
	tmpFile.Close()

	// Restore permissions
	if err := os.Chmod(tmpPath, srcInfo.Mode()); err != nil {
		return fmt.Errorf("setting permissions: %w", err)
	}

	// Atomic rename
	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("renaming to destination: %w", err)
	}

	success = true
	return nil
}

// HashFile computes the SHA-256 hash of a file.
func HashFile(path string) (string, error) {
	return hashFile(path)
}

// copyDirRecursive copies a directory tree.
func copyDirRecursive(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dst, srcInfo.Mode()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if err := copyDirRecursive(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFileSafe(srcPath, dstPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// resolveCollisionStatic is a standalone collision resolver (used by dedup).
func resolveCollisionStatic(dst string) string {
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	dir := filepath.Dir(dst)
	ext := filepath.Ext(dst)
	base := filepath.Base(dst)
	base = base[:len(base)-len(ext)]
	for i := 1; i <= 9999; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s_%d%s", base, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return dst
}


