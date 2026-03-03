package views

import (
	"fmt"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// AISpinner shows an animated spinner when the AI is analyzing a file.
type AISpinner struct {
	spinner  spinner.Model
	fileName string
	active   bool
}

// NewAISpinner creates a new AI analysis spinner.
func NewAISpinner() AISpinner {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = styles.SpinnerStyle
	return AISpinner{
		spinner: s,
	}
}

// SetFile sets the filename being analyzed.
func (a *AISpinner) SetFile(name string) {
	a.fileName = name
	a.active = name != ""
}

// IsActive returns whether the spinner is currently active.
func (a *AISpinner) IsActive() bool {
	return a.active
}

// Init returns the spinner's initial command.
func (a AISpinner) Init() tea.Cmd {
	return a.spinner.Tick
}

// Update handles spinner tick messages.
func (a *AISpinner) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	a.spinner, cmd = a.spinner.Update(msg)
	return cmd
}

// View renders the spinner with the AI label.
func (a AISpinner) View() string {
	if !a.active {
		return ""
	}

	name := a.fileName
	if len(name) > 40 {
		name = "..." + name[len(name)-37:]
	}

	return fmt.Sprintf("\n  %s %s %s",
		a.spinner.View(),
		styles.AILabelStyle.Render("AI analyzing:"),
		styles.MutedStyle.Render(name),
	)
}
