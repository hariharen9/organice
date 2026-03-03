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
	Methods   map[string]int // method -> count
}

// SummaryTable renders the final results table.
type SummaryTable struct {
	Categories map[string]*CategorySummary
	TotalFiles int
	TotalSize  int64
	Duplicates int
	Errors     int
	DryRun     bool
	MoveMode   bool
}

// NewSummaryTable creates a new summary table from pipeline results.
func NewSummaryTable(result *engine.PipelineResult, dryRun, moveMode bool) *SummaryTable {
	st := &SummaryTable{
		Categories: make(map[string]*CategorySummary),
		Duplicates: result.Duplicates,
		Errors:     result.Errors,
		DryRun:     dryRun,
		MoveMode:   moveMode,
	}

	for _, cr := range result.CopyResults {
		cat := cr.Category
		if _, ok := st.Categories[cat]; !ok {
			st.Categories[cat] = &CategorySummary{
				Name:    cat,
				Methods: make(map[string]int),
			}
		}
		cs := st.Categories[cat]
		cs.Count++
		cs.TotalSize += cr.Size
		st.TotalFiles++
		st.TotalSize += cr.Size
	}

	return st
}

// View renders the summary table.
func (st *SummaryTable) View() string {
	var b strings.Builder

	// Header
	if st.DryRun {
		b.WriteString(styles.WarningStyle.Render("\n  🔍 DRY RUN — No files were modified"))
	} else if st.MoveMode {
		b.WriteString(styles.SuccessStyle.Render("\n  ✓ Files moved successfully"))
	} else {
		b.WriteString(styles.SuccessStyle.Render("\n  ✓ Files copied successfully"))
	}
	b.WriteString("\n\n")

	// Sort categories by count (descending)
	cats := make([]*CategorySummary, 0, len(st.Categories))
	for _, cs := range st.Categories {
		cats = append(cats, cs)
	}
	sort.Slice(cats, func(i, j int) bool {
		return cats[i].Count > cats[j].Count
	})

	// Table header
	header := fmt.Sprintf("  %-30s  %8s  %10s",
		"Category", "Files", "Size")
	b.WriteString(styles.TableHeaderStyle.Render(header))
	b.WriteString("\n")

	// Table rows
	for _, cs := range cats {
		icon := categoryIcon(cs.Name)
		row := fmt.Sprintf("  %s %-27s  %8d  %10s",
			icon, truncate(cs.Name, 27), cs.Count, formatSize(cs.TotalSize))
		b.WriteString(styles.TableCellStyle.Render(row))
		b.WriteString("\n")
	}

	// Separator
	b.WriteString(styles.MutedStyle.Render("  " + strings.Repeat("─", 54)))
	b.WriteString("\n")

	// Totals
	totalRow := fmt.Sprintf("  %-30s  %8d  %10s",
		"TOTAL", st.TotalFiles, formatSize(st.TotalSize))
	b.WriteString(styles.BoldStyle.Render(totalRow))
	b.WriteString("\n")

	// Extra stats
	if st.Duplicates > 0 {
		b.WriteString(fmt.Sprintf("\n  %s %d duplicates found",
			styles.WarningStyle.Render("⚠"),
			st.Duplicates))
	}
	if st.Errors > 0 {
		b.WriteString(fmt.Sprintf("\n  %s %d errors occurred",
			styles.ErrorStyle.Render("✗"),
			st.Errors))
	}
	b.WriteString("\n")

	return styles.BoxStyle.Render(b.String())
}

// categoryIcon returns an emoji for a category.
func categoryIcon(name string) string {
	icons := map[string]string{
		"Applications & Archives": "📦",
		"PDF Documents":           "📕",
		"Word Documents":          "📝",
		"Spreadsheets":            "📊",
		"Presentations":           "📽️",
		"Images":                  "🖼️",
		"Videos":                  "🎬",
		"Audio":                   "🎵",
		"Code & Scripts":          "💻",
		"Data & Config":           "⚙️",
		"Documents & Text":        "📄",
		"Web Files":               "🌐",
		"Fonts":                   "🔤",
		"Databases":               "🗄️",
		"Design Files":            "🎨",
		"eBooks":                  "📚",
		"Calendar & Contacts":     "📅",
		"Directories":             "📁",
		"Duplicates":              "♻️",
		"Other":                   "❓",
	}

	if icon, ok := icons[name]; ok {
		return icon
	}
	return "📎"
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func formatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
