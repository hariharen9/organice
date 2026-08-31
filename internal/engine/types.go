package engine

import (
	"os"
	"time"
)

// FileInfo represents a discovered file in the scan phase.
type FileInfo struct {
	Path    string      // Absolute path
	Name    string      // Base name
	Size    int64       // File size in bytes
	ModTime time.Time   // Modification time
	IsDir   bool        // Whether it's a directory
	Mode    os.FileMode // File permissions
}

// CategorizedFile is a file that has been assigned a category.
type CategorizedFile struct {
	FileInfo
	Category string // Target category folder
	Method   string // "extension" | "pattern" | "heuristic" | "ai" | "fallback"
}

// CopyResult is the outcome of a copy/move operation.
type CopyResult struct {
	Source      string // Original absolute path
	SourceName  string // Base name of the source
	Destination string // New absolute path
	Category    string
	Size        int64
	Duplicated  bool  // true if this was detected as a duplicate
	DryRun      bool  // true if this was a dry-run (no I/O)
	Skipped     bool  // true if skipped
	Error       error
}

// VerifyResult is the outcome of a post-copy verification.
type VerifyResult struct {
	Source      string
	SourceName  string
	Destination string
	Category    string
	Match       bool  // true if hash/size matches
	Error       error
}

// ProgressEvent is emitted to the TUI to show live progress.
type ProgressEvent struct {
	Phase      Phase  // Current pipeline phase
	FileName   string // File being processed
	Category   string // Category (if known)
	TotalFiles int    // Total files discovered (0 during scanning phase)
	Done       int    // Files completed in this phase
	Errors     int    // Errors encountered
	BytesDone  int64  // Bytes processed
	BytesTotal int64  // Total bytes to process
	AIActive   bool   // Whether AI is currently analyzing
}

// Phase represents a pipeline stage.
type Phase int

const (
	PhaseScanning Phase = iota
	PhaseCategorizing
	PhaseCopying
	PhaseVerifying
	PhaseDone
)

// String returns a human-readable phase name.
func (p Phase) String() string {
	switch p {
	case PhaseScanning:
		return "Scanning"
	case PhaseCategorizing:
		return "Categorizing"
	case PhaseCopying:
		return "Copying"
	case PhaseVerifying:
		return "Verifying"
	case PhaseDone:
		return "Done"
	default:
		return "Unknown"
	}
}

// DedupAction describes what to do with a duplicate file.
type DedupAction int

const (
	DedupMove    DedupAction = iota // Move to Duplicates/ folder
	DedupSymlink                    // Replace with symlink
	DedupSkip                       // Skip the file entirely
)

// ParseDedupAction converts a string config value to DedupAction.
func ParseDedupAction(s string) DedupAction {
	switch s {
	case "symlink":
		return DedupSymlink
	case "skip":
		return DedupSkip
	default:
		return DedupMove
	}
}
