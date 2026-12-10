package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// Placeholder renders a screen that is not implemented yet.
type Placeholder struct {
	descriptor Descriptor
}

// NewPlaceholder builds a placeholder screen from a descriptor.
func NewPlaceholder(descriptor Descriptor) Screen {
	return Placeholder{descriptor: descriptor}
}

// Init implements Screen.
func (p Placeholder) Init() tea.Cmd { return nil }

// Update implements Screen.
func (p Placeholder) Update(tea.Msg) (Screen, tea.Cmd) { return p, nil }

// View implements Screen.
func (p Placeholder) View(styles theme.Styles, width, _ int) string {
	width = clampWidth(width)

	lines := []string{
		styles.Title.Render(p.descriptor.Title),
		"",
		styles.Body.Render(wrap(p.descriptor.Description, width)),
		"",
		styles.Muted.Render("Planned for v1:"),
	}
	for _, item := range p.descriptor.Roadmap {
		lines = append(lines, bullet(styles, item, width)...)
	}
	lines = append(lines, "", styles.Warning.Render("Coming in v1."))

	return strings.Join(lines, "\n")
}

func bullet(styles theme.Styles, text string, width int) []string {
	wrapped := strings.Split(wrap(text, width-4), "\n")
	lines := make([]string, 0, len(wrapped))
	lines = append(lines, "  "+styles.Bullet.Render("-")+" "+styles.Body.Render(wrapped[0]))
	for _, continuation := range wrapped[1:] {
		lines = append(lines, "    "+styles.Body.Render(continuation))
	}
	return lines
}

func clampWidth(width int) int {
	if width < 12 {
		return 12
	}
	return width
}

func wrap(text string, width int) string {
	if width < 1 {
		width = 1
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}

	var builder strings.Builder
	lineWidth := 0
	for i, word := range words {
		wordWidth := len([]rune(word))
		if i == 0 {
			builder.WriteString(word)
			lineWidth = wordWidth
			continue
		}
		if lineWidth+1+wordWidth > width {
			builder.WriteByte('\n')
			builder.WriteString(word)
			lineWidth = wordWidth
			continue
		}
		builder.WriteByte(' ')
		builder.WriteString(word)
		lineWidth += 1 + wordWidth
	}
	return builder.String()
}
