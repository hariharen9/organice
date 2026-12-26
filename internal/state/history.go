package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	defaultMaxSessions = 100
	lockTimeout        = 5 * time.Second
	lockStaleAfter     = 30 * time.Second
)

// HistoryEntry records a single file operation for transparent auditing and undo.
type HistoryEntry struct {
	Source           string `json:"source"`
	Destination      string `json:"destination,omitempty"`
	Category         string `json:"category"`
	Operation        string `json:"operation"` // "copy" | "move" | "dedup_move" | "dedup_symlink" | "dedup_skip"
	Method           string `json:"method,omitempty"`
	Reason           string `json:"reason,omitempty"`
	SHA256           string `json:"sha256,omitempty"`
	DuplicateOf      string `json:"duplicate_of,omitempty"`
	CollisionRenamed bool   `json:"collision_renamed,omitempty"`
	IsDir            bool   `json:"is_dir,omitempty"`
	Size             int64  `json:"size,omitempty"`
	Verified         bool   `json:"verified,omitempty"`
	DeletedOriginal  bool   `json:"deleted_original,omitempty"`
	Status           string `json:"status,omitempty"` // "done" | "failed" | "undone"
	Error            string `json:"error,omitempty"`
}

// SessionSummary stores aggregate statistics for a session.
type SessionSummary struct {
	Scanned      int            `json:"scanned"`
	Organized    int            `json:"organized"`
	Duplicates   int            `json:"duplicates"`
	Collisions   int            `json:"collisions"`
	Verified     int            `json:"verified"`
	Skipped      int            `json:"skipped"`
	Errors       int            `json:"errors"`
	TotalBytes   int64          `json:"total_bytes"`
	MethodCounts map[string]int `json:"method_counts,omitempty"`
}

// Session records all operations from a single organize run.
type Session struct {
	ID          string         `json:"id"`
	Timestamp   time.Time      `json:"timestamp"`
	CompletedAt time.Time      `json:"completed_at,omitempty"`
	DurationMs  int64          `json:"duration_ms,omitempty"`
	TargetDir   string         `json:"target_dir"`
	OutputDir   string         `json:"output_dir,omitempty"`
	DryRun      bool           `json:"dry_run"`
	MoveMode    bool           `json:"move_mode"`
	Recursive   bool           `json:"recursive,omitempty"`
	DedupMode   string         `json:"dedup_mode,omitempty"`
	Status      string         `json:"status,omitempty"` // "in_progress" | "completed" | "partial" | "cancelled" | "failed"
	Summary     SessionSummary `json:"summary,omitempty"`
	CreatedDirs []string       `json:"created_dirs,omitempty"`
	Entries     []HistoryEntry `json:"entries"`
}

// History manages the atomic JSON session ledger for undo and audit trails.
type History struct {
	mu       sync.Mutex
	dir      string
	path     string
	lockPath string
	sessions []Session
}

// DefaultDir returns ~/.organice.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home directory: %w", err)
	}
	return filepath.Join(home, ".organice"), nil
}

// NewHistory creates a history manager backed by ~/.organice/history.json.
func NewHistory() (*History, error) {
	dir, err := DefaultDir()
	if err != nil {
		return nil, err
	}
	return NewHistoryAt(dir)
}

// NewHistoryAt creates a history manager backed by dir/history.json.
func NewHistoryAt(dir string) (*History, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating history directory %s: %w", dir, err)
	}

	h := &History{
		dir:      dir,
		path:     filepath.Join(dir, "history.json"),
		lockPath: filepath.Join(dir, ".history.lock"),
	}

	if err := h.reload(); err != nil {
		return nil, err
	}

	return h, nil
}

func (h *History) reload() error {
	data, err := os.ReadFile(h.path)
	if err != nil {
		if os.IsNotExist(err) {
			h.sessions = nil
			return nil
		}
		return fmt.Errorf("reading history: %w", err)
	}
	if len(data) == 0 {
		h.sessions = nil
		return nil
	}

	var sessions []Session
	if err := json.Unmarshal(data, &sessions); err != nil {
		// Preserve corrupt file for inspection and start clean.
		_ = os.Rename(h.path, fmt.Sprintf("%s.corrupt.%d", h.path, time.Now().Unix()))
		h.sessions = nil
		return nil
	}
	h.sessions = sessions
	return nil
}

// NewSession creates a new session with a unique ID and metadata.
func (h *History) NewSession(targetDir, outputDir string, dryRun, moveMode, recursive bool, dedupMode string) *Session {
	if outputDir == "" {
		outputDir = targetDir
	}
	return &Session{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		Timestamp: time.Now(),
		TargetDir: targetDir,
		OutputDir: outputDir,
		DryRun:    dryRun,
		MoveMode:  moveMode,
		Recursive: recursive,
		DedupMode: dedupMode,
		Status:    "in_progress",
		Entries:   []HistoryEntry{},
		Summary: SessionSummary{
			MethodCounts: make(map[string]int),
		},
	}
}

