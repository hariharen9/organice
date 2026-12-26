package views

import (
	"fmt"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// AISpinner shows live local AI classification activity and cache telemetry.
type AISpinner struct {
	spinner   spinner.Model
	fileName  string
	calls     int
	cacheHits int
	active    bool
}

// NewAISpinner creates a new AISpinner.
func NewAISpinner() AISpinner {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = styles.SpinnerStyle
	return AISpinner{spinner: s}
}

func (a *AISpinner) SetState(file string, calls, cacheHits int) {
	a.fileName = file
	a.calls = calls
	a.cacheHits = cacheHits
	a.active = file != "" || calls > 0 || cacheHits > 0
}

func (a *AISpinner) Clear() {
	a.fileName = ""
	a.active = false
}

func (a AISpinner) Init() tea.Cmd { return a.spinner.Tick }

func (a *AISpinner) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	a.spinner, cmd = a.spinner.Update(msg)
	return cmd
}

func (a AISpinner) View() string {
	if !a.active {
		return ""
	}
	stats := fmt.Sprintf("calls: %d  cache hits: %d", a.calls, a.cacheHits)
	if a.fileName != "" {
		return fmt.Sprintf("  %s %s %s  %s",
			a.spinner.View(),
			styles.AILabelStyle.Render("AI analyzing:"),
			styles.MutedStyle.Render(styles.TruncateLeftWidth(a.fileName, 32)),
			styles.DimStyle.Render("("+stats+")"),
		)
	}
	return fmt.Sprintf("  %s %s",
		styles.AIBadgeStyle.Render("AI"),
		styles.DimStyle.Render(stats),
	)
}
