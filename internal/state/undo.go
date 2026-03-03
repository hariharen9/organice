package state

import (
	"fmt"
	"os"
	"path/filepath"
)

// UndoResult contains the outcome of an undo operation.
type UndoResult struct {
	Restored int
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
		return nil, fmt.Errorf("no sessions to undo")
	}

	result := &UndoResult{Session: session}

	// Process entries in reverse order
	for i := len(session.Entries) - 1; i >= 0; i-- {
		entry := session.Entries[i]

		if dryRun {
			result.Restored++
			continue
		}

		var err error
		switch entry.Operation {
		case "copy":
			// Remove the copy (source still exists)
			err = os.RemoveAll(entry.Destination)
		case "move":
			// Move back to original location
			err = moveBack(entry.Destination, entry.Source, entry.IsDir)
		case "dedup_move":
			// Move duplicate back from Duplicates folder
			err = moveBack(entry.Destination, entry.Source, entry.IsDir)
		case "dedup_symlink":
			// Remove symlink, restore original file
			os.Remove(entry.Source) // Remove the symlink
			// The original still exists, nothing else to do
		default:
			err = fmt.Errorf("unknown operation: %s", entry.Operation)
		}

		if err != nil {
			result.Errors = append(result.Errors, fmt.Errorf("undoing %s → %s: %w",
				entry.Source, entry.Destination, err))
		} else {
			result.Restored++
		}
	}

	// Clean up empty category directories
	if !dryRun {
		cleanEmptyDirs(session.TargetDir)
		history.RemoveLatest()
	}

	return result, nil
}

// moveBack moves a file or directory from dst back to src.
func moveBack(dst, src string, isDir bool) error {
	// Ensure parent directory of source exists
	srcDir := filepath.Dir(src)
	if err := os.MkdirAll(srcDir, 0755); err != nil {
		return err
	}

	// Try rename first
	if err := os.Rename(dst, src); err != nil {
		// If rename fails (cross-device), fall back to copy + delete
		if isDir {
			return fmt.Errorf("cannot move directory across filesystems: %w", err)
		}
		// For files, copy and delete
		data, readErr := os.ReadFile(dst)
		if readErr != nil {
			return readErr
		}
		info, statErr := os.Stat(dst)
		if statErr != nil {
			return statErr
		}
		if writeErr := os.WriteFile(src, data, info.Mode()); writeErr != nil {
			return writeErr
		}
		return os.Remove(dst)
	}
	return nil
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
