package screens

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/config"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
)

// editorScreen builds a Settings screen whose editor command is injectable.
func editorScreen(t *testing.T, dir string) (*SettingsScreen, *[]config.Config) {
	t.Helper()
	saved := make([]config.Config, 0, 1)
	path := filepath.Join(dir, "config.toml")
	screen := NewSettings(SettingsOptions{
		Config:       config.Defaults(),
		Path:         path,
		Save:         func(cfg config.Config) error { saved = append(saved, cfg); return config.Save(path, cfg) },
		Themes:       []string{"digo-dark", "digo-light"},
		StartScreens: []string{"explorer"},
	}).(SettingsScreen)
	return &screen, &saved
}

func sendKey(t *testing.T, screen *SettingsScreen, key tea.KeyMsg) tea.Cmd {
	t.Helper()
	next, cmd := screen.Update(key)
	typed, ok := next.(SettingsScreen)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	*screen = typed
	return cmd
}

func TestSettingsEditorCommandResolvesVisualFirst(t *testing.T) {
	t.Setenv("VISUAL", "nvim -f")
	t.Setenv("EDITOR", "vi")
	name, args, ok := editorCommand()
	if !ok || name != "nvim" || strings.Join(args, " ") != "-f" {
		t.Fatalf("visual = %q %q ok=%v", name, args, ok)
	}
	t.Setenv("VISUAL", "")
	name, args, ok = editorCommand()
	if !ok || name != "vi" || len(args) != 0 {
		t.Fatalf("editor = %q %q ok=%v", name, args, ok)
	}
}

func TestSettingsEditFileSavesFormFirst(t *testing.T) {
	dir := t.TempDir()
	screen, saved := editorScreen(t, dir)
	screen.state.editor = func() (string, []string, bool) { return "true", nil, true }

	// Toggle "Show hidden" so the form holds an unsaved edit.
	for index := 0; index < 3; index++ {
		sendKey(t, screen, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	}
	sendKey(t, screen, tea.KeyMsg{Type: tea.KeySpace})
	sendKey(t, screen, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'E'}})
	if !screen.state.confirmEditor {
		t.Fatal("first press did not ask before overwriting")
	}
	if len(*saved) != 0 {
		t.Fatal("the form was saved before the confirmation")
	}

	cmd := sendKey(t, screen, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'E'}})
	if len(*saved) != 1 {
		t.Fatalf("saved %d configs, want the form saved once", len(*saved))
	}
	if cmd == nil {
		t.Fatal("confirmed editor request returned no command")
	}
	if screen.state.confirmEditor {
		t.Fatal("confirmation stayed armed after saving")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.toml")); err != nil {
		t.Fatalf("confirmed save did not write the file: %v", err)
	}
}

func TestSettingsEditFileCreatesMissingFile(t *testing.T) {
	dir := t.TempDir()
	screen, saved := editorScreen(t, dir)
	screen.state.editor = func() (string, []string, bool) { return "true", nil, true }

	cmd := sendKey(t, screen, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'E'}})
	if cmd == nil {
		t.Fatal("editor request returned no command")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.toml")); err != nil {
		t.Fatalf("missing file was not created: %v", err)
	}
	if len(*saved) != 1 {
		t.Fatalf("saved %d configs, want 1", len(*saved))
	}
}

func TestSettingsEditFileRejectsMissingEditor(t *testing.T) {
	dir := t.TempDir()
	screen, _ := editorScreen(t, dir)
	screen.state.editor = func() (string, []string, bool) { return "", nil, false }

	cmd := sendKey(t, screen, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'E'}})
	if cmd != nil {
		t.Fatal("missing editor still returned a command")
	}
	if !strings.Contains(screen.state.status, "$VISUAL") {
		t.Fatalf("status = %q", screen.state.status)
	}
}

