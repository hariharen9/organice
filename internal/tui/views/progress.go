package views

import (
	"fmt"
	"strings"

	"github.com/hariharen9/organice/internal/tui/styles"
)

// ProgressBar renders a single labelled progress bar.
type ProgressBar struct {
	Label   string
	Current int
	Total   int
	Width   int
}

// NewProgressBar creates a progress bar with sensible defaults.
func NewProgressBar(label string, width int) *ProgressBar {
	if width <= 0 {
		width = 40
	}
	return &ProgressBar{
		Label: label,
		Width: width,
	}
}

// Update sets the current progress values.
func (p *ProgressBar) Update(current, total int) {
	p.Current = current
	p.Total = total
}

// UpdateCount updates only the count (used during scanning when total is unknown).
func (p *ProgressBar) UpdateCount(count int) {
	p.Current = count
	p.Total = 0 // unknown
}

// SetWidth updates the bar width.
func (p *ProgressBar) SetWidth(w int) {
	if w > 0 {
		p.Width = w
	}
}

// View renders the progress bar.
func (p *ProgressBar) View() string {
	labelStr := styles.ProgressLabelStyle.Render(p.Label)

	// No total known (e.g. during scanning phase)
	if p.Total <= 0 {
		if p.Current > 0 {
			return fmt.Sprintf("%s %s",
				labelStr,
				styles.MutedStyle.Render(fmt.Sprintf("found %d...", p.Current)),
			)
		}
		return fmt.Sprintf("%s %s", labelStr, styles.MutedStyle.Render("waiting..."))
	}

	pct := float64(p.Current) / float64(p.Total)
	if pct > 1 {
		pct = 1
	}

	filled := int(pct * float64(p.Width))
	empty := p.Width - filled

	bar := styles.ProgressBarFill.Render(strings.Repeat("█", filled)) +
		styles.ProgressBarEmpty.Render(strings.Repeat("░", empty))

	pctStr := fmt.Sprintf("%3.0f%%", pct*100)

	return fmt.Sprintf("%s %s %s %s",
		labelStr,
		bar,
		styles.ProgressPercent.Render(pctStr),
		styles.MutedStyle.Render(fmt.Sprintf("(%d/%d)", p.Current, p.Total)),
	)
}

// MultiProgress manages multiple progress bars for the pipeline.
type MultiProgress struct {
	Bars        map[string]*ProgressBar
	order       []string
	fileName    string
	category    string
	width       int
}

// NewMultiProgress creates a multi-bar progress display with default bars.
func NewMultiProgress(width int, barNames []string) *MultiProgress {
	if len(barNames) == 0 {
		barNames = []string{"Scanned", "Categorized", "Copied", "Verified"}
	}
	mp := &MultiProgress{
		Bars:  make(map[string]*ProgressBar),
		order: barNames,
		width: width,
	}

	for _, name := range mp.order {
		mp.Bars[name] = NewProgressBar(name, width)
	}

	return mp
}

// SetBarWidth updates the width of all bars.
func (mp *MultiProgress) SetBarWidth(w int) {
	mp.width = w
	for _, bar := range mp.Bars {
		bar.SetWidth(w)
	}
}

// SetCurrentFile updates the currently processing filename and category.
func (mp *MultiProgress) SetCurrentFile(name, category string) {
	mp.fileName = name
	mp.category = category
}

// Update updates a specific progress bar with known total.
func (mp *MultiProgress) Update(name string, current, total int) {
	if bar, ok := mp.Bars[name]; ok {
		bar.Update(current, total)
	}
}

// UpdateCount updates a progress bar when total is unknown (e.g. during scan).
func (mp *MultiProgress) UpdateCount(name string, count int) {
	if bar, ok := mp.Bars[name]; ok {
		bar.UpdateCount(count)
	}
}

// View renders all progress bars.
func (mp *MultiProgress) View() string {
	var b strings.Builder

	for _, name := range mp.order {
		if bar, ok := mp.Bars[name]; ok {
			b.WriteString("  ")
			b.WriteString(bar.View())
			b.WriteString("\n")
		}
	}

	if mp.fileName != "" {
		b.WriteString("\n")
		b.WriteString(styles.MutedStyle.Render("  ► "))
		// Truncate long filenames
		name := mp.fileName
		maxLen := 45
		if len(name) > maxLen {
			name = "…" + name[len(name)-maxLen+1:]
		}
		b.WriteString(styles.SubtitleStyle.Render(name))
		if mp.category != "" {
			b.WriteString(styles.MutedStyle.Render("  →  " + mp.category))
		}
	}

	return b.String()
}
