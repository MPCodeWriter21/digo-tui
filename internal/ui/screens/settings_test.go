package screens

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/config"
)

func settingsScreen(t *testing.T) (SettingsScreen, *[]config.Config) {
	t.Helper()
	saved := make([]config.Config, 0, 1)
	screen := NewSettings(SettingsOptions{
		Config:       config.Defaults(),
		Path:         "config.toml",
		Save:         func(cfg config.Config) error { saved = append(saved, cfg); return nil },
		Themes:       []string{"digo-dark", "digo-light"},
		StartScreens: []string{"explorer", "duplicates", "stats"},
	})
	typed, ok := screen.(SettingsScreen)
	if !ok {
		t.Fatalf("NewSettings returned %T", screen)
	}
	return typed, &saved
}

func pressKey(t *testing.T, screen SettingsScreen, key tea.KeyMsg) SettingsScreen {
	t.Helper()
	next, _ := screen.Update(key)
	typed, ok := next.(SettingsScreen)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return typed
}

func runeKey(value rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{value}}
}

func TestSettingsCyclesThemeAndStartScreen(t *testing.T) {
	screen, _ := settingsScreen(t)
	screen = pressKey(t, screen, runeKey('j'))
	screen = pressKey(t, screen, runeKey('j'))
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyRight})
	if got := screen.state.form.StartScreen; got != "duplicates" {
		t.Fatalf("start screen = %q, want duplicates", got)
	}

	screen = pressKey(t, screen, runeKey('k'))
	screen = pressKey(t, screen, runeKey('k'))
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if screen.state.themePicker == nil {
		t.Fatal("enter did not open the theme picker")
	}
	screen = pressKey(t, screen, runeKey('j'))
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if got := screen.state.form.Theme; got != "digo-light" {
		t.Fatalf("theme = %q, want digo-light", got)
	}
}

func TestSettingsThemePickerPreviewsWithoutCommitting(t *testing.T) {
	screen, _ := settingsScreen(t)
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if screen.state.themePicker == nil {
		t.Fatal("theme picker did not open")
	}
	next, command := screen.Update(runeKey('j'))
	screen = next.(SettingsScreen)
	if command == nil {
		t.Fatal("moving in the picker returned no preview command")
	}
	preview, ok := command().(ThemePreview)
	if !ok {
		t.Fatalf("preview command returned %T", command())
	}
	if preview.Name != "digo-light" {
		t.Fatalf("preview = %q, want digo-light", preview.Name)
	}
	if got := screen.state.form.Theme; got != "digo-dark" {
		t.Fatalf("preview committed the form theme: %q", got)
	}

	// Esc restores the original palette and leaves the form untouched.
	next, command = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	screen = next.(SettingsScreen)
	if screen.state.themePicker != nil {
		t.Fatal("esc did not close the picker")
	}
	restore, ok := command().(ThemePreview)
	if !ok || restore.Name != "digo-dark" {
		t.Fatalf("restore preview = %#v", command())
	}
	if got := screen.state.form.Theme; got != "digo-dark" {
		t.Fatalf("cancelled picker changed the form: %q", got)
	}
}

func TestSettingsTogglesAndEditsValues(t *testing.T) {
	screen, _ := settingsScreen(t)
	for settingFields[screen.state.cursor].Key != "ui.show_hidden" {
		screen = pressKey(t, screen, runeKey('j'))
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeySpace})
	if !screen.state.form.UI.ShowHidden {
		t.Fatal("show hidden did not toggle")
	}

	// Jump to the minimum-size row and type an exact value.
	for screen.state.cursor < len(settingFields)-1 && settingFields[screen.state.cursor].Key != "duplicates.min_size" {
		screen = pressKey(t, screen, runeKey('j'))
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if !screen.state.editing {
		t.Fatal("enter did not start editing")
	}
	screen.state.input = "2MiB"
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if got := screen.state.form.Duplicates.MinSize; got != 2<<20 {
		t.Fatalf("minimum size = %d, want %d", got, 2<<20)
	}
	if screen.state.err != nil {
		t.Fatalf("unexpected error: %v", screen.state.err)
	}
}

func TestSettingsRejectsInvalidValueWithoutSaving(t *testing.T) {
	screen, saved := settingsScreen(t)
	for settingFields[screen.state.cursor].Key != "duplicates.fuzzy_threshold" {
		screen = pressKey(t, screen, runeKey('j'))
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	screen.state.input = "2"
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if screen.state.err == nil {
		t.Fatal("out-of-range threshold was accepted")
	}
	screen = pressKey(t, screen, runeKey('s'))
	if len(*saved) != 0 {
		t.Fatalf("saved %d times, want 0", len(*saved))
	}
	if !strings.Contains(screen.View(testStyles(), 90, 24), "between 0 and 1") {
		t.Fatal("view does not show the validation error")
	}
}

func TestSettingsSaveAndRevert(t *testing.T) {
	screen, saved := settingsScreen(t)
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	screen = pressKey(t, screen, runeKey('j'))
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	next, command := screen.Update(runeKey('s'))
	screen = next.(SettingsScreen)
	if command == nil {
		t.Fatal("save returned no command")
	}
	if message := command(); message.(SettingsSaved).Config.Theme != "digo-light" {
		t.Fatalf("saved config = %+v", message)
	}
	if len(*saved) != 1 {
		t.Fatalf("saved %d times, want 1", len(*saved))
	}

	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	screen = pressKey(t, screen, runeKey('k'))
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if got := screen.state.form.Theme; got != "digo-dark" {
		t.Fatalf("picker choice = %q, want digo-dark", got)
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEsc})
	if got := screen.state.form.Theme; got != "digo-light" {
		t.Fatalf("revert left theme %q, want digo-light", got)
	}

	screen = pressKey(t, screen, runeKey('r'))
	if got := screen.state.form.Theme; got != config.Defaults().Theme {
		t.Fatalf("defaults theme = %q", got)
	}
}

