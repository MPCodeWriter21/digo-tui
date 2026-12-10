package theme

import "github.com/charmbracelet/lipgloss"

// Styles are the prebuilt styles derived from a Palette.
type Styles struct {
	Palette Palette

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
}

// NewStyles builds every style used by the UI from one palette.
func NewStyles(palette Palette) Styles {
	return Styles{
		Palette:    palette,
		Header:     lipgloss.NewStyle().Foreground(palette.Accent).Bold(true),
		HeaderPath: lipgloss.NewStyle().Foreground(palette.Muted),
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
			Background(palette.Background).
			Padding(0, 2),
	}
}
