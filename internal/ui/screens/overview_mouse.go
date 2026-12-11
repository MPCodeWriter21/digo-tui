package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// overviewMouseTop is the first body row: title, path, status, then the action
// bar. A running scan adds one progress row.
func (s OverviewScreen) overviewMouseTop() int {
	if s.state.running {
		return 5
	}
	return 4
}

// HandleMouse implements MouseHandler for the overview report.
func (s OverviewScreen) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := s.state
	if state.info != nil {
		if event.Wheel != 0 || event.Button != MouseButtonLeft {
			return s, nil
		}
		box := state.info.view(styles, width, height)
		if mouseOutside(box, width, height, event) {
			state.info = nil
			return s, nil
		}
		line, ok := mousePopupLine(box, width, height, event)
		if !ok {
			return s, nil
		}
		switch {
		case strings.Contains(line, "compute SHA-256"):
			command, started := state.info.startHash()
			if !started {
				return s, nil
			}
			return s, command
		case strings.Contains(line, "esc/i close"):
			state.info = nil
		}
		return s, nil
	}

	if id, ok := actionBarHit(styles, overviewActions, width, event.X, event.Y, 3, event); ok {
		return s.runAction(id)
	}
	if event.Wheel != 0 {
		state.cursor = clampMouseIndex(state.cursor+event.Wheel*mouseWheelStep(height), len(state.lines))
		return s, nil
	}
	if event.Button != MouseButtonLeft {
		return s, nil
	}
	visible := height - s.overviewMouseTop() - 1
	if visible < 1 {
		visible = 1
	}
	index, ok := mouseListIndex(event.Y, s.overviewMouseTop(), state.offset, len(state.lines), visible)
	if !ok {
		return s, nil
	}
	state.cursor = index
	if event.Double {
		if !state.hasData {
			return s.runAction("scan")
		}
		return s, s.activate()
	}
	return s, nil
}
