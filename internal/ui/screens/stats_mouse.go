package screens

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// HandleMouse implements MouseHandler for the statistics table.
func (s StatsScreen) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := s.state
	if event.Wheel != 0 {
		state.cursor = clampMouseIndex(state.cursor+event.Wheel*mouseWheelStep(height), len(state.result.Types))
		return s, nil
	}
	if event.Button != MouseButtonLeft {
		return s, nil
	}
	visible := height - 7
	if visible < 1 {
		visible = 1
	}
	index, ok := mouseListIndex(event.Y, 5, state.offset, len(state.result.Types), visible)
	if !ok {
		return s, nil
	}
	state.cursor = index
	return s, nil
}
