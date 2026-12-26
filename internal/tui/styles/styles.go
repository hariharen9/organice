package styles

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ─── Color Palette ───────────────────────────────────────────────────────────
var (
	ColorPrimary   = lipgloss.Color("#6366F1") // Indigo
	ColorSecondary = lipgloss.Color("#06B6D4") // Cyan
	ColorAccent    = lipgloss.Color("#F59E0B") // Amber
	ColorSuccess   = lipgloss.Color("#10B981") // Emerald
	ColorError     = lipgloss.Color("#EF4444") // Red
	ColorWarning   = lipgloss.Color("#F97316") // Orange
	ColorMuted     = lipgloss.Color("#64748B") // Slate 500
	ColorDim       = lipgloss.Color("#334155") // Slate 700
	ColorBgLight   = lipgloss.Color("#1E293B") // Slate 800
	ColorText      = lipgloss.Color("#F8FAFC") // Slate 50
	ColorTextMuted = lipgloss.Color("#94A3B8") // Slate 400
	ColorPurple    = lipgloss.Color("#A855F7") // Purple
	ColorPink      = lipgloss.Color("#EC4899") // Pink
	ColorAI        = lipgloss.Color("#8B5CF6") // Violet
	ColorTeal      = lipgloss.Color("#14B8A6") // Teal
)

// ─── Text Styles ─────────────────────────────────────────────────────────────
var (
	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorPrimary)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(ColorSecondary).
			Italic(true)

	BoldStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorText)

	MutedStyle = lipgloss.NewStyle().
			Foreground(ColorTextMuted)

	DimStyle = lipgloss.NewStyle().
			Foreground(ColorMuted)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorSuccess).
			Bold(true)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorError).
			Bold(true)

	WarningStyle = lipgloss.NewStyle().
			Foreground(ColorWarning).
			Bold(true)

	AccentStyle = lipgloss.NewStyle().
			Foreground(ColorAccent).
			Bold(true)

	AIBadgeStyle = lipgloss.NewStyle().
			Foreground(ColorAI).
			Bold(true)

	RowSelectedStyle = lipgloss.NewStyle().
				Background(ColorBgLight).
				Foreground(ColorText).
				Bold(true)

	KeyStyle = lipgloss.NewStyle().
			Foreground(ColorSecondary).
			Bold(true)
)

// ─── Box Styles ──────────────────────────────────────────────────────────────
var (
	BoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorDim).
			Padding(0, 1)

	InspectorBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorPrimary).
			Padding(0, 1)
)

// ─── Progress Bar Styles ─────────────────────────────────────────────────────
var (
	ProgressLabelStyle = lipgloss.NewStyle().
				Width(13).
				Foreground(ColorTextMuted)

	ProgressBarFill = lipgloss.NewStyle().
			Foreground(ColorSuccess)

	ProgressBarEmpty = lipgloss.NewStyle().
				Foreground(ColorDim)

	ProgressPercent = lipgloss.NewStyle().
			Width(5).
			Foreground(ColorAccent).
			Bold(true)
)

// ─── Table Styles ────────────────────────────────────────────────────────────
var (
	TableHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(ColorSecondary)
)

// ─── Spinner Styles ──────────────────────────────────────────────────────────
var (
	SpinnerStyle = lipgloss.NewStyle().
			Foreground(ColorPurple)

	AILabelStyle = lipgloss.NewStyle().
			Foreground(ColorPink).
			Bold(true)
)

// ─── Confirm Styles ──────────────────────────────────────────────────────────
var (
	ConfirmSelectedStyle = lipgloss.NewStyle().
				Foreground(ColorText).
				Background(ColorPrimary).
				Bold(true).
				Padding(0, 3)

	ConfirmUnselectedStyle = lipgloss.NewStyle().
				Foreground(ColorTextMuted).
				Border(lipgloss.NormalBorder()).
				BorderForeground(ColorDim).
				Padding(0, 2)
)

// ─── Logo ────────────────────────────────────────────────────────────────────
const Logo = ` ⚡ ORGANICE  v3  •  Smart File Organizer`

var LogoStyle = lipgloss.NewStyle().
	Foreground(ColorSecondary).
	Bold(true)

// Pill renders a compact colored badge.
func Pill(label string, fg lipgloss.Color) string {
	return lipgloss.NewStyle().
		Foreground(fg).
		Bold(true).
		Render("[" + label + "]")
}

// MethodBadge renders a fixed-width styled tag for classification method.
func MethodBadge(method string) string {
	switch method {
	case "rule":
		return lipgloss.NewStyle().Foreground(ColorTeal).Bold(true).Render("RULE")
	case "extension":
		return lipgloss.NewStyle().Foreground(ColorSuccess).Render("EXT ")
	case "glob":
		return lipgloss.NewStyle().Foreground(ColorTeal).Render("GLOB")
	case "regex":
		return lipgloss.NewStyle().Foreground(ColorTeal).Render("REGX")
	case "magic_bytes":
		return lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render("MIME")
	case "pattern":
		return lipgloss.NewStyle().Foreground(ColorPrimary).Render("PAT ")
	case "heuristic":
		return lipgloss.NewStyle().Foreground(ColorAccent).Render("HEUR")
	case "ai":
		return lipgloss.NewStyle().Foreground(ColorAI).Bold(true).Render("AI  ")
	case "type":
		return lipgloss.NewStyle().Foreground(ColorTextMuted).Render("DIR ")
	default:
		return lipgloss.NewStyle().Foreground(ColorMuted).Render("OTHR")
	}
}

// TruncateWidth safely truncates a string by display width (rune-safe, no broken UTF-8).
func TruncateWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	runes := []rune(s)
	var b strings.Builder
	w := 0
	for _, r := range runes {
		rw := lipgloss.Width(string(r))
		if w+rw > maxWidth-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

// TruncateLeftWidth keeps the trailing end of long paths/filenames visible.
func TruncateLeftWidth(s string, maxWidth int) string {
	if maxWidth <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	if maxWidth == 1 {
		return "…"
	}
	runes := []rune(s)
	var picked []rune
	w := 0
	for i := len(runes) - 1; i >= 0; i-- {
		rw := lipgloss.Width(string(runes[i]))
		if w+rw > maxWidth-1 {
			break
		}
		picked = append(picked, runes[i])
		w += rw
	}
	// Reverse picked
	for i, j := 0, len(picked)-1; i < j; i, j = i+1, j-1 {
		picked[i], picked[j] = picked[j], picked[i]
	}
	return "…" + string(picked)
}

// PadRight pads s on the right using visible display width.
func PadRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// FormatSize formats byte counts in binary units (KiB/MiB/GiB).
func FormatSize(bytes int64) string {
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
