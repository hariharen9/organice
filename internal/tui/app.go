package tui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/engine"
	"github.com/hariharen9/organice/internal/state"
	"github.com/hariharen9/organice/internal/tui/styles"
	"github.com/hariharen9/organice/internal/tui/views"
)

// ─── App State Machine ──────────────────────────────────────────────────────
type appState int

const (
	stateScanning appState = iota
	stateProcessing
	stateConfirmDelete
	stateDeleting
	stateDone
)

// Minimum view height to prevent jitter from content size changes.
const minViewHeight = 16

// ─── Messages ────────────────────────────────────────────────────────────────

// progressMsg wraps a pipeline progress event.
type progressMsg engine.ProgressEvent

// pipelineDoneMsg signals the pipeline has completed.
type pipelineDoneMsg struct {
	result *engine.PipelineResult
}

// deleteDoneMsg signals deletion is complete.
type deleteDoneMsg struct{}

// ─── Root Model ──────────────────────────────────────────────────────────────

// App is the root bubbletea model for Organice.
type App struct {
	cfg       *config.Config
	targetDir string
	aiClient  *ai.Client

	state    appState
	spinner  spinner.Model
	progress *views.MultiProgress
	confirm  views.Confirm
	summary  *views.SummaryTable

	// Pipeline plumbing
	progressCh     <-chan engine.ProgressEvent
	pipelineResult *engine.PipelineResult
	session        *state.Session

	statusMsg string
	errMsg    string
	width     int
	height    int
	quitting  bool
}

// NewApp creates the root TUI application.
func NewApp(cfg *config.Config, targetDir string, aiClient *ai.Client) *App {
	s := spinner.New()
	s.Spinner = spinner.MiniDot
	s.Style = styles.SpinnerStyle

	// Configure progress bars based on mode
	bars := []string{"Scanned", "Categorized", "Copied", "Verified"}
	if cfg.Engine.DryRun {
		bars = []string{"Scanned", "Categorized", "Planned"}
	}

	return &App{
		cfg:       cfg,
		targetDir: targetDir,
		aiClient:  aiClient,
		state:     stateScanning,
		spinner:   s,
		progress:  views.NewMultiProgress(40, bars),
		width:     80,
		height:    24,
	}
}

// Init starts the TUI.
func (a *App) Init() tea.Cmd {
	return tea.Batch(
		a.spinner.Tick,
		a.startPipeline(),
	)
}

// ─── Update ──────────────────────────────────────────────────────────────────

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		return a, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			a.quitting = true
			return a, tea.Quit
		}

		// Handle confirm prompt
		if a.state == stateConfirmDelete {
			cmd := a.confirm.Update(msg)
			return a, cmd
		}

		// Any key exits from done state
		if a.state == stateDone {
			a.quitting = true
			return a, tea.Quit
		}

	case spinner.TickMsg:
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		return a, cmd

	case progressMsg:
		a.handleProgress(engine.ProgressEvent(msg))
		// Keep listening for more progress events
		return a, a.listenForProgress()

	case pipelineDoneMsg:
		return a.onPipelineDone(msg.result)

	case views.ConfirmResult:
		return a.handleConfirm(msg)

	case deleteDoneMsg:
		a.state = stateDone
		a.statusMsg = "Cleanup complete!"
		return a, nil
	}

	return a, nil
}

// ─── View ────────────────────────────────────────────────────────────────────

func (a *App) View() string {
	if a.quitting {
		return ""
	}

	var b strings.Builder

	// ── Header (always visible, fixed height) ──
	b.WriteString(styles.LogoStyle.Render(styles.Logo))
	b.WriteString("\n")
	b.WriteString(styles.MutedStyle.Render(fmt.Sprintf("  Target: %s", a.targetDir)))
	b.WriteString("\n")

	if a.cfg.Engine.DryRun {
		b.WriteString(styles.WarningStyle.Render("  ⚠ DRY RUN MODE — no files will be modified"))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// ── Body (state-specific, padded to fixed height) ──
	body := a.renderBody()
	b.WriteString(body)

	// Pad to minimum height to prevent jitter
	lines := strings.Count(b.String(), "\n")
	for lines < minViewHeight {
		b.WriteString("\n")
		lines++
	}

	// ── Footer ──
	if a.errMsg != "" {
		b.WriteString(styles.ErrorStyle.Render("  Error: " + a.errMsg))
		b.WriteString("\n")
	}

	return b.String()
}

func (a *App) renderBody() string {
	var b strings.Builder

	switch a.state {
	case stateScanning:
		b.WriteString(fmt.Sprintf("  %s %s\n\n",
			a.spinner.View(),
			styles.SubtitleStyle.Render("Scanning & organizing files...")))
		b.WriteString(a.progress.View())
		b.WriteString("\n")

	case stateProcessing:
		b.WriteString(fmt.Sprintf("  %s %s\n\n",
			a.spinner.View(),
			styles.SubtitleStyle.Render("Processing files...")))
		b.WriteString(a.progress.View())
		b.WriteString("\n")

	case stateConfirmDelete:
		if a.summary != nil {
			b.WriteString(a.summary.View())
		}
		b.WriteString(a.confirm.View())
		b.WriteString("\n")

	case stateDeleting:
		if a.summary != nil {
			b.WriteString(a.summary.View())
		}
		b.WriteString(fmt.Sprintf("\n  %s %s\n",
			a.spinner.View(),
			styles.SubtitleStyle.Render("Cleaning up originals...")))

	case stateDone:
		if a.summary != nil {
			b.WriteString(a.summary.View())
		}
		if a.statusMsg != "" {
			b.WriteString("\n")
			b.WriteString(styles.SuccessStyle.Render("  ✓ " + a.statusMsg))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(styles.MutedStyle.Render("  Press any key to exit"))
		b.WriteString("\n")
	}

	return b.String()
}

// ─── Pipeline Control ────────────────────────────────────────────────────────

// startPipeline launches the engine in a goroutine and returns a cmd to start
// listening for progress events.
func (a *App) startPipeline() tea.Cmd {
	ctx := context.Background()

	// Set up AI classifier if available
	var classifier engine.Classifier
	if a.aiClient != nil && a.cfg.AI.Enabled {
		if a.aiClient.CheckHealth(ctx) {
			classifier = ai.NewAIClassifier(a.aiClient, a.cfg.CategoryNames())
		}
	}

	pipeline := engine.NewPipeline(a.cfg, a.targetDir, classifier)
	a.progressCh = pipeline.ProgressChan()

	// Run pipeline in background goroutine — results come via channels
	resultCh := make(chan *engine.PipelineResult, 1)
	go func() {
		result := pipeline.Run(ctx)
		resultCh <- result
	}()

	// Return a batch: listen for progress AND listen for completion
	return tea.Batch(
		a.listenForProgress(),
		a.listenForCompletion(resultCh),
	)
}

// listenForProgress blocks on the progress channel and sends the next event
// as a tea.Msg. This is the standard bubbletea pattern for channel → message.
func (a *App) listenForProgress() tea.Cmd {
	ch := a.progressCh
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil // Channel closed, pipeline done
		}
		return progressMsg(ev)
	}
}