func TestSettingsEditorReloadsValidConfig(t *testing.T) {
	dir := t.TempDir()
	screen, _ := editorScreen(t, dir)
	path := filepath.Join(dir, "config.toml")

	next := config.Defaults()
	next.Theme = "digo-light"
	next.UI.ShowHidden = true
	if err := config.Save(path, next); err != nil {
		t.Fatalf("save: %v", err)
	}
	screen.state.load = func() (config.Config, error) { return config.Load(path) }

	loaded, cmd := screen.Update(SettingsEditorDone{})
	*screen = loaded.(SettingsScreen)
	if cmd == nil {
		t.Fatal("successful reload returned no message")
	}
	msg := cmd()
	event, ok := msg.(SettingsReloaded)
	if !ok {
		t.Fatalf("reload message = %T", msg)
	}
	if event.Config.Theme != "digo-light" || !event.Config.UI.ShowHidden {
		t.Fatalf("reloaded config = %+v", event.Config)
	}
	if screen.state.form.Theme != "digo-light" || screen.state.original.Theme != "digo-light" {
		t.Fatalf("form theme = %q original = %q", screen.state.form.Theme, screen.state.original.Theme)
	}
}

func TestSettingsEditorKeepsConfigOnInvalidFile(t *testing.T) {
	dir := t.TempDir()
	screen, _ := editorScreen(t, dir)
	before := screen.state.original
	screen.state.load = func() (config.Config, error) { return config.Config{}, errors.New("bad toml") }

	next, cmd := screen.Update(SettingsEditorDone{})
	*screen = next.(SettingsScreen)
	if cmd != nil {
		t.Fatal("invalid reload returned a message")
	}
	if !reflect.DeepEqual(screen.state.original, before) {
		t.Fatal("invalid reload replaced the running config")
	}
	if !strings.Contains(screen.state.status, "bad toml") {
		t.Fatalf("status = %q", screen.state.status)
	}
	if screen.state.err == nil {
		t.Fatal("invalid reload did not record an error")
	}
}

func TestSettingsEditorFailureReportsStatus(t *testing.T) {
	dir := t.TempDir()
	screen, _ := editorScreen(t, dir)
	next, cmd := screen.Update(SettingsEditorDone{Err: errors.New("exit 1")})
	*screen = next.(SettingsScreen)
	if cmd != nil {
		t.Fatal("failed editor returned a message")
	}
	if !strings.Contains(screen.state.status, "exit 1") {
		t.Fatalf("status = %q", screen.state.status)
	}
}

func TestSettingsViewShowsConfigPathAndEditKey(t *testing.T) {
	dir := t.TempDir()
	screen, _ := editorScreen(t, dir)
	view := ansi.Strip(screen.View(testStyles(), 200, 40))
	if !strings.Contains(view, filepath.Join(dir, "config.toml")) {
		t.Fatalf("view missing config path:\n%s", view)
	}
	if !strings.Contains(view, "E edit config") {
		t.Fatalf("view missing the edit hint:\n%s", view)
	}
}

func TestApplyReloadedUpdatesScreens(t *testing.T) {
	cfg := config.Defaults()
	cfg.UI.ShowHidden = true
	cfg.UI.NerdFonts = true
	cfg.Analysis.MaxDepth = 7
	cfg.Duplicates.Scope = "both"
	cfg.Duplicates.MinSize = 2048

	explorer := NewExplorer(ExplorerOptions{Root: t.TempDir()}).(FileExplorer)
	ApplyReloaded(explorer, ReloadedConfig{Config: cfg, Keys: keymap.Default()})
	if !explorer.state.options.ShowHidden || !explorer.state.options.NerdFonts {
		t.Fatal("explorer UI options were not applied")
	}

	duplicates := NewDuplicates(DuplicateOptions{Root: t.TempDir()}).(DuplicateFinder)
	ApplyReloaded(duplicates, ReloadedConfig{Config: cfg, Keys: keymap.Default()})
	if duplicates.state.options.MaxDepth != 7 || duplicates.state.options.Scope != "both" ||
		duplicates.state.options.MinSize != 2048 {
		t.Fatalf("duplicate options = %+v", duplicates.state.options)
	}

	temp := NewTemp(TempOptions{Root: t.TempDir()}).(TempFinder)
	ApplyReloaded(temp, ReloadedConfig{Config: cfg, Keys: keymap.Default()})
	if temp.state.options.MaxDepth != 7 {
		t.Fatalf("temp depth = %d", temp.state.options.MaxDepth)
	}
}
