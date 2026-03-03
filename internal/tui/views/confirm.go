package views

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// ConfirmResult is sent when the user makes a selection.
type ConfirmResult struct {
	Confirmed bool
}

// Confirm is a keyboard-navigable yes/no prompt.
type Confirm struct {
	question string
	selected int // 0 = Yes, 1 = No
	decided  bool
	result   bool
}

// NewConfirm creates a new confirm prompt.
func NewConfirm(question string) Confirm {
	return Confirm{
		question: question,
		selected: 1, // Default to "No" for safety
	}
}

// Decided returns whether the user has made a choice and what it was.
func (c Confirm) Decided() (bool, bool) {
	return c.decided, c.result
}

// Update handles key input for the confirm prompt.
func (c *Confirm) Update(msg tea.Msg) tea.Cmd {
	if c.decided {
		return nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "left", "h", "tab":
			c.selected = (c.selected + 1) % 2
		case "right", "l", "shift+tab":
			c.selected = (c.selected + 1) % 2
		case "enter", " ":
			c.decided = true
			c.result = c.selected == 0
			return func() tea.Msg {
				return ConfirmResult{Confirmed: c.result}
			}
		case "y", "Y":
			c.decided = true
			c.result = true
			return func() tea.Msg {
				return ConfirmResult{Confirmed: true}
			}
		case "n", "N":
			c.decided = true
			c.result = false
			return func() tea.Msg {
				return ConfirmResult{Confirmed: false}
			}
		}
	}
	return nil
}

// View renders the confirm prompt.
func (c Confirm) View() string {
	var b strings.Builder

	b.WriteString("\n")
	b.WriteString(styles.WarningStyle.Render("  ? "))
	b.WriteString(styles.BoldStyle.Render(c.question))
	b.WriteString("\n\n")

	yes := "  Yes  "
	no := "  No  "

	if c.selected == 0 {
		b.WriteString(fmt.Sprintf("    %s   %s",
			styles.ConfirmSelectedStyle.Render(yes),
			styles.ConfirmUnselectedStyle.Render(no),
		))
	} else {
		b.WriteString(fmt.Sprintf("    %s   %s",
			styles.ConfirmUnselectedStyle.Render(yes),
			styles.ConfirmSelectedStyle.Render(no),
		))
	}

	b.WriteString("\n\n")
	b.WriteString(styles.MutedStyle.Render("    ← → to select  •  Enter to confirm  •  y/n shortcut"))

	return b.String()
}
