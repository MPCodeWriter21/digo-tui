package screens

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// Action is one clickable chip in a screen action bar.
type Action struct {
	ID    string
	Label string
}

// actionSpan is the half-open cell range of one chip in a rendered bar.
type actionSpan struct {
	ID         string
	Start, End int
}

// renderActionBar draws the chips joined by two spaces and returns the exact
// cell range of every chip. Rendering and hit-testing share this function so a
// click always lands on the chip the user sees.
func renderActionBar(styles theme.Styles, actions []Action, width int) (string, []actionSpan) {
	if len(actions) == 0 {
		return "", nil
	}
	var builder strings.Builder
	spans := make([]actionSpan, 0, len(actions))
	column := 0
	for index, action := range actions {
		gap := 0
		if index > 0 {
			gap = 2
		}
		label := styles.FooterKey.Render(action.Label)
		size := lipgloss.Width(label)
		if width > 0 && column+gap+size > width {
			break
		}
		if gap > 0 {
			builder.WriteString("  ")
			column += gap
		}
		spans = append(spans, actionSpan{ID: action.ID, Start: column, End: column + size})
		builder.WriteString(label)
		column += size
	}
	return builder.String(), spans
}

// actionAt resolves the chip under a content-relative cell. The bar is one row
// high; callers pass the row they rendered it on.
func actionAt(spans []actionSpan, x int) (string, bool) {
	for _, span := range spans {
		if x >= span.Start && x < span.End {
			return span.ID, true
		}
	}
	return "", false
}

// actionBarHit renders the bar for hit-testing and returns the action under
// the event. It reports false when the event is not a left click on row y.
func actionBarHit(styles theme.Styles, actions []Action, width, x, y, row int, event MouseEvent) (string, bool) {
	if event.Wheel != 0 || event.Button != MouseButtonLeft || event.Y != row {
		return "", false
	}
	_, spans := renderActionBar(styles, actions, width)
	return actionAt(spans, x)
}