// SaveSession inserts or updates a session by ID and writes atomically under lock.
func (h *History) SaveSession(session *Session) error {
	if session == nil || session.DryRun {
		return nil
	}
	if len(session.Entries) == 0 && session.Status != "in_progress" {
		return nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	return h.withFileLock(func() error {
		_ = h.reload()

		found := false
		for i := range h.sessions {
			if h.sessions[i].ID == session.ID {
				h.sessions[i] = cloneSession(*session)
				found = true
				break
			}
		}
		if !found {
			h.sessions = append(h.sessions, cloneSession(*session))
		}

		if len(h.sessions) > defaultMaxSessions {
			h.sessions = h.sessions[len(h.sessions)-defaultMaxSessions:]
		}
		return h.writeToDiskLocked()
	})
}

// LatestSession returns the most recent session, or nil if none.
func (h *History) LatestSession() *Session {
	h.mu.Lock()
	defer h.mu.Unlock()

	if len(h.sessions) == 0 {
		return nil
	}
	s := cloneSession(h.sessions[len(h.sessions)-1])
	return &s
}

// FindSession returns the session matching id (exact or prefix), or nil.
func (h *History) FindSession(id string) *Session {
	h.mu.Lock()
	defer h.mu.Unlock()

	for i := len(h.sessions) - 1; i >= 0; i-- {
		if h.sessions[i].ID == id {
			s := cloneSession(h.sessions[i])
			return &s
		}
	}
	// Allow convenient suffix/prefix match on unique IDs.
	for i := len(h.sessions) - 1; i >= 0; i-- {
		sid := h.sessions[i].ID
		if len(id) >= 4 && (len(sid) >= len(id) && (sid[:len(id)] == id || sid[len(sid)-len(id):] == id)) {
			s := cloneSession(h.sessions[i])
			return &s
		}
	}
	return nil
}

// AllSessions returns all recorded sessions (newest first).
func (h *History) AllSessions() []Session {
	h.mu.Lock()
	defer h.mu.Unlock()

	result := make([]Session, len(h.sessions))
	for i, s := range h.sessions {
		result[len(h.sessions)-1-i] = cloneSession(s)
	}
	return result
}

// RemoveLatest removes the most recent session from history.
func (h *History) RemoveLatest() error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.withFileLock(func() error {
		_ = h.reload()
		if len(h.sessions) == 0 {
			return nil
		}
		h.sessions = h.sessions[:len(h.sessions)-1]
		return h.writeToDiskLocked()
	})
}

// RemoveSession removes a session by exact ID.
func (h *History) RemoveSession(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.withFileLock(func() error {
		_ = h.reload()
		filtered := h.sessions[:0]
		for _, s := range h.sessions {
			if s.ID != id {
				filtered = append(filtered, s)
			}
		}
		h.sessions = filtered
		return h.writeToDiskLocked()
	})
}

// SessionCount returns the number of recorded sessions.
func (h *History) SessionCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.sessions)
}

// Path returns the full path to history.json.
func (h *History) Path() string {
	return h.path
}

// withFileLock acquires an advisory lock file to coordinate concurrent organice processes.
func (h *History) withFileLock(fn func() error) error {
	deadline := time.Now().Add(lockTimeout)
	for {
		f, err := os.OpenFile(h.lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			defer os.Remove(h.lockPath)
			return fn()
		}
		if !os.IsExist(err) {
			return fmt.Errorf("acquiring history lock: %w", err)
		}
		// Break stale locks left by crashed processes.
		if info, statErr := os.Stat(h.lockPath); statErr == nil {
			if time.Since(info.ModTime()) > lockStaleAfter {
				_ = os.Remove(h.lockPath)
				continue
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for history lock %s", h.lockPath)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// writeToDiskLocked persists sessions atomically using temp file + fsync + rename.
func (h *History) writeToDiskLocked() error {
	data, err := json.MarshalIndent(h.sessions, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling history: %w", err)
	}

	tmpFile, err := os.CreateTemp(h.dir, ".history-tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp history file: %w", err)
	}
	tmpPath := tmpFile.Name()

	success := false
	defer func() {
		if !success {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		return fmt.Errorf("writing history: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("syncing history: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("closing temp history: %w", err)
	}

	// On Windows, os.Rename fails if target exists in rare older contexts; Go 1.24 handles replace safely.
	if err := os.Rename(tmpPath, h.path); err != nil {
		return fmt.Errorf("committing history: %w", err)
	}

	success = true
	return nil
}

func cloneSession(s Session) Session {
	cp := s
	if s.Entries != nil {
		cp.Entries = make([]HistoryEntry, len(s.Entries))
		copy(cp.Entries, s.Entries)
	}
	if s.CreatedDirs != nil {
		cp.CreatedDirs = make([]string, len(s.CreatedDirs))
		copy(cp.CreatedDirs, s.CreatedDirs)
	}
	if s.Summary.MethodCounts != nil {
		mc := make(map[string]int, len(s.Summary.MethodCounts))
		for k, v := range s.Summary.MethodCounts {
			mc[k] = v
		}
		cp.Summary.MethodCounts = mc
	}
	return cp
}
