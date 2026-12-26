package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/ai"
	"github.com/hariharen9/organice/internal/config"
	"github.com/hariharen9/organice/internal/engine"
	"github.com/hariharen9/organice/internal/state"
	"github.com/hariharen9/organice/internal/tui/styles"
	"github.com/hariharen9/organice/internal/tui/views"
)

type appState int

const (
	stateProbingAI appState = iota
	statePlanning
	statePlanReview
	stateExecuting
	stateConfirmDelete
	stateDeleting
	stateDone
	stateViewingLog
)

type aiProbeMsg struct {
	status ai.HealthStatus
}

type progressMsg engine.ProgressEvent

type planDoneMsg struct {
	plan *engine.Plan
}

type execDoneMsg struct {
	result *engine.ExecResult
}

type deleteDoneMsg struct {
	res engine.DeleteOriginalsResult
}

type undoDoneMsg struct {
	res *state.UndoResult
	err error
}

type exportDoneMsg struct {
	jsonPath string
	csvPath  string
	err      error
}

// App is the root Bubbletea model for Organice v3.
type App struct {
	cfg       *config.Config
	targetDir string
	outputDir string
	aiClient  *ai.Client
	history   *state.History
	autoYes   bool

	state      appState
	spinner    spinner.Model
	aiSpinner  views.AISpinner
	progress   *views.MultiProgress
	planReview *views.PlanReview
	summary    *views.SummaryTable
	confirm    views.Confirm

	aiStatusText string
	aiActive     bool
	classifier   *ai.AIClassifier

	plan       *engine.Plan
	execResult *engine.ExecResult

	progressCh     chan engine.ProgressEvent
	cancelPipeline context.CancelFunc
	logMu          sync.Mutex
	aiCurrentFile  string

	statusMsg string
	errMsg    string
	logScroll int
	width     int
	height    int
	quitting  bool
}

// AppOptions configures TUI runtime behavior.
type AppOptions struct {
	AutoYes bool
	History *state.History
}

// NewApp creates the root Bubbletea application.
func NewApp(cfg *config.Config, targetDir, outputDir string, aiClient *ai.Client, opts AppOptions) *App {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = styles.SpinnerStyle

	aiStatus := "disabled (--no-ai or config)"
	if cfg.AI.Enabled && aiClient != nil {
		aiStatus = "probing " + cfg.AI.Model + "…"
	}

	return &App{
		cfg:          cfg,
		targetDir:    targetDir,
		outputDir:    outputDir,
		aiClient:     aiClient,
		history:      opts.History,
		autoYes:      opts.AutoYes,
		state:        statePlanning,
		spinner:      s,
		aiSpinner:    views.NewAISpinner(),
		progress:     views.NewMultiProgress(36, []string{"Scanned", "Categorized", "Deduped"}),
		aiStatusText: aiStatus,
		progressCh:   make(chan engine.ProgressEvent, 512),
		width:        100,
		height:       30,
	}
}

func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		a.spinner.Tick,
		a.aiSpinner.Init(),
	}
	if a.cfg.AI.Enabled && a.aiClient != nil {
		a.state = stateProbingAI
		cmds = append(cmds, a.probeAI())
	} else {
		a.state = statePlanning
		cmds = append(cmds, a.startPlanning(), a.listenProgress())
	}
	return tea.Batch(cmds...)
}

func (a *App) probeAI() tea.Cmd {
	client := a.aiClient
	return func() tea.Msg {
		st := client.Probe(context.Background())
		return aiProbeMsg{status: st}
	}
}

func (a *App) startPlanning() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelPipeline = cancel

	var cls engine.Classifier
	if a.classifier != nil {
		cls = a.classifier
	}

	planner := engine.NewPlanner(a.cfg, a.targetDir, a.outputDir, cls,
		engine.WithAIStatus(a.aiActive, a.aiStatusText),
	)
	ch := a.progressCh
	a.progress.SetStarted(time.Now())

	return func() tea.Msg {
		defer cancel()
		plan := planner.Build(ctx, func(ev engine.ProgressEvent) {
			sendEvent(ch, ev)
		})
		return planDoneMsg{plan: plan}
	}
}

