package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Styles are the prebuilt styles derived from a Palette.
type Styles struct {
	Palette Palette

	// Screen paints the full terminal background and is used to fill every
	// line of the final view.
	Screen      lipgloss.Style
	Header      lipgloss.Style
	HeaderPath  lipgloss.Style
	TabActive   lipgloss.Style
	TabIdle     lipgloss.Style
	Separator   lipgloss.Style
	Content     lipgloss.Style
	Footer      lipgloss.Style
	FooterKey   lipgloss.Style
	Title       lipgloss.Style
	Body        lipgloss.Style
	Muted       lipgloss.Style
	Accent      lipgloss.Style
	Bullet      lipgloss.Style
	Error       lipgloss.Style
	Success     lipgloss.Style
	Warning     lipgloss.Style
	HelpKey     lipgloss.Style
	HelpDesc    lipgloss.Style
	RowCursor   lipgloss.Style
	RowSelected lipgloss.Style
	Popup       lipgloss.Style

	screenPrefix string
	screenSuffix string
}

// NewStyles builds every style used by the UI from one palette.
func NewStyles(palette Palette) Styles {
	screen := lipgloss.NewStyle().
		Background(palette.Background).
		Foreground(palette.Foreground)
	prefix, suffix := styleCodes(screen)
	return Styles{
		Palette:      palette,
		Screen:       screen,
		screenPrefix: prefix,
		screenSuffix: suffix,
		Header:       lipgloss.NewStyle().Foreground(palette.Accent).Bold(true),
		HeaderPath:   lipgloss.NewStyle().Foreground(palette.Muted),
		TabActive: lipgloss.NewStyle().
			Background(palette.Accent).
			Foreground(palette.Background).
			Bold(true).
			Padding(0, 1),
		TabIdle:     lipgloss.NewStyle().Foreground(palette.Muted).Padding(0, 1),
		Separator:   lipgloss.NewStyle().Foreground(palette.Border),
		Content:     lipgloss.NewStyle().Foreground(palette.Foreground),
		Footer:      lipgloss.NewStyle().Foreground(palette.Muted),
		FooterKey:   lipgloss.NewStyle().Foreground(palette.Accent),
		Title:       lipgloss.NewStyle().Foreground(palette.Accent).Bold(true),
		Body:        lipgloss.NewStyle().Foreground(palette.Foreground),
		Muted:       lipgloss.NewStyle().Foreground(palette.Muted),
		Accent:      lipgloss.NewStyle().Foreground(palette.Accent),
		Bullet:      lipgloss.NewStyle().Foreground(palette.Accent),
		Error:       lipgloss.NewStyle().Foreground(palette.Error),
		Success:     lipgloss.NewStyle().Foreground(palette.Success),
		Warning:     lipgloss.NewStyle().Foreground(palette.Warning),
		HelpKey:     lipgloss.NewStyle().Foreground(palette.Accent).Bold(true),
		HelpDesc:    lipgloss.NewStyle().Foreground(palette.Foreground),
		RowCursor:   lipgloss.NewStyle().Background(palette.Selection),
		RowSelected: lipgloss.NewStyle().Background(palette.Selected),
		Popup: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(palette.Accent).
			Padding(0, 2),
	}
}

// Paint fills one rendered line to width with the screen background. Every
// inner style reset re-applies the screen colors, so nested styles and raw
// padding never expose the terminal background between segments.
func (s Styles) Paint(line string, width int) string {
	if width <= 0 {
		return ""
	}
	line = ansi.Truncate(line, width, "")
	if s.screenPrefix != "" {
		line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m"+s.screenPrefix)
		line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m"+s.screenPrefix)
	}
	if pad := width - lipgloss.Width(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	if s.screenPrefix == "" {
		return line
	}
	return s.screenPrefix + line + s.screenSuffix
}

// styleCodes returns the escape codes a style emits before and after its text.
// Both are empty when the terminal profile disables color.
func styleCodes(style lipgloss.Style) (string, string) {
	const probe = "\x00"
	rendered := style.Render(probe)
	index := strings.Index(rendered, probe)
	if index < 0 {
		return "", ""
	}
	return rendered[:index], rendered[index+len(probe):]
}
