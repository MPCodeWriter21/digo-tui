package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

func testModel() Model {
	model := New(Options{
		StartPath:   "/tmp/project",
		ConfigPath:  "/tmp/project/.digo.toml",
		Version:     "digo test",
		Styles:      theme.NewStyles(theme.Default()),
		StartScreen: screens.Explorer,
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return updated.(Model)
}

func keyMessage(key tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: key}
}

func runeMessage(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestNewStartsOnConfiguredScreen(t *testing.T) {
	model := New(Options{StartScreen: screens.Stats})
	if got := model.activeID(); got != screens.Stats {
		t.Fatalf("active = %q, want %q", got, screens.Stats)
	}
}

func TestNewUnknownScreenFallsBack(t *testing.T) {
	model := New(Options{StartScreen: "missing"})
	if got := model.activeID(); got != screens.Explorer {
		t.Fatalf("active = %q, want %q", got, screens.Explorer)
	}
}

func TestSystemTabShortcut(t *testing.T) {
	model := testModel()
	updated, _ := model.Update(runeMessage('7'))
	model = updated.(Model)
	if got := model.activeID(); got != screens.System {
		t.Fatalf("key 7 active = %q", got)
	}
}

func TestCustomGlobalQuit(t *testing.T) {
	keys, err := keymap.Build(map[string]map[string][]string{
		"global": {"quit": {"x"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	model := New(Options{StartScreen: screens.Explorer, Keys: keys})
	updated, cmd := model.Update(runeMessage('q'))
	if cmd != nil {
		t.Fatalf("unbound q still returned a command: %v", cmd)
	}
	_, cmd = updated.(Model).Update(runeMessage('x'))
	if cmd == nil {
		t.Fatal("custom quit key returned no command")
	}
}

func TestThemePreviewAppliesPalette(t *testing.T) {
	model := testModel()
	updated, _ := model.Update(screens.ThemePreview{Name: "digo-light"})
	model = updated.(Model)
	if got := model.styles.Palette.Name; got != "digo-light" {
		t.Fatalf("preview theme = %q, want digo-light", got)
	}

	updated, _ = model.Update(screens.ThemePreview{Name: "missing"})
	model = updated.(Model)
	if got := model.styles.Palette.Name; got != theme.Default().Name {
		t.Fatalf("unknown preview = %q, want the default", got)
	}
}

func TestHelpReflectsCustomKeymap(t *testing.T) {
	keys, err := keymap.Build(map[string]map[string][]string{
		"global":   {"help": {"f1"}},
		"explorer": {"analysis": {"w"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	model := New(Options{
		StartPath:   "/tmp/project",
		Styles:      theme.NewStyles(theme.Default()),
		StartScreen: screens.Explorer,
		Keys:        keys,
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	model = updated.(Model)
	updated, _ = model.Update(keyMessage(tea.KeyF1))
	model = updated.(Model)
	if !model.showHelp {
		t.Fatal("custom help key did not open the popup")
	}
	view := model.View()
	for _, want := range []string{"Keyboard shortcuts", "f1"} {
		if !strings.Contains(view, want) {
			t.Fatalf("help missing %q:\n%s", want, view)
		}
	}
	updated, _ = model.Update(runeMessage('G'))
	model = updated.(Model)
	view = model.View()
	for _, want := range []string{"analyze", "w"} {
		if !strings.Contains(view, want) {
			t.Fatalf("scrolled help missing %q:\n%s", want, view)
		}
	}
}

func TestTabCyclingWraps(t *testing.T) {
	model := testModel()

	updated, _ := model.Update(keyMessage(tea.KeyTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Overview {
		t.Fatalf("after tab active = %q", got)
	}

	updated, _ = model.Update(keyMessage(tea.KeyShiftTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Explorer {
		t.Fatalf("after shift+tab active = %q", got)
	}

	updated, _ = model.Update(keyMessage(tea.KeyShiftTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.System {
		t.Fatalf("wrap backwards active = %q", got)
	}

	updated, _ = model.Update(keyMessage(tea.KeyTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Explorer {
		t.Fatalf("wrap forwards active = %q", got)
	}
}

func TestDigitsReachActiveInputDialog(t *testing.T) {
	model := New(Options{
		StartPath:   "/tmp/project",
		Version:     "digo test",
		Styles:      theme.NewStyles(theme.Default()),
		StartScreen: screens.Duplicates,
		Duplicates: screens.DuplicateOptions{
			Root:    "/tmp/project",
			MinSize: 4096,
		},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model = updated.(Model)

	updated, _ = model.Update(runeMessage('m'))
	model = updated.(Model)
	updated, _ = model.Update(runeMessage('1'))
	model = updated.(Model)

	if got := model.activeID(); got != screens.Duplicates {
		t.Fatalf("digit switched tabs while the input was open: active = %q", got)
	}
	if view := model.View(); !strings.Contains(view, "40961_") {
		t.Fatalf("digit was not typed into the dialog:\n%s", view)
	}

	updated, _ = model.Update(keyMessage(tea.KeyEsc))
	model = updated.(Model)
	updated, _ = model.Update(runeMessage('1'))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Explorer {
		t.Fatalf("digit did not switch tabs after the dialog closed: active = %q", got)
	}
}

func TestNumberKeysJump(t *testing.T) {
	model := testModel()

	updated, _ := model.Update(runeMessage('3'))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Duplicates {
		t.Fatalf("after 3 active = %q", got)
	}

	updated, _ = model.Update(runeMessage('9'))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Duplicates {
		t.Fatalf("out-of-range jump changed screen to %q", got)
	}
}

func TestHelpToggle(t *testing.T) {
	model := testModel()

	updated, _ := model.Update(runeMessage('?'))
	model = updated.(Model)
	if !model.showHelp {
		t.Fatal("help did not open")
	}
	if !strings.Contains(model.View(), "Keyboard shortcuts") {
		t.Fatal("help view missing")
	}

	updated, _ = model.Update(keyMessage(tea.KeyEsc))
	model = updated.(Model)
	if model.showHelp {
		t.Fatal("esc did not close help")
	}

	updated, _ = model.Update(runeMessage('?'))
	model = updated.(Model)
	updated, _ = model.Update(runeMessage('q'))
	model = updated.(Model)
	if model.showHelp {
		t.Fatal("q did not close help")
	}
}

func TestQuitKeys(t *testing.T) {
	model := testModel()

	for _, key := range []tea.KeyMsg{runeMessage('q'), keyMessage(tea.KeyCtrlC)} {
		_, cmd := model.Update(key)
		if cmd == nil {
			t.Fatalf("%q returned no command", key.String())
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%q returned %T, want tea.QuitMsg", key.String(), cmd())
		}
	}
}

func TestViewFillsHeight(t *testing.T) {
	model := testModel()
	view := model.View()
	if got := strings.Count(view, "\n") + 1; got != 24 {
		t.Fatalf("view height = %d, want 24\n%s", got, view)
	}
}

func TestViewSmallTerminal(t *testing.T) {
	model := New(Options{
		StartPath:   "/tmp/project",
		Version:     "digo test",
		Styles:      theme.NewStyles(theme.Default()),
		StartScreen: screens.Explorer,
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 20, Height: 4})
	model = updated.(Model)

	view := model.View()
	if view == "" {
		t.Fatal("small view is empty")
	}
	if got := strings.Count(view, "\n") + 1; got > 4 {
		t.Fatalf("small view height = %d, want at most 4", got)
	}
}

func TestHeaderShowsVersionAndPath(t *testing.T) {
	model := testModel()
	view := model.View()
	firstLine := strings.SplitN(view, "\n", 2)[0]
	if !strings.Contains(firstLine, "digo test") {
		t.Fatalf("header missing version: %q", firstLine)
	}
	if !strings.Contains(firstLine, "/tmp/project") {
		t.Fatalf("header missing path: %q", firstLine)
	}
}

func TestAnalysisRequestSwitchesTabAndStartsScan(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	model := New(Options{
		StartPath:   root,
		Version:     "digo test",
		Styles:      theme.NewStyles(theme.Default()),
		StartScreen: screens.Explorer,
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	model = updated.(Model)

	updated, command := model.Update(screens.AnalysisRequest{Target: screens.Temp, Root: target})
	model = updated.(Model)
	if command == nil {
		t.Fatal("analysis request returned no command")
	}
	if got := model.activeID(); got != screens.Temp {
		t.Fatalf("active = %q, want temp", got)
	}
	if view := model.View(); !strings.Contains(view, target) {
		t.Fatalf("target path missing from the temp screen: %s", view)
	}

	updated, _ = model.Update(runeMessage('c'))
	_ = updated
}

func TestHelpShowsActiveTabBindings(t *testing.T) {
	model := testModel()

	updated, _ := model.Update(runeMessage('?'))
	model = updated.(Model)
	view := model.View()
	for _, want := range []string{"Keyboard shortcuts", "Explorer", "Global", "Navigation", "scroll"} {
		if !strings.Contains(view, want) {
			t.Fatalf("explorer help missing %q: %s", want, view)
		}
	}
	if strings.Contains(view, "analyze / full overview") {
		t.Fatal("the explorer help started scrolled to the bottom")
	}

	updated, _ = model.Update(runeMessage('G'))
	model = updated.(Model)
	view = model.View()
	for _, want := range []string{"analyze", "toggle hidden", "Terminal"} {
		if !strings.Contains(view, want) {
			t.Fatalf("scrolled explorer help missing %q: %s", want, view)
		}
	}

	updated, _ = model.Update(keyMessage(tea.KeyEsc))
	model = updated.(Model)
	updated, _ = model.Update(runeMessage('3'))
	model = updated.(Model)
	updated, _ = model.Update(runeMessage('?'))
	model = updated.(Model)
	view = model.View()
	for _, want := range []string{"Temp files", "start scan", "cancel scan"} {
		if !strings.Contains(view, want) {
			t.Fatalf("temp help missing %q: %s", want, view)
		}
	}
	if strings.Contains(view, "toggle hidden") {
		t.Fatalf("temp help showed explorer bindings: %s", view)
	}
}

func TestLightThemePaintsTheWholeView(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })

	model := testModel()
	updated, _ := model.Update(screens.ThemePreview{Name: "digo-light"})
	model = updated.(Model)

	view := model.View()
	lines := strings.Split(view, "\n")
	if len(lines) != 24 {
		t.Fatalf("lines = %d, want 24", len(lines))
	}
	for index, line := range lines {
		if got := lipgloss.Width(line); got != 80 {
			t.Fatalf("line %d width = %d, want 80", index, got)
		}
		if !strings.Contains(line, "48;2;247;249;252") {
			t.Fatalf("line %d does not paint the light background: %q", index, line)
		}
	}
}