func (a *App) startExecution() tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelPipeline = cancel

	bars := []string{"Executed", "Verified"}
	if a.plan.DryRun || !a.cfg.Engine.Verify {
		bars = []string{"Executed"}
	}
	a.progress = views.NewMultiProgress(a.calcBarWidth(), bars)
	a.progress.SetStarted(time.Now())

	exec := engine.NewExecutor(a.cfg, a.history)
	plan := a.plan
	ch := a.progressCh

	return func() tea.Msg {
		defer cancel()
		res := exec.Execute(ctx, plan, func(ev engine.ProgressEvent) {
			sendEvent(ch, ev)
		})
		return execDoneMsg{result: res}
	}
}

func sendEvent(ch chan engine.ProgressEvent, ev engine.ProgressEvent) {
	if ch == nil {
		return
	}
	if ev.Important {
		select {
		case ch <- ev:
		case <-time.After(100 * time.Millisecond):
		}
		return
	}
	select {
	case ch <- ev:
	default:
	}
}

func (a *App) listenProgress() tea.Cmd {
	ch := a.progressCh
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return progressMsg(ev)
	}
}

func (a *App) calcBarWidth() int {
	w := a.width - 42
	if w < 18 {
		w = 18
	}
	if w > 52 {
		w = 52
	}
	return w
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		a.progress.SetBarWidth(a.calcBarWidth())
		if a.planReview != nil {
			a.planReview.SetSize(a.width, a.height)
		}
		return a, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			a.quitting = true
			if a.cancelPipeline != nil {
				a.cancelPipeline()
			}
			return a, tea.Quit
		}

		switch a.state {
		case statePlanReview:
			if msg.String() == "q" {
				a.quitting = true
				return a, tea.Quit
			}
			return a, a.planReview.Update(msg)

		case stateConfirmDelete:
			return a, a.confirm.Update(msg)

		case stateViewingLog:
			switch msg.String() {
			case "q", "esc", "l":
				a.state = stateDone
			case "up", "k":
				if a.logScroll > 0 {
					a.logScroll--
				}
			case "down", "j":
				a.logScroll++
			}
			return a, nil

		case stateDone:
			switch msg.String() {
			case "q", "esc", "enter":
				a.quitting = true
				return a, tea.Quit
			case "l":
				a.logScroll = 0
				a.state = stateViewingLog
				return a, nil
			case "e":
				return a, a.exportReports()
			case "u":
				if a.execResult != nil && a.execResult.SessionID != "" && !a.execResult.DryRun {
					a.statusMsg = "Undoing session…"
					return a, a.undoCurrentSession()
				}
			}
			return a, nil

		default:
			if msg.String() == "q" {
				a.quitting = true
				if a.cancelPipeline != nil {
					a.cancelPipeline()
				}
				return a, tea.Quit
			}
		}

	case spinner.TickMsg:
		var cmds []tea.Cmd
		var c1 tea.Cmd
		a.spinner, c1 = a.spinner.Update(msg)
		cmds = append(cmds, c1)
		cmds = append(cmds, a.aiSpinner.Update(msg))
		return a, tea.Batch(cmds...)

	case aiProbeMsg:
		st := msg.status
		if st.Available && st.ModelFound {
			a.aiActive = true
			a.aiStatusText = fmt.Sprintf("%s ready", st.Model)
			var opts []ai.ClassifierOption
			opts = append(opts,
				ai.WithRedactSensitive(a.cfg.AI.RedactSensitive),
				ai.WithMaxPreviewBytes(a.cfg.AI.MaxPreviewBytes),
				ai.WithMaxConcurrent(a.cfg.AI.MaxConcurrent),
				ai.WithOnStart(func(fn string) {
					a.logMu.Lock()
					a.aiCurrentFile = fn
					a.logMu.Unlock()
				}),
			)
			if a.cfg.AI.CacheEnabled {
				if cache, err := ai.NewCache(); err == nil {
					opts = append(opts, ai.WithCache(cache))
				}
			}
			a.classifier = ai.NewAIClassifier(a.aiClient, a.cfg.CategoryNames(), opts...)
		} else {
			a.aiActive = false
			a.aiStatusText = "offline (" + st.Reason + " — using rules + magic bytes)"
		}
		a.state = statePlanning
		return a, tea.Batch(a.startPlanning(), a.listenProgress())

	case progressMsg:
		a.handleProgress(engine.ProgressEvent(msg))
		return a, a.listenProgress()

	case planDoneMsg:
		a.plan = msg.plan
		a.aiSpinner.Clear()

		if len(a.plan.Items) == 0 {
			a.execResult = &engine.ExecResult{
				Status:    "completed",
				TargetDir: a.targetDir,
				OutputDir: a.outputDir,
				DryRun:    a.cfg.Engine.DryRun,
				MoveMode:  a.cfg.Engine.MoveMode,
			}
			a.summary = views.NewSummaryTable(a.execResult)
			a.state = stateDone
			a.statusMsg = "No files to organize — directory is already clean!"
			return a, nil
		}

		if a.autoYes {
			a.state = stateExecuting
			return a, a.startExecution()
		}

		a.planReview = views.NewPlanReview(a.plan, a.cfg.CategoryNames(), a.width, a.height)
		a.state = statePlanReview
		return a, nil

	case views.PlanActionMsg:
		if !msg.Approved {
			a.quitting = true
			return a, tea.Quit
		}
		a.state = stateExecuting
		return a, a.startExecution()

	case execDoneMsg:
		a.execResult = msg.result
		a.summary = views.NewSummaryTable(a.execResult)

		if a.execResult.DryRun {
			a.state = stateDone
			a.statusMsg = fmt.Sprintf("Dry run complete — %d items planned, zero changes made.", a.execResult.Organized+a.execResult.Duplicates)
			return a, nil
		}

		if !a.execResult.MoveMode && a.execResult.Organized > 0 && a.execResult.VerifyFails == 0 && a.execResult.Status == "completed" {
			a.state = stateConfirmDelete
			a.confirm = views.NewConfirm("Delete original files? (verified copies are in category folders; undo will restore them)")
			return a, nil
		}

		a.state = stateDone
		if a.execResult.Status == "cancelled" {
			a.statusMsg = fmt.Sprintf("Cancelled — %d completed operations saved to history for undo.", a.execResult.Organized+a.execResult.Duplicates)
		} else {
			a.statusMsg = fmt.Sprintf("Done! %d organized, %d duplicates, %d errors.", a.execResult.Organized, a.execResult.Duplicates, a.execResult.Errors)
		}
		return a, nil

	case views.ConfirmResult:
		if !msg.Confirmed {
			a.state = stateDone
			a.statusMsg = "Originals kept safely. Copies are in your category folders."
			return a, nil
		}
		a.state = stateDeleting
		res := a.execResult
		hist := a.history
		return a, func() tea.Msg {
			delRes := engine.DeleteOriginalsAfterCopy(res, hist)
			return deleteDoneMsg{res: delRes}
		}

	case deleteDoneMsg:
		a.state = stateDone
		if len(msg.res.Errors) > 0 {
			a.errMsg = fmt.Sprintf("%d original(s) could not be deleted", len(msg.res.Errors))
		}
		a.statusMsg = fmt.Sprintf("Removed %d original(s) (%d skipped). Undo will safely restore copies.", msg.res.Deleted, msg.res.Skipped)
		return a, nil

	case undoDoneMsg:
		if msg.err != nil {
			a.errMsg = fmt.Sprintf("Undo failed: %v", msg.err)
		} else {
			a.statusMsg = fmt.Sprintf("Undone! Restored %d item(s), removed %d empty dir(s).", msg.res.Restored, msg.res.RemovedDirs)
			a.execResult.SessionID = ""
		}
		return a, nil

	case exportDoneMsg:
		if msg.err != nil {
			a.errMsg = fmt.Sprintf("Export failed: %v", msg.err)
		} else {
			a.statusMsg = fmt.Sprintf("Reports saved: %s & %s", filepath.Base(msg.jsonPath), filepath.Base(msg.csvPath))
		}
		return a, nil
	}

	return a, nil
}

