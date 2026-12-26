package engine

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/hariharen9/organice/internal/detect"
)

// CopyFileSafe copies src to dst atomically via a sibling temp file + fsync + chmod + rename.
func CopyFileSafe(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening source: %w", err)
	}
	defer srcFile.Close()

	srcInfo, err := srcFile.Stat()
	if err != nil {
		return fmt.Errorf("stat source: %w", err)
	}

	dir := filepath.Dir(dst)
	tmpFile, err := os.CreateTemp(dir, ".organice-tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	success := false
	defer func() {
		if !success {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmpFile, srcFile); err != nil {
		return fmt.Errorf("copying data: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("syncing temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}
	_ = os.Chmod(tmpPath, srcInfo.Mode())

	if err := os.Rename(tmpPath, dst); err != nil {
		return fmt.Errorf("renaming to destination: %w", err)
	}

	success = true
	return nil
}

// MoveFile moves src to dst using atomic rename, falling back to CopyFileSafe + Remove across devices.
func MoveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := CopyFileSafe(src, dst); err != nil {
		return fmt.Errorf("cross-device move copy: %w", err)
	}
	if err := os.Remove(src); err != nil {
		return fmt.Errorf("copied to destination but failed removing original: %w", err)
	}
	return nil
}

// CopyDirAtomic copies a directory tree into a sibling temp directory, then renames it into place.
func CopyDirAtomic(src, dst string) error {
	parent := filepath.Dir(dst)
	tmpDir, err := os.MkdirTemp(parent, ".organice-dir-*")
	if err != nil {
		return fmt.Errorf("creating temp dir: %w", err)
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(tmpDir)
		}
	}()

	if err := copyDirContents(src, tmpDir); err != nil {
		return err
	}
	if info, err := os.Stat(src); err == nil {
		_ = os.Chmod(tmpDir, info.Mode())
	}
	if err := os.Rename(tmpDir, dst); err != nil {
		return fmt.Errorf("committing directory: %w", err)
	}
	success = true
	return nil
}

// MoveDir moves a directory via atomic rename, falling back to CopyDirAtomic + RemoveAll.
func MoveDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := CopyDirAtomic(src, dst); err != nil {
		return fmt.Errorf("cross-device directory move: %w", err)
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("copied directory but failed removing original: %w", err)
	}
	return nil
}

func copyDirContents(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sp := filepath.Join(src, entry.Name())
		dp := filepath.Join(dst, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(dp, info.Mode()); err != nil {
				return err
			}
			if err := copyDirContents(sp, dp); err != nil {
				return err
			}
		} else {
			if err := CopyFileSafe(sp, dp); err != nil {
				return err
			}
		}
	}
	return nil
}

// splitBaseExt splits a filename cleanly, handling dotfiles (".env") and compound extensions (".tar.gz").
func splitBaseExt(filename string) (base, ext string) {
	if strings.HasPrefix(filename, ".") && strings.Count(filename, ".") == 1 {
		return filename, ""
	}
	cext := detect.CompoundExt(filename)
	if cext != "" && len(filename) > len(cext) && strings.HasSuffix(strings.ToLower(filename), cext) {
		return filename[:len(filename)-len(cext)], filename[len(filename)-len(cext):]
	}
	e := filepath.Ext(filename)
	if e == "" {
		return filename, ""
	}
	return strings.TrimSuffix(filename, e), e
}
