package views

import (
	"fmt"
	"sort"
	"strings"

	"github.com/hariharen9/organice/internal/engine"
	"github.com/hariharen9/organice/internal/tui/styles"
)

// CategorySummary holds statistics for one category.
type CategorySummary struct {
	Name      string
	Count     int
	TotalSize int64
	Methods   map[string]int
}

// SummaryTable renders the final post-execution summary with full accuracy & transparency.
type SummaryTable struct {
	Categories map[string]*CategorySummary
	Result     *engine.ExecResult
	TotalFiles int
	TotalSize  int64
}

// NewSummaryTable builds a SummaryTable from an ExecResult.
func NewSummaryTable(res *engine.ExecResult) *SummaryTable {
	st := &SummaryTable{
		Categories: make(map[string]*CategorySummary),
		Result:     res,
	}

	for _, ir := range res.Items {
		if !res.DryRun && !ir.Executed && ir.Item.Action != engine.ActionDedupSkip {
			continue
		}
		if ir.Item.UserSkipped || ir.Item.Action == engine.ActionSkip {
			continue
		}
		cat := ir.Item.Category
		cs, ok := st.Categories[cat]
		if !ok {
			cs = &CategorySummary{Name: cat, Methods: make(map[string]int)}
			st.Categories[cat] = cs
		}
		cs.Count++
		cs.TotalSize += ir.Item.Size
		if ir.Item.Method != "" {
			cs.Methods[ir.Item.Method]++
		}
		st.TotalFiles++
		st.TotalSize += ir.Item.Size
	}

	return st
}

