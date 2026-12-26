package engine

import (
	"fmt"
	"os"
	"time"
)

// FileInfo represents a discovered filesystem item from the scan phase.
type FileInfo struct {
	Path    string      `json:"path"`
	Name    string      `json:"name"`
	RelPath string      `json:"rel_path"`
	Size    int64       `json:"size"`
	ModTime time.Time   `json:"mod_time"`
	IsDir   bool        `json:"is_dir"`
	Mode    os.FileMode `json:"-"`
}

// Action specifies what Organice plans to do (or did) for an item.
type Action string

const (
	ActionCopy         Action = "copy"
	ActionMove         Action = "move"
	ActionDedupMove    Action = "dedup_move"
	ActionDedupSymlink Action = "dedup_symlink"
	ActionDedupSkip    Action = "dedup_skip"
	ActionSkip         Action = "skip"
)

// Decision records how and why a file was assigned its category.
type Decision struct {
	Category   string  `json:"category"`
	Method     string  `json:"method"` // "type" | "rule" | "extension" | "glob" | "regex" | "magic_bytes" | "pattern" | "heuristic" | "ai" | "fallback"
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	MIME       string  `json:"mime,omitempty"`
	Label      string  `json:"label,omitempty"`
	Cached     bool    `json:"cached,omitempty"`
}

// ExplainStep describes a single stage evaluated by the categorizer.
type ExplainStep struct {
	Stage   string `json:"stage"`
	Matched bool   `json:"matched"`
	Detail  string `json:"detail"`
}

// PlanItem is one complete, inspectable planned operation.
type PlanItem struct {
	FileInfo
	Decision
	Action           Action `json:"action"`
	Destination      string `json:"destination,omitempty"`
	IntendedName     string `json:"intended_name,omitempty"`
	CollisionRenamed bool   `json:"collision_renamed,omitempty"`
	IsDuplicate      bool   `json:"is_duplicate,omitempty"`
	DuplicateOf      string `json:"duplicate_of,omitempty"` // original kept path (or final dest for symlink)
	DuplicateSource  string `json:"duplicate_source,omitempty"`
	SHA256           string `json:"sha256,omitempty"`
	UserSkipped      bool   `json:"user_skipped,omitempty"`
	UserOverridden   bool   `json:"user_overridden,omitempty"`
}

// PlanSummary holds aggregate counts and breakdowns for a Plan.
type PlanSummary struct {
	TotalItems    int            `json:"total_items"`
	ToOrganize    int            `json:"to_organize"`
	Duplicates    int            `json:"duplicates"`
	Collisions    int            `json:"collisions"`
	Skipped       int            `json:"skipped"`
	AIClassified  int            `json:"ai_classified"`
	TotalBytes    int64          `json:"total_bytes"`
	DupBytes      int64          `json:"dup_bytes"`
	MethodCounts  map[string]int `json:"method_counts"`
	CategoryStats map[string]int `json:"category_stats"`
}

