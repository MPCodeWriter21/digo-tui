package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// HandleMouse implements MouseHandler for the file explorer.
func (e FileExplorer) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := e.state
	if state.deleting {
		return e, nil
	}
	fullWidth, fullHeight := width, height
	if next, command, handled := e.handleTerminalMouse(styles, fullWidth, fullHeight, event); handled {
		return next, command
	}
	panelWidth, panelHeight, split := e.terminalSplit(fullWidth, fullHeight)
	if split {
		if state.term.mode == terminalRight {
			width = fullWidth - panelWidth
		} else {
			height = fullHeight - panelHeight
		}
	}
	if state.menu != nil {
		return e.handleMenuMouse(styles, width, height, event)
	}
	if state.dialog != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.dialog.view(styles, width, height), width, height, event) {
			state.dialog = nil
			state.status = "Deletion cancelled."
		}
		return e, nil
	}
	if state.rename != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.rename.view(styles, width, height), width, height, event) {
			state.rename = nil
			state.status = "Batch rename cancelled."
		}
		return e, nil
	}
	if state.moveBox != nil {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(state.moveBox.view(styles, width, height), width, height, event) {
			state.moveBox = nil
			state.status = "Batch move cancelled."
		}
		return e, nil
	}
	if state.pasteBox != nil {
		return e.handlePasteMouse(styles, width, height, event)
	}
	if state.search.prompt != promptNone {
		return e.handlePromptMouse(styles, width, height, event)
	}
	if state.analysisMenu {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(e.renderAnalysisMenu(styles, width), width, height, event) {
			state.analysisMenu = false
			state.status = "Analysis menu closed."
		}
		return e, nil
	}
	if state.info != nil {
		return e.handleInfoMouse(styles, width, height, event)
	}

	if event.Wheel == 0 && event.Button == MouseButtonBackward {
		return e.navigateHistory(-1)
	}
	if event.Wheel == 0 && event.Button == MouseButtonForward {
		return e.navigateHistory(1)
	}
	if action, ok := explorerNavHit(styles, width, event); ok {
		return e.runNavAction(action)
	}
	if event.Wheel == 0 && event.Button == MouseButtonRight {
		return e.openMenuAt(event.X, event.Y)
	}

	if event.Wheel != 0 {
		step := mouseWheelStep(height)
		if event.Wheel > 0 {
			e.scrollCursor(step)
		} else {
			e.scrollCursor(-step)
		}
		return e, nil
	}
	if event.Wheel != 0 || event.Button != MouseButtonLeft {
		return e, nil
	}

	visible := height - 5
	if visible < 1 {
		visible = 1
	}
	if state.search.active {
		index, ok := mouseListIndex(event.Y, 4, state.search.offset, len(state.search.results), visible)
		if !ok {
			return e, nil
		}
		state.search.cursor = index
		if event.Double {
			return e.openSearchResult()
		}
		return e, nil
	}

	index, ok := mouseListIndex(event.Y, 4, state.offset, len(state.entries), visible)
	if !ok {
		return e, nil
	}
	state.cursor = index
	state.anchor = index
	if event.Double {
		return e.activate()
	}
	return e, nil
}

func (e FileExplorer) scrollCursor(delta int) {
	state := e.state
	if state.search.active {
		state.search.cursor = clampMouseIndex(state.search.cursor+delta, len(state.search.results))
		return
	}
	state.cursor = clampMouseIndex(state.cursor+delta, len(state.entries))
	state.anchor = state.cursor
}

func (e FileExplorer) handleInfoMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := e.state
	if event.Wheel != 0 {
		return e, nil
	}
	if event.Button != MouseButtonLeft {
		return e, nil
	}
	box := state.info.view(styles, width, height)
	if mouseOutside(box, width, height, event) {
		state.info = nil
		return e, nil
	}
	line, ok := mousePopupLine(box, width, height, event)
	if !ok {
		return e, nil
	}
	switch {
	case strings.Contains(line, "compute SHA-256"):
		command, started := state.info.startHash()
		if !started {
			return e, nil
		}
		return e, command
	case strings.Contains(line, "esc/i close"):
		state.info = nil
	}
	return e, nil
}

func (e FileExplorer) handlePasteMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := e.state
	if event.Wheel != 0 {
		return e, nil
	}
	if event.Button != MouseButtonLeft {
		return e, nil
	}
	box := state.pasteBox.view(styles, width, height)
	if mouseOutside(box, width, height, event) {
		state.pasteBox = nil
		state.status = "Paste cancelled."
		return e, nil
	}
	line, ok := mousePopupLine(box, width, height, event)
	if !ok {
		return e, nil
	}
	if strings.Contains(line, "paste") && strings.Contains(line, "esc cancel") {
		switch state.pasteBox.handleKey(tea.KeyMsg{Type: tea.KeyEnter}) {
		case pasteActionCancel:
			state.pasteBox = nil
			state.status = "Paste cancelled."
		case pasteActionApplied:
			return e.startPaste()
		}
	}
	return e, nil
}

func (e FileExplorer) handlePromptMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := e.state
	if event.Wheel != 0 || event.Button != MouseButtonLeft {
		return e, nil
	}
	if mouseOutside(e.renderPrompt(styles, width), width, height, event) {
		state.search.prompt = promptNone
		state.search.input = ""
		state.search.notice = ""
		state.status = "Prompt cancelled."
	}
	return e, nil
}
