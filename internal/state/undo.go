package state

import (
	"fmt"
	"os"
	"path/filepath"
)

// UndoResult contains the outcome of an undo operation.
type UndoResult struct {
	Restored int
	Skipped  int    // files already missing (already cleaned up or moved)
	Errors   []error
	Session  *Session
}

// Undo reverses the operations from the latest session.
func Undo(dryRun bool) (*UndoResult, error) {
	history, err := NewHistory()
	if err != nil {
		return nil, fmt.Errorf("loading history: %w", err)
	}

	session := history.LatestSession()
	if session == nil {
		return nil, fmt.Errorf("no sessions to undo — nothing has been organized yet")
	}

	result := &UndoResult{Session: session}

	// Process entries in reverse order (undo last operation first)
	for i := len(session.Entries) - 1; i >= 0; i-- {
		entry := session.Entries[i]

		if dryRun {
			result.Restored++
			continue
		}

		if err := undoEntry(entry, result); err != nil {
			result.Errors = append(result.Errors, fmt.Errorf("undoing %s: %w",
				filepath.Base(entry.Source), err))
		}
	}

	// Clean up empty category directories and remove session
	if !dryRun {
		cleanEmptyDirs(session.TargetDir)
		if removeErr := history.RemoveLatest(); removeErr != nil {
			result.Errors = append(result.Errors, fmt.Errorf("removing session from history: %w", removeErr))
		}
	}

	return result, nil
}

// undoEntry reverses a single history entry, updating result in-place.
func undoEntry(entry HistoryEntry, result *UndoResult) error {
	switch entry.Operation {
	case "copy":
		// Remove the copy (source still exists at original location)
		if _, err := os.Stat(entry.Destination); os.IsNotExist(err) {
			// Already gone — count as skipped, not an error
			result.Skipped++
			return nil
		}
		if err := os.RemoveAll(entry.Destination); err != nil {
			return fmt.Errorf("removing copy at %s: %w", entry.Destination, err)
		}
		result.Restored++

	case "move":
		// Move back to original location
		if _, err := os.Stat(entry.Destination); os.IsNotExist(err) {
			result.Skipped++
			return nil
		}
		if err := moveBack(entry.Destination, entry.Source, entry.IsDir, entry.Size); err != nil {
			return err
		}
		result.Restored++

	case "dedup_move":
		// Move duplicate back from Duplicates folder
		if _, err := os.Stat(entry.Destination); os.IsNotExist(err) {
			result.Skipped++
			return nil
		}
		if err := moveBack(entry.Destination, entry.Source, entry.IsDir, entry.Size); err != nil {
			return err
		}
		result.Restored++

	case "dedup_symlink":
		// Remove symlink — the original file still exists at origPath
		if _, err := os.Lstat(entry.Source); os.IsNotExist(err) {
			result.Skipped++
			return nil
		}
		if err := os.Remove(entry.Source); err != nil {
			return fmt.Errorf("removing symlink at %s: %w", entry.Source, err)
		}
		result.Restored++

	default:
		return fmt.Errorf("unknown operation type: %s", entry.Operation)
	}
	return nil
}

// moveBack moves a file or directory from dst back to src.
func moveBack(dst, src string, isDir bool, expectedSize int64) error {
	// Ensure parent directory of source exists
	srcDir := filepath.Dir(src)
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return fmt.Errorf("creating original directory: %w", err)
	}

	// Check if destination already exists (would be overwritten)
	if _, err := os.Stat(src); err == nil {
		return fmt.Errorf("original location already occupied: %s", src)
	}

	// Try rename first (fast path)
	if err := os.Rename(dst, src); err == nil {
		return nil
	}

	// Cross-device fallback
	if isDir {
		return fmt.Errorf("cannot move directory across filesystems for undo — please manually move %s to %s", dst, src)
	}

	// File fallback: read-write-delete
	data, err := os.ReadFile(dst)
	if err != nil {
		return fmt.Errorf("reading file for undo: %w", err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		return fmt.Errorf("stat file for undo: %w", err)
	}
	if err := os.WriteFile(src, data, info.Mode()); err != nil {
		return fmt.Errorf("writing file back to original: %w", err)
	}
	return os.Remove(dst)
}

// cleanEmptyDirs removes empty category directories from the target.
func cleanEmptyDirs(targetDir string) {
	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirPath := filepath.Join(targetDir, entry.Name())
		subEntries, err := os.ReadDir(dirPath)
		if err != nil {
			continue
		}
		if len(subEntries) == 0 {
			os.Remove(dirPath)
		}
	}
}