// View renders the summary table.
func (st *SummaryTable) View() string {
	var b strings.Builder
	res := st.Result

	switch res.Status {
	case "dry_run":
		b.WriteString(styles.WarningStyle.Render("  DRY RUN — No files were modified"))
	case "cancelled":
		b.WriteString(styles.WarningStyle.Render("  CANCELLED — Partial run recorded in history for undo"))
	case "partial":
		b.WriteString(styles.WarningStyle.Render("  COMPLETED WITH WARNINGS/ERRORS"))
	default:
		if res.MoveMode {
			b.WriteString(styles.SuccessStyle.Render("  ✓ Files moved & organized successfully"))
		} else {
			b.WriteString(styles.SuccessStyle.Render("  ✓ Files copied & organized successfully"))
		}
	}
	b.WriteString("\n\n")

	cats := make([]*CategorySummary, 0, len(st.Categories))
	for _, cs := range st.Categories {
		cats = append(cats, cs)
	}
	sort.Slice(cats, func(i, j int) bool {
		rank := func(name string) int {
			switch name {
			case "Duplicates":
				return 1
			case "Directories":
				return 2
			case "Other":
				return 3
			default:
				return 0
			}
		}
		ri, rj := rank(cats[i].Name), rank(cats[j].Name)
		if ri != rj {
			return ri < rj
		}
		if cats[i].Count != cats[j].Count {
			return cats[i].Count > cats[j].Count
		}
		return cats[i].Name < cats[j].Name
	})

	header := fmt.Sprintf("  %s  %6s  %9s  %5s  %s",
		styles.PadRight("Category", 26), "Files", "Size", "%", "Methods")
	b.WriteString(styles.TableHeaderStyle.Render(header) + "\n")
	b.WriteString("  " + styles.DimStyle.Render(strings.Repeat("─", 68)) + "\n")

	for _, cs := range cats {
		pct := 0.0
		if st.TotalFiles > 0 {
			pct = float64(cs.Count) / float64(st.TotalFiles) * 100
		}
		icon := categoryIcon(cs.Name)
		label := styles.PadRight(icon+" "+styles.TruncateWidth(cs.Name, 23), 26)
		methods := formatMethods(cs.Methods)
		row := fmt.Sprintf("  %s  %6d  %9s  %4.0f%%  %s",
			label, cs.Count, styles.FormatSize(cs.TotalSize), pct, styles.DimStyle.Render(methods))
		b.WriteString(row + "\n")
	}

	b.WriteString("  " + styles.DimStyle.Render(strings.Repeat("─", 68)) + "\n")
	totalRow := fmt.Sprintf("  %s  %6d  %9s  %5s",
		styles.PadRight("TOTAL", 26), st.TotalFiles, styles.FormatSize(st.TotalSize), "100%")
	b.WriteString(styles.BoldStyle.Render(totalRow) + "\n")

	// Transparent stats breakdown
	b.WriteString("\n")
	var line1 []string
	line1 = append(line1, fmt.Sprintf("Organized: %d", res.Organized))
	if res.Duplicates > 0 {
		line1 = append(line1, fmt.Sprintf("Duplicates: %d (%s)", res.Duplicates, styles.FormatSize(res.SavedBytes)))
	}
	if res.Collisions > 0 {
		line1 = append(line1, fmt.Sprintf("Renamed: %d", res.Collisions))
	}
	if res.Skipped > 0 {
		line1 = append(line1, fmt.Sprintf("Skipped: %d", res.Skipped))
	}
	b.WriteString("  " + styles.MutedStyle.Render(strings.Join(line1, "  •  ")) + "\n")

	var line2 []string
	if res.VerifyMode != "" {
		vLabel := fmt.Sprintf("Verified (%s): %d", res.VerifyMode, res.Verified)
		if res.VerifyFails > 0 {
			vLabel += fmt.Sprintf(" (%d failed)", res.VerifyFails)
			line2 = append(line2, styles.ErrorStyle.Render(vLabel))
		} else {
			line2 = append(line2, styles.SuccessStyle.Render(vLabel))
		}
	}
	line2 = append(line2, fmt.Sprintf("Time: %s", res.Duration.Round(10_000_000)))
	if res.SessionID != "" {
		shortID := res.SessionID
		if len(shortID) > 10 {
			shortID = shortID[len(shortID)-10:]
		}
		line2 = append(line2, fmt.Sprintf("Session: …%s", shortID))
	}
	b.WriteString("  " + styles.DimStyle.Render(strings.Join(line2, "  •  ")) + "\n")

	if res.Errors > 0 {
		b.WriteString("\n  " + styles.ErrorStyle.Render(fmt.Sprintf("✗ %d error(s) occurred:", res.Errors)) + "\n")
		limit := res.Errors
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit && i < len(res.ErrorList); i++ {
			b.WriteString("    " + styles.MutedStyle.Render("• ") + styles.ErrorStyle.Render(styles.TruncateWidth(res.ErrorList[i].Error(), 68)) + "\n")
		}
		if res.Errors > 5 {
			b.WriteString("    " + styles.DimStyle.Render(fmt.Sprintf("… press [l] to view all %d errors", res.Errors)) + "\n")
		}
	}

	return styles.BoxStyle.Render(b.String()) + "\n"
}

func formatMethods(m map[string]int) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		label := k
		switch k {
		case "extension":
			label = "ext"
		case "magic_bytes":
			label = "mime"
		case "heuristic":
			label = "heur"
		case "pattern":
			label = "pat"
		case "fallback":
			label = "other"
		}
		parts = append(parts, fmt.Sprintf("%s:%d", label, m[k]))
	}
	return strings.Join(parts, " ")
}

func categoryIcon(name string) string {
	icons := map[string]string{
		"Applications & Archives": "📦",
		"PDF Documents":           "📕",
		"Word Documents":          "📝",
		"Spreadsheets":            "📊",
		"Presentations":           "📽",
		"Images":                  "🖼",
		"Videos":                  "🎬",
		"Audio":                   "🎵",
		"Code & Scripts":          "💻",
		"Data & Config":           "⚙",
		"Documents & Text":        "📄",
		"Web Files":               "🌐",
		"Fonts":                   "🔤",
		"Databases":               "🗄",
		"Design & 3D":             "🎨",
		"Design Files":            "🎨",
		"eBooks":                  "📚",
		"Calendar & Contacts":     "📅",
		"Directories":             "📁",
		"Duplicates":              "♻",
		"Other":                   "❓",
	}
	if icon, ok := icons[name]; ok {
		return icon
	}
	return "📎"
}
