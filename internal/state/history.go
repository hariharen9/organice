package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// HistoryEntry records a single file operation for undo support.
type HistoryEntry struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Category    string `json:"category"`
	SHA256      string `json:"sha256,omitempty"`
	Operation   string `json:"operation"` // "copy" | "move" | "dedup_move" | "dedup_symlink"
	IsDir       bool   `json:"is_dir"`
	Size        int64  `json:"size,omitempty"`
}

// Session records all operations from a single organize run.
type Session struct {
	ID        string         `json:"id"`
	Timestamp time.Time      `json:"timestamp"`
	TargetDir string         `json:"target_dir"`
	DryRun    bool           `json:"dry_run"`
	MoveMode  bool           `json:"move_mode"`
	Entries   []HistoryEntry `json:"entries"`
}

// History manages the JSON ledger for undo operations.
type History struct {
	path     string
	sessions []Session
}

// NewHistory creates a new history manager.
// It stores the ledger at ~/.organice/history.json.
func NewHistory() (*History, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting home directory: %w", err)
	}

	dir := filepath.Join(home, ".organice")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating .organice directory: %w", err)
	}

	h := &History{
		path: filepath.Join(dir, "history.json"),
	}

	// Load existing sessions (ignore errors on corrupt/missing files)
	if data, err := os.ReadFile(h.path); err == nil {
		if jsonErr := json.Unmarshal(data, &h.sessions); jsonErr != nil {
			// Corrupt history — backup and start fresh
			_ = os.Rename(h.path, h.path+".bak")
		}
	}

	return h, nil
}

// NewSession creates a new session with a unique ID.
func (h *History) NewSession(targetDir string, dryRun, moveMode bool) *Session {
	return &Session{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		Timestamp: time.Now(),
		TargetDir: targetDir,
		DryRun:    dryRun,
		MoveMode:  moveMode,
		Entries:   []HistoryEntry{},
	}
}

// SaveSession appends a session to the history and writes to disk.
func (h *History) SaveSession(session *Session) error {
	if session.DryRun || len(session.Entries) == 0 {
		return nil // Don't save dry runs or empty sessions
	}

	h.sessions = append(h.sessions, *session)

	// Keep only last 50 sessions to prevent unbounded growth
	if len(h.sessions) > 50 {
		h.sessions = h.sessions[len(h.sessions)-50:]
	}

	return h.writeToDisk()
}

// LatestSession returns the most recent session, or nil if none.
func (h *History) LatestSession() *Session {
	if len(h.sessions) == 0 {
		return nil
	}
	s := h.sessions[len(h.sessions)-1]
	return &s
}

// AllSessions returns all recorded sessions (newest first).
func (h *History) AllSessions() []Session {
	result := make([]Session, len(h.sessions))
	for i, s := range h.sessions {
		result[len(h.sessions)-1-i] = s
	}
	return result
}

// RemoveLatest removes the latest session from history.
func (h *History) RemoveLatest() error {
	if len(h.sessions) == 0 {
		return nil
	}
	h.sessions = h.sessions[:len(h.sessions)-1]
	return h.writeToDisk()
}

// SessionCount returns the number of recorded sessions.
func (h *History) SessionCount() int {
	return len(h.sessions)
}

// writeToDisk writes the history to disk atomically using a temp file + rename.
// This prevents corruption if the process is killed mid-write.
func (h *History) writeToDisk() error {
	data, err := json.MarshalIndent(h.sessions, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling history: %w", err)
	}

	dir := filepath.Dir(h.path)
	tmpFile, err := os.CreateTemp(dir, ".history-tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp history file: %w", err)
	}
	tmpPath := tmpFile.Name()

	// Clean up temp file on failure
	success := false
	defer func() {
		if !success {
			tmpFile.Close()
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		return fmt.Errorf("writing history: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("syncing history: %w", err)
	}
	tmpFile.Close()

	// Atomic rename
	if err := os.Rename(tmpPath, h.path); err != nil {
		return fmt.Errorf("committing history: %w", err)
	}

	success = true
	return nil
}
