package views

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/hariharen9/organice/internal/engine"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// PlanFilter limits which items are shown in the plan review list.
type PlanFilter int

const (
	FilterAll PlanFilter = iota
	FilterAI
	FilterDuplicates
	FilterCollisions
	FilterOther
	FilterSkipped
)

func (f PlanFilter) Label() string {
	switch f {
	case FilterAI:
		return "AI"
	case FilterDuplicates:
		return "Dups"
	case FilterCollisions:
		return "Collisions"
	case FilterOther:
		return "Other"
	case FilterSkipped:
		return "Skipped"
	default:
		return "All"
	}
}

// PlanActionMsg is returned when the user approves or cancels the plan.
type PlanActionMsg struct {
	Approved bool
}

// PlanReview is an interactive, filterable preview & override screen shown before any file moves.
type PlanReview struct {
	plan       *engine.Plan
	categories []string
	filter     PlanFilter
	search     string
	searching  bool
	visible    []int // indices into plan.Items
	cursor     int
	offset     int
	width      int
	height     int
}

// NewPlanReview builds a PlanReview bound to plan.
func NewPlanReview(plan *engine.Plan, categories []string, width, height int) *PlanReview {
	cats := append([]string(nil), categories...)
	hasOther := false
	for _, c := range cats {
		if c == "Other" {
			hasOther = true
			break
		}
	}
	if !hasOther {
		cats = append(cats, "Other")
	}

	pr := &PlanReview{
		plan:       plan,
		categories: cats,
		width:      width,
		height:     height,
	}
	pr.rebuildVisible()
	return pr
}

func (pr *PlanReview) SetSize(w, h int) {
	pr.width = w
	pr.height = h
	pr.clampScroll()
}

func (pr *PlanReview) rebuildVisible() {
	pr.visible = pr.visible[:0]
	q := strings.ToLower(strings.TrimSpace(pr.search))
	for i, it := range pr.plan.Items {
		if !pr.matchesFilter(it) {
			continue
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(it.Name), q) &&
				!strings.Contains(strings.ToLower(it.Category), q) &&
				!strings.Contains(strings.ToLower(it.Reason), q) &&
				!strings.Contains(strings.ToLower(it.Method), q) {
				continue
			}
		}
		pr.visible = append(pr.visible, i)
	}
	if pr.cursor >= len(pr.visible) {
		pr.cursor = maxInt(0, len(pr.visible)-1)
	}
	pr.clampScroll()
}

func (pr *PlanReview) matchesFilter(it engine.PlanItem) bool {
	switch pr.filter {
	case FilterAI:
		return it.Method == "ai"
	case FilterDuplicates:
		return it.IsDuplicate
	case FilterCollisions:
		return it.CollisionRenamed
	case FilterOther:
		return it.Category == "Other"
	case FilterSkipped:
		return it.UserSkipped || it.Action == engine.ActionSkip || it.Action == engine.ActionDedupSkip
	default:
		return true
	}
}

func (pr *PlanReview) listHeight() int {
	h := pr.height - 17
	if h < 5 {
		h = 5
	}
	if h > 18 {
		h = 18
	}
	return h
}

func (pr *PlanReview) clampScroll() {
	lh := pr.listHeight()
	if pr.cursor < pr.offset {
		pr.offset = pr.cursor
	}
	if pr.cursor >= pr.offset+lh {
		pr.offset = pr.cursor - lh + 1
	}
	if pr.offset < 0 {
		pr.offset = 0
	}
}

