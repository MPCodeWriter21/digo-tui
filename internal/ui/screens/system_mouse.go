package screens

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// HandleMouse implements MouseHandler for the scrolling system inventory.
func (s SystemScreen) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	if event.Wheel == 0 {
		return s, nil
	}
	state := s.state
	body := s.bodyLines(styles, width)
	visible := height - 5
	if visible < 1 {
		visible = 1
	}
	maxOffset := len(body) - visible
	if maxOffset < 0 {
		maxOffset = 0
	}
	state.offset += event.Wheel * mouseWheelStep(height)
	if state.offset < 0 {
		state.offset = 0
	}
	if state.offset > maxOffset {
		state.offset = maxOffset
	}
	return s, nil
}
