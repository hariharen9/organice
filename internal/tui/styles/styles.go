package styles

import (
	"github.com/charmbracelet/lipgloss"
)

// ─── Color Palette ───────────────────────────────────────────────────────────
var (
	// Primary gradient: deep indigo → teal
	ColorPrimary   = lipgloss.Color("#6366F1") // Indigo
	ColorSecondary = lipgloss.Color("#06B6D4") // Cyan
	ColorAccent    = lipgloss.Color("#F59E0B") // Amber
	ColorSuccess   = lipgloss.Color("#10B981") // Emerald
	ColorError     = lipgloss.Color("#EF4444") // Red
	ColorWarning   = lipgloss.Color("#F97316") // Orange
	ColorMuted     = lipgloss.Color("#6B7280") // Gray
	ColorDim       = lipgloss.Color("#374151") // Dark gray
	ColorBg        = lipgloss.Color("#0F172A") // Slate 900
	ColorBgLight   = lipgloss.Color("#1E293B") // Slate 800
	ColorText      = lipgloss.Color("#F8FAFC") // Slate 50
	ColorTextMuted = lipgloss.Color("#94A3B8") // Slate 400
	ColorPurple    = lipgloss.Color("#A855F7") // Purple
	ColorPink      = lipgloss.Color("#EC4899") // Pink
	ColorAI        = lipgloss.Color("#8B5CF6") // Violet (AI badge)
)

// ─── Text Styles ─────────────────────────────────────────────────────────────
var (
	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorPrimary).
			MarginBottom(1)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(ColorSecondary).
			Italic(true)

	BoldStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorText)

	MutedStyle = lipgloss.NewStyle().
			Foreground(ColorTextMuted)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorSuccess).
			Bold(true)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorError).
			Bold(true)

	WarningStyle = lipgloss.NewStyle().
			Foreground(ColorWarning)

	AccentStyle = lipgloss.NewStyle().
			Foreground(ColorAccent).
			Bold(true)

	// AIBadgeStyle is used for the AI-active indicator in the header.
	AIBadgeStyle = lipgloss.NewStyle().
			Foreground(ColorAI).
			Bold(true)
)

// ─── Box Styles ──────────────────────────────────────────────────────────────
var (
	BoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorDim).
			Padding(0, 1)

	HighlightBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorPrimary).
			Padding(1, 2)

	HeaderBox = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(ColorSecondary).
			Padding(0, 2).
			Bold(true).
			Foreground(ColorText)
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
				Foreground(ColorSecondary).
				BorderBottom(true).
				BorderStyle(lipgloss.NormalBorder()).
				BorderForeground(ColorDim).
				Padding(0, 1)

	TableCellStyle = lipgloss.NewStyle().
			Foreground(ColorText).
			Padding(0, 1)

	TableCellMuted = lipgloss.NewStyle().
			Foreground(ColorTextMuted).
			Padding(0, 1)
)

// ─── Spinner Styles ──────────────────────────────────────────────────────────
var (
	SpinnerStyle = lipgloss.NewStyle().
			Foreground(ColorPurple)

	AILabelStyle = lipgloss.NewStyle().
			Foreground(ColorPink).
			Bold(true)
)

// ─── Logo ────────────────────────────────────────────────────────────────────
const Logo = `
 ╔═══════════════════════════════════════╗
 ║   ⚡ O R G A N I C E  v2            ║
 ║   Smart File Organizer               ║
 ╚═══════════════════════════════════════╝`

var LogoStyle = lipgloss.NewStyle().
	Foreground(ColorSecondary).
	Bold(true)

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