// Update processes keyboard input for navigating, filtering, editing, or approving the plan.
func (pr *PlanReview) Update(msg tea.KeyMsg) tea.Cmd {
	if pr.searching {
		switch msg.Type {
		case tea.KeyEsc, tea.KeyEnter:
			pr.searching = false
		case tea.KeyBackspace:
			if len(pr.search) > 0 {
				r := []rune(pr.search)
				pr.search = string(r[:len(r)-1])
				pr.cursor = 0
				pr.rebuildVisible()
			}
		default:
			if msg.Type == tea.KeyRunes {
				pr.search += string(msg.Runes)
				pr.cursor = 0
				pr.rebuildVisible()
			}
		}
		return nil
	}

	switch msg.String() {
	case "up", "k":
		if pr.cursor > 0 {
			pr.cursor--
			pr.clampScroll()
		}
	case "down", "j":
		if pr.cursor < len(pr.visible)-1 {
			pr.cursor++
			pr.clampScroll()
		}
	case "pgup":
		pr.cursor -= pr.listHeight()
		if pr.cursor < 0 {
			pr.cursor = 0
		}
		pr.clampScroll()
	case "pgdown":
		pr.cursor += pr.listHeight()
		if pr.cursor >= len(pr.visible) {
			pr.cursor = maxInt(0, len(pr.visible)-1)
		}
		pr.clampScroll()
	case "g", "home":
		pr.cursor = 0
		pr.clampScroll()
	case "G", "end":
		pr.cursor = maxInt(0, len(pr.visible)-1)
		pr.clampScroll()

	case "/":
		pr.searching = true
	case "1":
		pr.filter = FilterAll
		pr.cursor = 0
		pr.rebuildVisible()
	case "2":
		pr.filter = FilterAI
		pr.cursor = 0
		pr.rebuildVisible()
	case "3":
		pr.filter = FilterDuplicates
		pr.cursor = 0
		pr.rebuildVisible()
	case "4":
		pr.filter = FilterCollisions
		pr.cursor = 0
		pr.rebuildVisible()
	case "5":
		pr.filter = FilterOther
		pr.cursor = 0
		pr.rebuildVisible()
	case "6":
		pr.filter = FilterSkipped
		pr.cursor = 0
		pr.rebuildVisible()
	case "esc":
		if pr.search != "" {
			pr.search = ""
			pr.rebuildVisible()
			return nil
		}
		return func() tea.Msg { return PlanActionMsg{Approved: false} }

	case " ":
		if len(pr.visible) > 0 {
			idx := pr.visible[pr.cursor]
			pr.plan.Items[idx].UserSkipped = !pr.plan.Items[idx].UserSkipped
			pr.plan.RecomputeDestinations()
			pr.rebuildVisible()
		}
	case "c":
		if len(pr.visible) > 0 {
			idx := pr.visible[pr.cursor]
			it := &pr.plan.Items[idx]
			if !it.IsDuplicate && !it.IsDir && len(pr.categories) > 0 {
				next := 0
				for i, cat := range pr.categories {
					if cat == it.Category {
						next = (i + 1) % len(pr.categories)
						break
					}
				}
				it.Category = pr.categories[next]
				it.UserOverridden = true
				it.Reason = fmt.Sprintf("user override -> %s", it.Category)
				pr.plan.RecomputeDestinations()
			}
		}
	case "m":
		pr.plan.MoveMode = !pr.plan.MoveMode
		pr.plan.RecomputeDestinations()

	case "enter":
		return func() tea.Msg { return PlanActionMsg{Approved: true} }
	}

	return nil
}