// Plan is the immutable-by-convention blueprint produced by Planner and consumed by Executor.
type Plan struct {
	TargetDir    string      `json:"target_dir"`
	OutputDir    string      `json:"output_dir"`
	MoveMode     bool        `json:"move_mode"`
	Recursive    bool        `json:"recursive"`
	DryRun       bool        `json:"dry_run"`
	DedupMode    string      `json:"dedup_mode"`
	Template     string      `json:"template,omitempty"`
	AIStatus     string      `json:"ai_status,omitempty"`
	AIActive     bool        `json:"ai_active,omitempty"`
	AICalls      int         `json:"ai_calls,omitempty"`
	AICacheHits  int         `json:"ai_cache_hits,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	PlanDuration time.Duration `json:"plan_duration_ms"`
	Items        []PlanItem  `json:"items"`
	Warnings     []OpError   `json:"warnings,omitempty"`
	Summary      PlanSummary `json:"summary"`
}

// RecomputeSummary recalculates Summary from Items.
func (p *Plan) RecomputeSummary() {
	s := PlanSummary{
		TotalItems:    len(p.Items),
		MethodCounts:  make(map[string]int),
		CategoryStats: make(map[string]int),
	}
	for _, it := range p.Items {
		if it.UserSkipped || it.Action == ActionSkip {
			s.Skipped++
			continue
		}
		s.MethodCounts[it.Method]++
		if it.Method == "ai" {
			s.AIClassified++
		}
		if it.CollisionRenamed {
			s.Collisions++
		}
		if it.IsDuplicate {
			s.Duplicates++
			s.DupBytes += it.Size
			s.CategoryStats["Duplicates"]++
			if it.Action == ActionDedupSkip {
				s.Skipped++
			}
			continue
		}
		s.ToOrganize++
		s.TotalBytes += it.Size
		s.CategoryStats[it.Category]++
	}
	p.Summary = s
}

// ExecItemResult records the real outcome of executing a single PlanItem.
type ExecItemResult struct {
	Item       PlanItem `json:"item"`
	Executed   bool     `json:"executed"`
	Verified   bool     `json:"verified"`
	VerifyMode string   `json:"verify_mode,omitempty"` // "sha256" | "size" | "symlink" | "none"
	Error      *OpError `json:"error,omitempty"`
}

// ExecResult summarizes a completed (or cancelled) execution run.
type ExecResult struct {
	SessionID   string           `json:"session_id,omitempty"`
	Status      string           `json:"status"` // "completed" | "partial" | "cancelled" | "dry_run"
	TargetDir   string           `json:"target_dir"`
	OutputDir   string           `json:"output_dir"`
	DryRun      bool             `json:"dry_run"`
	MoveMode    bool             `json:"move_mode"`
	StartedAt   time.Time        `json:"started_at"`
	CompletedAt time.Time        `json:"completed_at"`
	Duration    time.Duration    `json:"duration"`
	Scanned     int              `json:"scanned"`
	Organized   int              `json:"organized"`
	Duplicates  int              `json:"duplicates"`
	Collisions  int              `json:"collisions"`
	Verified    int              `json:"verified"`
	VerifyFails int              `json:"verify_fails"`
	Skipped     int              `json:"skipped"`
	Errors      int              `json:"errors"`
	TotalBytes  int64            `json:"total_bytes"`
	SavedBytes  int64            `json:"saved_bytes"`
	Items       []ExecItemResult `json:"items"`
	ErrorList   []OpError        `json:"error_list,omitempty"`
	CreatedDirs []string         `json:"created_dirs,omitempty"`
	VerifyMode  string           `json:"verify_mode,omitempty"`
}

// OpError is a structured, contextual error for a single stage/file operation.
type OpError struct {
	Stage string `json:"stage"`
	Path  string `json:"path,omitempty"`
	Op    string `json:"op,omitempty"`
	Msg   string `json:"msg"`
	Err   error  `json:"-"`
}

func (e OpError) Error() string {
	if e.Path != "" {
		return fmt.Sprintf("[%s] %s: %s", e.Stage, e.Path, e.Msg)
	}
	return fmt.Sprintf("[%s] %s", e.Stage, e.Msg)
}

func newOpError(stage, path, op string, err error) OpError {
	return OpError{
		Stage: stage,
		Path:  path,
		Op:    op,
		Msg:   err.Error(),
		Err:   err,
	}
}

// Phase identifies the current planning or execution stage.
type Phase int

const (
	PhaseScanning Phase = iota
	PhaseCategorizing
	PhaseDeduping
	PhaseReserving
	PhasePlanReady
	PhaseExecuting
	PhaseVerifying
	PhaseDone
)

// String returns a display name for the phase.
func (p Phase) String() string {
	switch p {
	case PhaseScanning:
		return "Scanning"
	case PhaseCategorizing:
		return "Categorizing"
	case PhaseDeduping:
		return "Deduplicating"
	case PhaseReserving:
		return "Planning"
	case PhasePlanReady:
		return "Ready"
	case PhaseExecuting:
		return "Organizing"
	case PhaseVerifying:
		return "Verifying"
	case PhaseDone:
		return "Done"
	default:
		return "Working"
	}
}

// ProgressEvent conveys live, accurate progress & telemetry to the UI.
type ProgressEvent struct {
	Phase       Phase
	FileName    string
	Category    string
	Method      string
	Action      Action
	Status      string // e.g. "ok", "dup", "collision", "skip", "error"
	Detail      string
	TotalFiles  int
	Done        int
	Errors      int
	BytesDone   int64
	BytesTotal  int64
	AIActive    bool
	AIFile      string
	AICalls     int
	AICacheHits int
	Important   bool // if true, sender tries hard not to drop
	Timestamp   time.Time
}

// DedupAction describes what to do with a duplicate file.
type DedupAction int

const (
	DedupMove    DedupAction = iota // Move to Duplicates/ folder
	DedupSymlink                    // Replace duplicate with symlink to original
	DedupSkip                       // Leave duplicate untouched and don't copy/move it
)

// ParseDedupAction converts a config string to DedupAction.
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