// listenForCompletion waits for the pipeline result.
func (a *App) listenForCompletion(resultCh <-chan *engine.PipelineResult) tea.Cmd {
	return func() tea.Msg {
		result := <-resultCh
		return pipelineDoneMsg{result: result}
	}
}

// ─── Event Handlers ──────────────────────────────────────────────────────────

func (a *App) handleProgress(ev engine.ProgressEvent) {
	switch ev.Phase {
	case engine.PhaseScanning:
		a.state = stateScanning
		a.progress.Update("Scanned", ev.Done, ev.TotalFiles)
	case engine.PhaseCategorizing:
		a.state = stateProcessing
		a.progress.Update("Categorized", ev.Done, ev.TotalFiles)
	case engine.PhaseCopying:
		a.state = stateProcessing
		if a.cfg.Engine.DryRun {
			a.progress.Update("Planned", ev.Done, ev.TotalFiles)
		} else {
			a.progress.Update("Copied", ev.Done, ev.TotalFiles)
		}
	case engine.PhaseVerifying:
		a.state = stateProcessing
		a.progress.Update("Verified", ev.Done, ev.TotalFiles)
	}
	a.progress.SetCurrentFile(ev.FileName)
}

func (a *App) onPipelineDone(result *engine.PipelineResult) (tea.Model, tea.Cmd) {
	a.pipelineResult = result
	a.summary = views.NewSummaryTable(result, a.cfg.Engine.DryRun, a.cfg.Engine.MoveMode)

	if a.cfg.Engine.DryRun {
		a.state = stateDone
		a.statusMsg = "Dry run complete — no files were modified."
		return a, nil
	}

	// Save history
	a.saveHistory()

	if !a.cfg.Engine.MoveMode {
		// In copy mode, ask if they want to delete originals
		a.state = stateConfirmDelete
		a.confirm = views.NewConfirm("Delete original files? (copies are in category folders)")
		return a, nil
	}

	a.state = stateDone
	a.statusMsg = "Files organized successfully!"
	return a, nil
}

func (a *App) handleConfirm(msg views.ConfirmResult) (tea.Model, tea.Cmd) {
	if !msg.Confirmed {
		a.statusMsg = "Originals kept. You now have copies in category folders."
		a.state = stateDone
		return a, nil
	}
	a.state = stateDeleting
	return a, a.deleteOriginals()
}

func (a *App) deleteOriginals() tea.Cmd {
	return func() tea.Msg {
		if a.pipelineResult == nil {
			return deleteDoneMsg{}
		}
		for _, cr := range a.pipelineResult.CopyResults {
			if cr.Error != nil || cr.DryRun || cr.Skipped {
				continue
			}
			info, err := os.Stat(cr.Source)
			if err != nil {
				continue
			}
			if info.IsDir() {
				os.RemoveAll(cr.Source)
			} else {
				os.Remove(cr.Source)
			}
		}
		return deleteDoneMsg{}
	}
}

func (a *App) saveHistory() {
	if a.pipelineResult == nil || a.cfg.Engine.DryRun {
		return
	}

	history, err := state.NewHistory()
	if err != nil {
		a.errMsg = fmt.Sprintf("Could not save history: %v", err)
		return
	}

	session := history.NewSession(a.targetDir, a.cfg.Engine.DryRun, a.cfg.Engine.MoveMode)
	for _, cr := range a.pipelineResult.CopyResults {
		if cr.Error != nil || cr.Skipped {
			continue
		}
		op := "copy"
		if a.cfg.Engine.MoveMode {
			op = "move"
		}
		session.Entries = append(session.Entries, state.HistoryEntry{
			Source:      cr.Source,
			Destination: cr.Destination,
			Category:    cr.Category,
			Operation:   op,
		})
	}

	a.session = session
	if err := history.SaveSession(session); err != nil {
		a.errMsg = fmt.Sprintf("Could not save history: %v", err)
	}
}