// View renders the interactive plan review screen.
func (pr *PlanReview) View() string {
	var b strings.Builder
	s := pr.plan.Summary

	// Summary bar
	modeStr := styles.Pill("COPY MODE", styles.ColorSuccess)
	if pr.plan.MoveMode {
		modeStr = styles.Pill("MOVE MODE", styles.ColorAccent)
	}
	if pr.plan.DryRun {
		modeStr += " " + styles.Pill("DRY RUN", styles.ColorWarning)
	}

	stats := fmt.Sprintf("  %s  %s files (%s)  •  %s dups  •  %s collisions  •  %s AI  •  %s skipped",
		modeStr,
		styles.BoldStyle.Render(fmt.Sprintf("%d", s.ToOrganize)),
		styles.FormatSize(s.TotalBytes),
		styles.WarningStyle.Render(fmt.Sprintf("%d", s.Duplicates)),
		styles.AccentStyle.Render(fmt.Sprintf("%d", s.Collisions)),
		styles.AIBadgeStyle.Render(fmt.Sprintf("%d", s.AIClassified)),
		styles.MutedStyle.Render(fmt.Sprintf("%d", s.Skipped)),
	)
	b.WriteString(stats + "\n")

	if len(pr.plan.Warnings) > 0 {
		b.WriteString(fmt.Sprintf("  %s\n", styles.WarningStyle.Render(fmt.Sprintf("⚠ %d scan/dedup warning(s)", len(pr.plan.Warnings)))))
	}

	// Filter tabs + search box
	var tabs []string
	filters := []struct {
		key string
		f   PlanFilter
	}{
		{"1", FilterAll}, {"2", FilterAI}, {"3", FilterDuplicates},
		{"4", FilterCollisions}, {"5", FilterOther}, {"6", FilterSkipped},
	}
	for _, ft := range filters {
		label := fmt.Sprintf("%s:%s", ft.key, ft.f.Label())
		if pr.filter == ft.f {
			tabs = append(tabs, styles.KeyStyle.Render("["+label+"]"))
		} else {
			tabs = append(tabs, styles.DimStyle.Render(" "+label+" "))
		}
	}
	searchPart := ""
	if pr.searching {
		searchPart = "  " + styles.KeyStyle.Render("Search: "+pr.search+"█")
	} else if pr.search != "" {
		searchPart = "  " + styles.MutedStyle.Render("Search: "+pr.search)
	}
	b.WriteString("  " + strings.Join(tabs, " ") + searchPart + "\n\n")

	// Table header
	innerW := pr.width - 4
	if innerW < 72 {
		innerW = 72
	}
	nameW := 28
	catW := 22
	if innerW > 95 {
		nameW = 36
		catW = 24
	}
	hdr := fmt.Sprintf("  %-3s %-4s %s  %s %8s  %s",
		"", "TYPE",
		styles.PadRight("FILE", nameW),
		styles.PadRight("DESTINATION", catW),
		"SIZE",
		"FLAGS",
	)
	b.WriteString(styles.TableHeaderStyle.Render(hdr) + "\n")
	b.WriteString("  " + styles.DimStyle.Render(strings.Repeat("─", minInt(innerW, 86))) + "\n")

	// Visible rows
	lh := pr.listHeight()
	if len(pr.visible) == 0 {
		b.WriteString(styles.MutedStyle.Render("  (no files match current filter)\n"))
	} else {
		end := pr.offset + lh
		if end > len(pr.visible) {
			end = len(pr.visible)
		}
		for pos := pr.offset; pos < end; pos++ {
			it := pr.plan.Items[pr.visible[pos]]
			selected := pos == pr.cursor

			check := "✓"
			if it.UserSkipped || it.Action == engine.ActionSkip {
				check = "·"
			} else if it.IsDuplicate {
				check = "♻"
			}

			var flags []string
			if it.IsDuplicate {
				flags = append(flags, "DUP")
			}
			if it.CollisionRenamed {
				flags = append(flags, "COL")
			}
			if it.UserOverridden {
				flags = append(flags, "EDIT")
			}
			if it.Cached {
				flags = append(flags, "CACHE")
			}
			flagStr := strings.Join(flags, ",")

			name := styles.PadRight(styles.TruncateWidth(it.Name, nameW), nameW)
			cat := styles.PadRight(styles.TruncateWidth(it.Category, catW), catW)
			sizeStr := fmt.Sprintf("%8s", styles.FormatSize(it.Size))

			row := fmt.Sprintf("  %s %s %s  %s %s  %s",
				check,
				styles.MethodBadge(it.Method),
				name,
				cat,
				sizeStr,
				flagStr,
			)
			if selected {
				b.WriteString(styles.RowSelectedStyle.Render(row) + "\n")
			} else if it.UserSkipped {
				b.WriteString(styles.DimStyle.Render(row) + "\n")
			} else {
				b.WriteString(row + "\n")
			}
		}
		if len(pr.visible) > lh {
			b.WriteString(styles.DimStyle.Render(fmt.Sprintf("  showing %d–%d of %d\n", pr.offset+1, end, len(pr.visible))))
		}
	}

	// Inspector drawer for highlighted file
	b.WriteString("\n")
	if len(pr.visible) > 0 {
		it := pr.plan.Items[pr.visible[pr.cursor]]
		var ins strings.Builder
		dstDisplay := it.Destination
		if dstDisplay == "" {
			dstDisplay = "(left in place)"
		} else if rel, err := filepath.Rel(pr.plan.OutputDir, dstDisplay); err == nil && !strings.HasPrefix(rel, "..") {
			dstDisplay = rel
		}
		ins.WriteString(fmt.Sprintf("%s %s  %s %s\n",
			styles.BoldStyle.Render("File:"), styles.TruncateLeftWidth(it.RelPath, 46),
			styles.BoldStyle.Render("Action:"), strings.ToUpper(string(it.Action)),
		))
		ins.WriteString(fmt.Sprintf("%s %s\n",
			styles.BoldStyle.Render("Dest:"), styles.SubtitleStyle.Render(styles.TruncateLeftWidth(dstDisplay, 72)),
		))
		ins.WriteString(fmt.Sprintf("%s %s",
			styles.BoldStyle.Render("Why: "), styles.MutedStyle.Render(styles.TruncateWidth(it.Reason, 72)),
		))
		if it.MIME != "" {
			ins.WriteString(fmt.Sprintf("  %s", styles.DimStyle.Render("["+it.MIME+"]")))
		}
		if it.SHA256 != "" {
			ins.WriteString(fmt.Sprintf("\n%s %s", styles.BoldStyle.Render("SHA: "), styles.DimStyle.Render(it.SHA256[:minInt(24, len(it.SHA256))]+"…")))
		}
		b.WriteString(styles.InspectorBox.Width(minInt(innerW+2, 92)).Render(ins.String()) + "\n")
	}

	// Keybinding footer
	actionLabel := "Execute"
	if pr.plan.DryRun {
		actionLabel = "Finish Dry-Run"
	}
	b.WriteString("\n  " +
		styles.KeyStyle.Render("Enter") + " " + actionLabel + "  •  " +
		styles.KeyStyle.Render("↑/↓") + " Navigate  •  " +
		styles.KeyStyle.Render("Space") + " Skip  •  " +
		styles.KeyStyle.Render("c") + " Category  •  " +
		styles.KeyStyle.Render("m") + " Copy/Move  •  " +
		styles.KeyStyle.Render("/") + " Search  •  " +
		styles.KeyStyle.Render("q") + " Cancel\n")

	return b.String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
