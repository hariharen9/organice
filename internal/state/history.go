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
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("creating .organice directory: %w", err)
	}

	h := &History{
		path: filepath.Join(dir, "history.json"),
	}

	// Load existing sessions
	if data, err := os.ReadFile(h.path); err == nil {
		json.Unmarshal(data, &h.sessions) // ignore errors on corrupt files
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

	// Keep only last 50 sessions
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

func (h *History) writeToDisk() error {
	data, err := json.MarshalIndent(h.sessions, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling history: %w", err)
	}
	return os.WriteFile(h.path, data, 0644)
}