func (a *App) handleProgress(ev engine.ProgressEvent) {
	switch ev.Phase {
	case engine.PhaseScanning:
		if ev.TotalFiles > 0 {
			a.progress.Update("Scanned", ev.Done, ev.TotalFiles, "")
		} else {
			a.progress.UpdateCount("Scanned", ev.Done)
		}
	case engine.PhaseCategorizing:
		a.progress.Update("Categorized", ev.Done, ev.TotalFiles, "")
		a.logMu.Lock()
		aiFile := a.aiCurrentFile
		a.logMu.Unlock()
		a.aiSpinner.SetState(aiFile, ev.AICalls, ev.AICacheHits)
	case engine.PhaseDeduping:
		a.progress.Update("Deduped", ev.Done, ev.TotalFiles, ev.Detail)
	case engine.PhaseExecuting:
		a.progress.Update("Executed", ev.Done, ev.TotalFiles, "")
		a.progress.SetBytes(ev.BytesDone, ev.BytesTotal)
		a.progress.SetErrors(ev.Errors)
		a.progress.PushFeed(ev)
	case engine.PhaseVerifying:
		a.progress.Update("Verified", ev.Done, ev.TotalFiles, ev.Detail)
		a.progress.SetErrors(ev.Errors)
		if ev.Status == "error" {
			a.progress.PushFeed(ev)
		}
	}
}

