package screens

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// HandleMouse implements MouseHandler for the settings form.
func (s SettingsScreen) HandleMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := s.state
	if state.themePicker != nil {
		return s.handleThemePickerMouse(styles, width, height, event)
	}
	if state.editing {
		return s, nil
	}
	if event.Wheel != 0 {
		state.cursor = clampMouseIndex(state.cursor+event.Wheel*mouseWheelStep(height), len(settingFields))
		return s, nil
	}
	if event.Button != MouseButtonLeft {
		return s, nil
	}
	visible := height - 6
	if visible < 1 {
		visible = 1
	}
	index, ok := mouseListIndex(event.Y, 5, state.offset, len(settingFields), visible)
	if !ok {
		return s, nil
	}
	state.cursor = index
	if event.Double {
		return s.Update(tea.KeyMsg{Type: tea.KeyEnter})
	}
	return s, nil
}

func (s SettingsScreen) handleThemePickerMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	state := s.state
	picker := state.themePicker
	box := s.renderThemePicker(styles, width, height)
	if event.Button == MouseButtonLeft && event.Wheel == 0 && mouseOutside(box, width, height, event) {
		return s.cancelThemePicker()
	}

	// The picker rows start under the title, the optional hint, and a blank.
	header := 3
	if height < 14 {
		header = 2
	}
	bounds := overlay.Bounds(box, width, height)
	maxRows := height - 4
	if height >= 14 {
		maxRows--
	}
	if height >= 11 {
		maxRows -= 2
	}
	if maxRows > 14 {
		maxRows = 14
	}
	if maxRows > len(state.themes) {
		maxRows = len(state.themes)
	}
	if maxRows < 1 {
		maxRows = 1
	}

	if event.Wheel != 0 {
		picker.cursor = clampMouseIndex(picker.cursor+event.Wheel*mouseWheelStep(height), len(state.themes))
		return s.previewThemeCursor()
	}
	if event.Button != MouseButtonLeft {
		return s, nil
	}
	row := event.Y - (bounds.Top + 1 + header)
	if row < 0 || row >= maxRows {
		return s, nil
	}
	index := picker.offset + row
	if index < 0 || index >= len(state.themes) {
		return s, nil
	}
	picker.cursor = index
	if event.Double {
		return s.Update(tea.KeyMsg{Type: tea.KeyEnter})
	}
	return s.previewThemeCursor()
}

func (s SettingsScreen) previewThemeCursor() (Screen, tea.Cmd) {
	state := s.state
	picker := state.themePicker
	if picker == nil || len(state.themes) == 0 {
		return s, nil
	}
	chosen := state.themes[picker.cursor]
	if state.previewed == chosen {
		return s, nil
	}
	state.previewed = chosen
	return s, previewTheme(chosen)
}

func (s SettingsScreen) cancelThemePicker() (Screen, tea.Cmd) {
	state := s.state
	picker := state.themePicker
	if picker == nil {
		return s, nil
	}
	original := picker.original
	state.themePicker = nil
	state.status = "Theme preview cancelled."
	if state.previewed != original {
		state.previewed = original
		return s, previewTheme(original)
	}
	return s, nil
}
