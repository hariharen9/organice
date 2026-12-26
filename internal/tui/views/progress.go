package views

import (
	"fmt"
	"strings"
	"time"

	"github.com/hariharen9/organice/internal/engine"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// ProgressBar renders a single labeled progress bar with optional byte/speed readout.
type ProgressBar struct {
	Label   string
	Current int
	Total   int
	Width   int
	Detail  string
}

// NewProgressBar creates a progress bar.
func NewProgressBar(label string, width int) *ProgressBar {
	if width <= 0 {
		width = 36
	}
	return &ProgressBar{Label: label, Width: width}
}

func (p *ProgressBar) Update(current, total int, detail string) {
	p.Current = current
	p.Total = total
	if detail != "" {
		p.Detail = detail
	}
}

func (p *ProgressBar) UpdateCount(count int) {
	p.Current = count
	p.Total = 0
}

func (p *ProgressBar) SetWidth(w int) {
	if w > 0 {
		p.Width = w
	}
}

func (p *ProgressBar) View() string {
	labelStr := styles.ProgressLabelStyle.Render(p.Label)

	if p.Total <= 0 {
		if p.Current > 0 {
			return fmt.Sprintf("%s %s", labelStr, styles.MutedStyle.Render(fmt.Sprintf("%d found…", p.Current)))
		}
		return fmt.Sprintf("%s %s", labelStr, styles.DimStyle.Render("waiting…"))
	}

	pct := float64(p.Current) / float64(p.Total)
	if pct > 1 {
		pct = 1
	}
	if pct < 0 {
		pct = 0
	}

	filled := int(pct * float64(p.Width))
	empty := p.Width - filled

	bar := styles.ProgressBarFill.Render(strings.Repeat("█", filled)) +
		styles.ProgressBarEmpty.Render(strings.Repeat("░", empty))
	pctStr := fmt.Sprintf("%3.0f%%", pct*100)
	meta := fmt.Sprintf("(%d/%d)", p.Current, p.Total)
	if p.Detail != "" {
		meta += " " + p.Detail
	}

	return fmt.Sprintf("%s %s %s %s",
		labelStr,
		bar,
		styles.ProgressPercent.Render(pctStr),
		styles.MutedStyle.Render(meta),
	)
}

// FeedEntry is one line in the live scrolling activity feed.
type FeedEntry struct {
	Icon   string
	Name   string
	Target string
	Method string
	Status string // "ok" | "dup" | "collision" | "error" | "skip"
}

// MultiProgress renders multiple bars plus throughput/ETA and a live activity feed.
type MultiProgress struct {
	Bars       map[string]*ProgressBar
	order      []string
	width      int
	startedAt  time.Time
	bytesDone  int64
	bytesTotal int64
	errors     int
	feed       []FeedEntry
	maxFeed    int
}

// NewMultiProgress initializes the multi-bar progress view.
func NewMultiProgress(width int, barNames []string) *MultiProgress {
	mp := &MultiProgress{
		Bars:      make(map[string]*ProgressBar, len(barNames)),
		order:     barNames,
		width:     width,
		startedAt: time.Now(),
		maxFeed:   6,
	}
	for _, name := range barNames {
		mp.Bars[name] = NewProgressBar(name, width)
	}
	return mp
}

func (mp *MultiProgress) SetStarted(t time.Time) {
	mp.startedAt = t
}

func (mp *MultiProgress) SetBarWidth(w int) {
	mp.width = w
	for _, b := range mp.Bars {
		b.SetWidth(w)
	}
}

func (mp *MultiProgress) SetBytes(done, total int64) {
	mp.bytesDone = done
	mp.bytesTotal = total
}

func (mp *MultiProgress) SetErrors(n int) {
	mp.errors = n
}

func (mp *MultiProgress) Update(name string, current, total int, detail string) {
	if bar, ok := mp.Bars[name]; ok {
		bar.Update(current, total, detail)
	}
}

func (mp *MultiProgress) UpdateCount(name string, count int) {
	if bar, ok := mp.Bars[name]; ok {
		bar.UpdateCount(count)
	}
}

func (mp *MultiProgress) PushFeed(ev engine.ProgressEvent) {
	if ev.FileName == "" {
		return
	}
	icon := "✓"
	switch ev.Status {
	case "dup":
		icon = "♻"
	case "collision":
		icon = "⇄"
	case "error":
		icon = "✗"
	case "skip":
		icon = "↷"
	default:
		if ev.Phase == engine.PhaseScanning {
			icon = "·"
		}
	}
	entry := FeedEntry{
		Icon:   icon,
		Name:   ev.FileName,
		Target: ev.Category,
		Method: ev.Method,
		Status: ev.Status,
	}
	mp.feed = append(mp.feed, entry)
	if len(mp.feed) > mp.maxFeed {
		mp.feed = mp.feed[len(mp.feed)-mp.maxFeed:]
	}
}

func (mp *MultiProgress) View() string {
	var b strings.Builder

	for _, name := range mp.order {
		if bar, ok := mp.Bars[name]; ok {
			b.WriteString("  " + bar.View() + "\n")
		}
	}

	// Telemetry line (throughput, bytes, ETA, errors)
	var metrics []string
	elapsed := time.Since(mp.startedAt).Seconds()
	if mp.bytesTotal > 0 {
		metrics = append(metrics, fmt.Sprintf("%s / %s", styles.FormatSize(mp.bytesDone), styles.FormatSize(mp.bytesTotal)))
		if elapsed > 0.25 && mp.bytesDone > 0 {
			bps := float64(mp.bytesDone) / elapsed
			metrics = append(metrics, fmt.Sprintf("%s/s", styles.FormatSize(int64(bps))))
			rem := mp.bytesTotal - mp.bytesDone
			if rem > 0 && bps > 0 {
				eta := time.Duration(float64(rem)/bps) * time.Second
				metrics = append(metrics, fmt.Sprintf("ETA %s", eta.Round(time.Second)))
			}
		}
	}
	if mp.errors > 0 {
		metrics = append(metrics, styles.ErrorStyle.Render(fmt.Sprintf("%d errors", mp.errors)))
	}
	if len(metrics) > 0 {
		b.WriteString("\n  " + styles.MutedStyle.Render(strings.Join(metrics, "  •  ")) + "\n")
	}

	// Recent activity feed
	if len(mp.feed) > 0 {
		b.WriteString("\n")
		for _, fe := range mp.feed {
			iconStyled := styles.SuccessStyle.Render(fe.Icon)
			switch fe.Status {
			case "error":
				iconStyled = styles.ErrorStyle.Render(fe.Icon)
			case "dup", "collision":
				iconStyled = styles.WarningStyle.Render(fe.Icon)
			case "skip":
				iconStyled = styles.DimStyle.Render(fe.Icon)
			}
			methodTag := ""
			if fe.Method != "" {
				methodTag = styles.MethodBadge(fe.Method) + " "
			}
			name := styles.TruncateLeftWidth(fe.Name, 36)
			line := fmt.Sprintf("  %s %s%s", iconStyled, methodTag, styles.MutedStyle.Render(name))
			if fe.Target != "" {
				line += styles.DimStyle.Render(" → ") + styles.SubtitleStyle.Render(styles.TruncateWidth(fe.Target, 24))
			}
			b.WriteString(line + "\n")
		}
	}

	return b.String()
}
