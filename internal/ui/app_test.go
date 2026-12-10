package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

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

func TestTabCyclingWraps(t *testing.T) {
	model := testModel()

	updated, _ := model.Update(keyMessage(tea.KeyTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Duplicates {
		t.Fatalf("after tab active = %q", got)
	}

	updated, _ = model.Update(keyMessage(tea.KeyShiftTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Explorer {
		t.Fatalf("after shift+tab active = %q", got)
	}

	updated, _ = model.Update(keyMessage(tea.KeyShiftTab))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Settings {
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
	if got := model.activeID(); got != screens.Temp {
		t.Fatalf("after 3 active = %q", got)
	}

	updated, _ = model.Update(runeMessage('9'))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Temp {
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