func (a *App) exportReports() tea.Cmd {
	res := a.execResult
	outDir := a.outputDir
	return func() tea.Msg {
		ts := time.Now().Format("20060102-150405")
		jp := filepath.Join(outDir, fmt.Sprintf("organice-report-%s.json", ts))
		cp := filepath.Join(outDir, fmt.Sprintf("organice-report-%s.csv", ts))
		if err := engine.ExportResultJSON(res, jp); err != nil {
			return exportDoneMsg{err: err}
		}
		if err := engine.ExportResultCSV(res, cp); err != nil {
			return exportDoneMsg{err: err}
		}
		return exportDoneMsg{jsonPath: jp, csvPath: cp}
	}
}

func (a *App) undoCurrentSession() tea.Cmd {
	sid := a.execResult.SessionID
	return func() tea.Msg {
		res, err := state.UndoWithOptions(state.UndoOptions{SessionID: sid})
		return undoDoneMsg{res: res, err: err}
	}
}

func (a *App) View() string {
	if a.quitting {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n" + styles.LogoStyle.Render(styles.Logo) + "\n")
	b.WriteString(styles.MutedStyle.Render(fmt.Sprintf("  Source: %s", a.targetDir)))
	if a.outputDir != a.targetDir {
		b.WriteString("\n" + styles.MutedStyle.Render(fmt.Sprintf("  Output: %s", a.outputDir)))
	}
	b.WriteString("\n")

	// Honest status badges
	var badges []string
	if a.cfg.Engine.DryRun {
		badges = append(badges, styles.Pill("DRY RUN", styles.ColorWarning))
	}
	if a.cfg.Engine.MoveMode || (a.plan != nil && a.plan.MoveMode) {
		badges = append(badges, styles.Pill("MOVE", styles.ColorAccent))
	} else {
		badges = append(badges, styles.Pill("COPY", styles.ColorSuccess))
	}
	if a.cfg.Engine.Recursive {
		badges = append(badges, styles.Pill("RECURSIVE", styles.ColorSecondary))
	}
	if a.cfg.Engine.Verify {
		badges = append(badges, styles.Pill("VERIFY", styles.ColorTeal))
	}
	b.WriteString("  " + strings.Join(badges, " ") + "\n")

	aiBadge := styles.DimStyle.Render("  AI: " + a.aiStatusText)
	if a.aiActive {
		aiBadge = styles.AIBadgeStyle.Render("  AI: " + a.aiStatusText)
	}
	b.WriteString(aiBadge + "\n\n")

	switch a.state {
	case stateProbingAI:
		b.WriteString(fmt.Sprintf("  %s %s\n", a.spinner.View(), styles.SubtitleStyle.Render("Checking local Ollama availability…")))

	case statePlanning:
		b.WriteString(fmt.Sprintf("  %s %s\n\n", a.spinner.View(), styles.SubtitleStyle.Render("Building organization plan (zero files modified)…")))
		b.WriteString(a.progress.View())
		if av := a.aiSpinner.View(); av != "" {
			b.WriteString("\n" + av + "\n")
		}

	case statePlanReview:
		b.WriteString(a.planReview.View())

	case stateExecuting:
		b.WriteString(fmt.Sprintf("  %s %s\n\n", a.spinner.View(), styles.SubtitleStyle.Render("Executing approved plan…")))
		b.WriteString(a.progress.View())

	case stateConfirmDelete:
		if a.summary != nil {
			b.WriteString(a.summary.View())
		}
		b.WriteString(a.confirm.View())

	case stateDeleting:
		if a.summary != nil {
			b.WriteString(a.summary.View())
		}
		b.WriteString(fmt.Sprintf("\n  %s %s\n", a.spinner.View(), styles.SubtitleStyle.Render("Cleaning up verified originals…")))

	case stateViewingLog:
		b.WriteString(a.renderLogView())

	case stateDone:
		if a.summary != nil {
			b.WriteString(a.summary.View())
		}
		if a.statusMsg != "" {
			b.WriteString("\n  " + styles.SuccessStyle.Render("✓ "+a.statusMsg) + "\n")
		}
		if a.errMsg != "" {
			b.WriteString("  " + styles.ErrorStyle.Render("✗ "+a.errMsg) + "\n")
		}
		var actions []string
		actions = append(actions, styles.KeyStyle.Render("e")+" Export Report")
		actions = append(actions, styles.KeyStyle.Render("l")+" View Log")
		if a.execResult != nil && a.execResult.SessionID != "" && !a.execResult.DryRun {
			actions = append(actions, styles.KeyStyle.Render("u")+" Undo Session")
		}
		actions = append(actions, styles.KeyStyle.Render("q")+" Quit")
		b.WriteString("\n  " + strings.Join(actions, "  •  ") + "\n")
	}

	return b.String()
}

func (a *App) renderLogView() string {
	var lines []string
	if a.plan != nil && len(a.plan.Warnings) > 0 {
		lines = append(lines, styles.WarningStyle.Render(fmt.Sprintf("── Warnings (%d) ──", len(a.plan.Warnings))))
		for _, w := range a.plan.Warnings {
			lines = append(lines, "  "+styles.WarningStyle.Render(w.Error()))
		}
		lines = append(lines, "")
	}
	if a.execResult != nil && len(a.execResult.ErrorList) > 0 {
		lines = append(lines, styles.ErrorStyle.Render(fmt.Sprintf("── Errors (%d) ──", len(a.execResult.ErrorList))))
		for _, e := range a.execResult.ErrorList {
			lines = append(lines, "  "+styles.ErrorStyle.Render(e.Error()))
		}
		lines = append(lines, "")
	}
	if a.execResult != nil {
		lines = append(lines, styles.BoldStyle.Render(fmt.Sprintf("── Items (%d) ──", len(a.execResult.Items))))
		for _, ir := range a.execResult.Items {
			st := "OK"
			if ir.Error != nil {
				st = "ERR"
			} else if !ir.Executed {
				st = "SKIP"
			}
			lines = append(lines, fmt.Sprintf("  [%s] %s %s → %s (%s)",
				st, styles.MethodBadge(ir.Item.Method), ir.Item.Name, ir.Item.Category, ir.Item.Reason))
		}
	}

	maxLines := a.height - 10
	if maxLines < 8 {
		maxLines = 8
	}
	if a.logScroll > len(lines)-maxLines {
		a.logScroll = maxInt(0, len(lines)-maxLines)
	}
	end := a.logScroll + maxLines
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	for _, l := range lines[a.logScroll:end] {
		b.WriteString(l + "\n")
	}
	b.WriteString("\n  " + styles.KeyStyle.Render("↑/↓") + " Scroll  •  " + styles.KeyStyle.Render("q/Esc/l") + " Back to Summary\n")
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
