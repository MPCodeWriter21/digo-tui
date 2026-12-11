package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// MouseButton names the button behind a mouse event.
type MouseButton int

const (
	// MouseButtonNone is a wheel or motion event without a button.
	MouseButtonNone MouseButton = iota
	// MouseButtonLeft is the primary button.
	MouseButtonLeft
	// MouseButtonMiddle is the middle button.
	MouseButtonMiddle
	// MouseButtonRight is the secondary button.
	MouseButtonRight
	// MouseButtonBackward is the extra back button on many mice.
	MouseButtonBackward
	// MouseButtonForward is the extra forward button on many mice.
	MouseButtonForward
)

// MouseEvent carries content-relative cell coordinates. The router subtracts
// the header, tab bar, separators, and the content padding before forwarding.
type MouseEvent struct {
	X      int
	Y      int
	Wheel  int // -1 wheel up, 1 wheel down, 0 click
	Button MouseButton
	Double bool
}

// MouseHandler is implemented by screens that react to the mouse. Screens
// without it ignore mouse events.
type MouseHandler interface {
	HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd)
}

// mouseListIndex maps a content-relative row to a list index. top is the first
// content line that belongs to the list, offset is the first visible row, and
// visible is the row count the screen draws.
func mouseListIndex(y, top, offset, count, visible int) (int, bool) {
	if visible < 1 || count < 1 || y < top || y >= top+visible {
		return 0, false
	}
	index := offset + y - top
	if index < 0 || index >= count {
		return 0, false
	}
	return index, true
}

// mouseWheelStep is the small page step used for wheel scrolling.
func mouseWheelStep(height int) int {
	step := height / 8
	if step < 1 {
		step = 1
	}
	if step > 5 {
		step = 5
	}
	return step
}

// clampMouseIndex keeps a list cursor inside the row range.
func clampMouseIndex(index, count int) int {
	if count < 1 {
		return 0
	}
	if index < 0 {
		return 0
	}
	if index >= count {
		return count - 1
	}
	return index
}

// mouseOutside reports whether the event landed outside a centered popup.
func mouseOutside(box string, width, height int, event MouseEvent) bool {
	bounds := overlay.Bounds(box, width, height)
	return !bounds.Contains(event.X, event.Y)
}

// mousePopupLine returns the visible popup line under the event. It lets a
// screen detect its action rows without duplicating the centering math.
func mousePopupLine(box string, width, height int, event MouseEvent) (string, bool) {
	bounds := overlay.Bounds(box, width, height)
	if event.X < bounds.Left || event.X >= bounds.Right {
		return "", false
	}
	lines := strings.Split(box, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	index := event.Y - bounds.Top
	if index < 0 || index >= len(lines) {
		return "", false
	}
	return ansi.Strip(lines[index]), true
}