func TestSettingsReportsSaveFailure(t *testing.T) {
	screen := NewSettings(SettingsOptions{
		Config: config.Defaults(),
		Path:   "config.toml",
		Save:   func(config.Config) error { return errors.New("disk full") },
	}).(SettingsScreen)
	screen = pressKey(t, screen, runeKey('s'))
	if screen.state.err == nil || !strings.Contains(screen.state.err.Error(), "disk full") {
		t.Fatalf("save error = %v", screen.state.err)
	}
}

func TestSettingsEditTextStartsFromCurrentValue(t *testing.T) {
	screen, _ := settingsScreen(t)
	for settingFields[screen.state.cursor].Key != "temp.patterns" {
		screen = pressKey(t, screen, runeKey('j'))
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if !screen.state.editing {
		t.Fatal("list field did not enter edit mode")
	}
	screen.state.input = "*.bak, **/cache.tmp"
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	want := []string{"*.bak", "**/cache.tmp"}
	if strings.Join(screen.state.form.Temp.Patterns, "|") != strings.Join(want, "|") {
		t.Fatalf("temp patterns = %v, want %v", screen.state.form.Temp.Patterns, want)
	}
}

func TestSettingsShowsReadOnlyKeymap(t *testing.T) {
	screen, _ := settingsScreen(t)
	screen = pressKey(t, screen, runeKey('G'))
	view := screen.View(testStyles(), 100, 30)
	if !strings.Contains(view, "Keybindings") {
		t.Fatalf("keymap field missing:\n%s", view)
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(screen.state.status, "config.toml") {
		t.Fatalf("key hint missing the config path: %q", screen.state.status)
	}
}

func TestSettingsEditsThemeDirectory(t *testing.T) {
	screen, _ := settingsScreen(t)
	screen = pressKey(t, screen, runeKey('j'))
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	for _, value := range "themes" {
		screen = pressKey(t, screen, runeKey(value))
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if got := screen.state.form.UI.ThemeDir; got != "themes" {
		t.Fatalf("theme dir = %q, want themes", got)
	}
}

func TestThemePickerScrollsLongList(t *testing.T) {
	names := make([]string, 0, 20)
	for index := 0; index < 20; index++ {
		names = append(names, "theme-"+strconv.Itoa(index))
	}
	cfg := config.Defaults()
	cfg.Theme = names[0]
	screen := NewSettings(SettingsOptions{
		Config:       cfg,
		Path:         "config.toml",
		Themes:       names,
		StartScreens: []string{"explorer"},
	}).(SettingsScreen)
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	for index := 0; index < len(names)-1; index++ {
		screen = pressKey(t, screen, runeKey('j'))
	}
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, names[len(names)-1]) {
		t.Fatalf("bottom of the list is not visible:\n%s", view)
	}
	if strings.Contains(view, names[0]) {
		t.Fatalf("offscreen first theme is still rendered:\n%s", view)
	}
}

func TestSettingsEditsOverviewRows(t *testing.T) {
	screen, _ := settingsScreen(t)
	for settingFields[screen.state.cursor].Key != "analysis.overview_top" {
		screen = pressKey(t, screen, runeKey('j'))
	}
	before := screen.state.form.Analysis.OverviewTop
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyRight})
	if got := screen.state.form.Analysis.OverviewTop; got != before+1 {
		t.Fatalf("overview rows = %d, want %d", got, before+1)
	}
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	screen.state.input = "25"
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if got := screen.state.form.Analysis.OverviewTop; got != 25 {
		t.Fatalf("overview rows after edit = %d, want 25", got)
	}
}

func TestThemePickerBordersFitSmallScreens(t *testing.T) {
	cases := []struct{ width, height int }{
		{70, 14},
		{40, 10},
		{50, 6},
	}
	for _, tc := range cases {
		screen, _ := settingsScreen(t)
		screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
		if screen.state.themePicker == nil {
			t.Fatal("enter did not open the theme picker")
		}

		view := screen.View(testStyles(), tc.width, tc.height)
		lines := strings.Split(view, "\n")
		if len(lines) != tc.height {
			t.Fatalf("%dx%d lines = %d, want %d", tc.width, tc.height, len(lines), tc.height)
		}
		for index, line := range lines {
			if got := lipgloss.Width(line); got != tc.width {
				t.Fatalf("%dx%d line %d width = %d, want %d: %q", tc.width, tc.height, index, got, tc.width, line)
			}
		}
		plain := ansi.Strip(view)
		for _, want := range []string{"╭", "╮", "╰", "╯", "Themes"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("%dx%d popup missing %q:\n%s", tc.width, tc.height, want, plain)
			}
		}
	}
}

func TestThemePickerKeepsRowTextIntact(t *testing.T) {
	screen, _ := settingsScreen(t)
	screen = pressKey(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	screen = pressKey(t, screen, runeKey('j'))
	view := ansi.Strip(screen.View(testStyles(), 80, 16))
	if !strings.Contains(view, "digo-light") || !strings.Contains(view, "Default light palette") {
		t.Fatalf("picker row lost its text:\n%s", view)
	}
}
