package engine

import (
	"context"
	"crypto/sha256"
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
	targetDir string
	dryRun    bool
	moveMode  bool
}

// NewCopier creates a new file copier.
func NewCopier(cfg *config.Config, targetDir string, dryRun, moveMode bool) *Copier {
	return &Copier{
		cfg:       cfg,
		targetDir: targetDir,
		dryRun:    dryRun,
		moveMode:  moveMode,
	}
}

// Copy processes a categorized file — copies/moves it to the target category folder.
func (c *Copier) Copy(ctx context.Context, cf CategorizedFile) (CopyResult, error) {
	result := CopyResult{
		Source:   cf.Path,
		Category: cf.Category,
		Size:     cf.Size,
		DryRun:   c.dryRun,
	}

	// Build destination path
	catDir := filepath.Join(c.targetDir, cf.Category)
	dst := filepath.Join(catDir, cf.Name)

	// Handle collisions: invoice.pdf → invoice_1.pdf
	dst = c.resolveCollision(dst)
	result.Destination = dst

	if c.dryRun {
		return result, nil
	}

	// Create category directory
	if err := os.MkdirAll(catDir, 0755); err != nil {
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
			os.RemoveAll(cf.Path)
		}
	} else {
		if c.moveMode {
			// Try rename first (fastest if same filesystem)
			if err := os.Rename(cf.Path, dst); err != nil {
				// Fall back to copy + delete
				if err := copyFileWithHash(cf.Path, dst); err != nil {
					result.Error = fmt.Errorf("copying file %s: %w", cf.Name, err)
					return result, result.Error
				}
				os.Remove(cf.Path)
			}
		} else {
			if err := copyFileWithHash(cf.Path, dst); err != nil {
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

	for i := 1; ; i++ {
		newName := fmt.Sprintf("%s_%d%s", base, i, ext)
		candidate := filepath.Join(dir, newName)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

// copyFileWithHash copies a file and preserves permissions.
func copyFileWithHash(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return err
	}

	dstFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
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
			if err := copyFileWithHash(srcPath, dstPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// HashFile computes the SHA-256 hash of a file.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
