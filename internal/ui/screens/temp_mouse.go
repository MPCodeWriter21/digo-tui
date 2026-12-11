package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// HandleMouse implements MouseHandler for the temp-file finder.
func (t TempFinder) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := t.state
	if state.dialog != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.dialog.view(styles, width, height), width, height, event) {
			state.dialog = nil
			state.status = "Deletion cancelled."
		}
		return t, nil
	}
	if state.rename != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.rename.view(styles, width, height), width, height, event) {
			state.rename = nil
			state.status = "Batch rename cancelled."
		}
		return t, nil
	}
	if state.moveBox != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.moveBox.view(styles, width, height), width, height, event) {
			state.moveBox = nil
			state.status = "Batch move cancelled."
		}
		return t, nil
	}
	if state.info != nil {
		if event.Wheel != 0 || event.Button != MouseButtonLeft {
			return t, nil
		}
		box := state.info.view(styles, width, height)
		if mouseOutside(box, width, height, event) {
			state.info = nil
			return t, nil
		}
		line, ok := mousePopupLine(box, width, height, event)
		if !ok {
			return t, nil
		}
		switch {
		case strings.Contains(line, "compute SHA-256"):
			command, started := state.info.startHash()
			if !started {
				return t, nil
			}
			return t, command
		case strings.Contains(line, "esc/i close"):
			state.info = nil
		}
		return t, nil
	}

	if id, ok := actionBarHit(styles, tempActions, width, event.X, event.Y, 3, event); ok {
		return t.runAction(id)
	}

	if event.Wheel != 0 {
		state.cursor = clampMouseIndex(state.cursor+event.Wheel*mouseWheelStep(height), len(state.rows))
		return t, nil
	}
	if event.Button != MouseButtonLeft {
		return t, nil
	}
	visible := height - 5
	if visible < 1 {
		visible = 1
	}
	index, ok := mouseListIndex(event.Y, 4, state.offset, len(state.rows), visible)
	if !ok {
		return t, nil
	}
	state.cursor = index
	if !event.Double {
		return t, nil
	}
	if state.rows[state.cursor].item < 0 {
		state.toggleSelection()
		return t, nil
	}
	return t.openInfo()
}
