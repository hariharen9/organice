package views

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// ConfirmResult is sent when the user decides.
type ConfirmResult struct {
	Confirmed bool
}

// Confirm is a keyboard-navigable yes/no prompt (defaults to No for safety).
type Confirm struct {
	question string
	selected int // 0 = Yes, 1 = No
	decided  bool
	result   bool
}

func NewConfirm(question string) Confirm {
	return Confirm{
		question: question,
		selected: 1,
	}
}

func (c *Confirm) Update(msg tea.Msg) tea.Cmd {
	if c.decided {
		return nil
	}
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "left", "h", "tab", "right", "l", "shift+tab":
			c.selected = (c.selected + 1) % 2
		case "enter", " ":
			c.decided = true
			c.result = c.selected == 0
			return func() tea.Msg { return ConfirmResult{Confirmed: c.result} }
		case "y", "Y":
			c.decided = true
			c.result = true
			return func() tea.Msg { return ConfirmResult{Confirmed: true} }
		case "n", "N":
			c.decided = true
			c.result = false
			return func() tea.Msg { return ConfirmResult{Confirmed: false} }
		}
	}
	return nil
}

func (c Confirm) View() string {
	var b strings.Builder
	b.WriteString("\n  " + styles.WarningStyle.Render("? ") + styles.BoldStyle.Render(c.question) + "\n\n")

	yes := "  Yes  "
	no := "  No  "
	if c.selected == 0 {
		b.WriteString(fmt.Sprintf("    %s   %s", styles.ConfirmSelectedStyle.Render(yes), styles.ConfirmUnselectedStyle.Render(no)))
	} else {
		b.WriteString(fmt.Sprintf("    %s   %s", styles.ConfirmUnselectedStyle.Render(yes), styles.ConfirmSelectedStyle.Render(no)))
	}
	b.WriteString("\n\n    " + styles.MutedStyle.Render("← → select  •  Enter confirm  •  y/n shortcut") + "\n")
	return b.String()
}
