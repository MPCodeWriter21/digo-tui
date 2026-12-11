package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// HandleMouse implements MouseHandler for the duplicate finder.
func (d DuplicateFinder) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := d.state
	if state.rules != nil {
		return d, nil
	}
	if state.minDialog != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(d.renderMinSizeDialog(styles, width, height), width, height, event) {
			state.minDialog = nil
			state.status = "Minimum size unchanged."
		}
		return d, nil
	}
	if state.dialog != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.dialog.view(styles, width, height), width, height, event) {
			state.dialog = nil
			state.status = "Deletion cancelled."
		}
		return d, nil
	}
	if state.rename != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.rename.view(styles, width, height), width, height, event) {
			state.rename = nil
			state.status = "Batch rename cancelled."
		}
		return d, nil
	}
	if state.moveBox != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.moveBox.view(styles, width, height), width, height, event) {
			state.moveBox = nil
			state.status = "Batch move cancelled."
		}
		return d, nil
	}
	if state.info != nil {
		if event.Wheel != 0 || event.Button != MouseButtonLeft {
			return d, nil
		}
		box := state.info.view(styles, width, height)
		if mouseOutside(box, width, height, event) {
			state.info = nil
			return d, nil
		}
		line, ok := mousePopupLine(box, width, height, event)
		if !ok {
			return d, nil
		}
		switch {
		case strings.Contains(line, "compute SHA-256"):
			command, started := state.info.startHash()
			if !started {
				return d, nil
			}
			return d, command
		case strings.Contains(line, "esc/i close"):
			state.info = nil
		}
		return d, nil
	}

	if id, ok := actionBarHit(styles, duplicateActions, width, event.X, event.Y, 3, event); ok {
		return d.runAction(id)
	}

	if event.Wheel != 0 {
		state.cursor = clampMouseIndex(state.cursor+event.Wheel*mouseWheelStep(height), len(state.rows))
		state.normalizeCursor()
		return d, nil
	}
	if event.Button != MouseButtonLeft {
		return d, nil
	}
	visible := height - 5
	if visible < 1 {
		visible = 1
	}
	index, ok := mouseListIndex(event.Y, 4, state.offset, len(state.rows), visible)
	if !ok {
		return d, nil
	}
	state.cursor = index
	state.normalizeCursor()
	if !event.Double {
		return d, nil
	}
	row := state.rows[state.cursor]
	if row.dirGroup >= 0 {
		state.toggleSelection()
		return d, nil
	}
	if row.section != "" || row.file < 0 {
		return d, nil
	}
	return d.openInfo()
}
