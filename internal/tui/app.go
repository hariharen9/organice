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
	outputDir string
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
	cancelPipeline context.CancelFunc // cancels the pipeline goroutine on quit

	// Phase state for accurate progress display
	lastTotal int // last known total from any phase
	lastPhase engine.Phase

	statusMsg string
	errMsg    string
	width     int
	height    int
	quitting  bool
}

// NewApp creates the root TUI application.
func NewApp(cfg *config.Config, targetDir, outputDir string, aiClient *ai.Client) *App {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = styles.SpinnerStyle

	// Configure progress bars based on mode
	bars := []string{"Scanned", "Categorized", "Copied", "Verified"}
	if cfg.Engine.DryRun {
		bars = []string{"Scanned", "Categorized", "Planned"}
	}

	return &App{
		cfg:       cfg,
		targetDir: targetDir,
		outputDir: outputDir,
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
		// Adapt progress bar width to terminal width
		barWidth := a.width - 30
		if barWidth < 20 {
			barWidth = 20
		}
		if barWidth > 60 {
			barWidth = 60
		}
		a.progress.SetBarWidth(barWidth)
		return a, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			a.quitting = true
			// Cancel the pipeline goroutine
			if a.cancelPipeline != nil {
				a.cancelPipeline()
			}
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

	// ── Header (always visible) ──
	b.WriteString(styles.LogoStyle.Render(styles.Logo))
	b.WriteString("\n")

	// Target info
	targetInfo := fmt.Sprintf("  📂 Source: %s", a.targetDir)
	if a.outputDir != a.targetDir {
		targetInfo += fmt.Sprintf("\n  📁 Output: %s", a.outputDir)
	}
	b.WriteString(styles.MutedStyle.Render(targetInfo))
	b.WriteString("\n")

	// Mode badges
	var badges []string
	if a.cfg.Engine.DryRun {
		badges = append(badges, styles.WarningStyle.Render("⚠ DRY RUN"))
	}
	if a.cfg.Engine.MoveMode {
		badges = append(badges, styles.AccentStyle.Render("⇄ MOVE"))
	}
	if a.cfg.AI.Enabled {
		badges = append(badges, styles.AIBadgeStyle.Render("🧠 AI"))
	}
	if a.cfg.Engine.Recursive {
		badges = append(badges, styles.MutedStyle.Render("↻ RECURSIVE"))
	}
	if len(badges) > 0 {
		b.WriteString("  " + strings.Join(badges, "  "))
		b.WriteString("\n")
	}
	b.WriteString("\n")

	// ── Body (state-specific) ──
	b.WriteString(a.renderBody())

	// ── Footer ──
	if a.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("  ✗ " + a.errMsg))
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
			styles.SubtitleStyle.Render("Scanning files...")))
		b.WriteString(a.progress.View())
		b.WriteString("\n")

	case stateProcessing:
		label := "Organizing files..."
		if a.cfg.AI.Enabled {
			label = "Organizing files (AI active)..."
		}
		b.WriteString(fmt.Sprintf("  %s %s\n\n",
			a.spinner.View(),
			styles.SubtitleStyle.Render(label)))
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
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelPipeline = cancel

	// Set up AI classifier if available
	var classifier engine.Classifier
	if a.aiClient != nil && a.cfg.AI.Enabled {
		if a.aiClient.CheckHealth(ctx) {
			classifier = ai.NewAIClassifier(a.aiClient, a.cfg.CategoryNames())
		} else {
			// AI configured but Ollama not available — disable silently
			a.cfg.AI.Enabled = false
		}
	}

	pipeline := engine.NewPipeline(a.cfg, a.targetDir, classifier,
		engine.WithOutputDir(a.outputDir),
	)
	a.progressCh = pipeline.ProgressChan()

	// Run pipeline in background goroutine
	resultCh := make(chan *engine.PipelineResult, 1)
	go func() {
		defer cancel() // always clean up context
		result := pipeline.Run(ctx)
		resultCh <- result
	}()

	// Return a batch: listen for progress AND listen for completion
	return tea.Batch(
		a.listenForProgress(),
		a.listenForCompletion(resultCh),
	)
}

// listenForProgress blocks on the progress channel and sends the next event as a tea.Msg.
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
		// During scan, TotalFiles is 0 (unknown); Done is a running count
		// Show the scan count without a percentage
		a.progress.UpdateCount("Scanned", ev.Done)

	case engine.PhaseCategorizing:
		a.state = stateProcessing
		// After scan we have the real total
		if ev.TotalFiles > 0 {
			a.lastTotal = ev.TotalFiles
		}
		a.progress.Update("Scanned", a.lastTotal, a.lastTotal) // mark scan complete
		a.progress.Update("Categorized", ev.Done, ev.TotalFiles)

	case engine.PhaseCopying:
		a.state = stateProcessing
		if ev.TotalFiles > 0 {
			a.lastTotal = ev.TotalFiles
		}
		label := "Copied"
		if a.cfg.Engine.DryRun {
			label = "Planned"
		}
		a.progress.Update(label, ev.Done, ev.TotalFiles)

	case engine.PhaseVerifying:
		a.state = stateProcessing
		a.progress.Update("Verified", ev.Done, ev.TotalFiles)
	}

	a.progress.SetCurrentFile(ev.FileName, ev.Category)
	a.lastPhase = ev.Phase
}

func (a *App) onPipelineDone(result *engine.PipelineResult) (tea.Model, tea.Cmd) {
	a.pipelineResult = result
	a.summary = views.NewSummaryTable(result, a.cfg.Engine.DryRun, a.cfg.Engine.MoveMode)

	if a.cfg.Engine.DryRun {
		a.state = stateDone
		a.statusMsg = fmt.Sprintf("Dry run complete — %d files scanned, no modifications made.", result.Scanned)
		return a, nil
	}

	// Save history
	a.saveHistory()

	if !a.cfg.Engine.MoveMode {
		// In copy mode, ask if they want to delete originals
		a.state = stateConfirmDelete
		a.confirm = views.NewConfirm("Delete original files? (copies are safely in category folders)")
		return a, nil
	}

	a.state = stateDone
	a.statusMsg = fmt.Sprintf("Done! %d files organized, %d duplicates found.",
		result.Copied, result.Duplicates)
	return a, nil
}

func (a *App) handleConfirm(msg views.ConfirmResult) (tea.Model, tea.Cmd) {
	if !msg.Confirmed {
		a.statusMsg = "Originals kept. Copies are in the category folders."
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
			// Only delete if destination was created successfully
			if _, err := os.Stat(cr.Destination); err != nil {
				continue // destination doesn't exist — skip deletion for safety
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
			Size:        cr.Size,
		})
	}

	a.session = session
	if err := history.SaveSession(session); err != nil {
		a.errMsg = fmt.Sprintf("Could not save history: %v", err)
	}
}
