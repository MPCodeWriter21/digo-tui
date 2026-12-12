package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/pty"
	"github.com/MPCodeWriter21/digo-tui/internal/pty/ptyfake"
	"github.com/MPCodeWriter21/digo-tui/internal/terminal"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// terminalModel starts an Explorer with a fake shell attached.
func terminalModel(t *testing.T) (Model, *terminal.Manager, *[]*ptyfake.Session) {
	t.Helper()
	started := make([]*ptyfake.Session, 0, 1)
	manager := terminal.NewManager(terminal.Options{
		Shell:      []string{"bash"},
		Scrollback: 50,
		Start: func(spec pty.Spec) (pty.Session, error) {
			session := ptyfake.New(spec.Size)
			started = append(started, session)
			return session, nil
		},
	})
	root := t.TempDir()
	model := New(Options{
		StartPath:   root,
		Styles:      theme.NewStyles(theme.Default()),
		StartScreen: screens.Explorer,
		Explorer: screens.ExplorerOptions{
			Root:         root,
			Keys:         keymap.Default(),
			Terminals:    manager,
			TerminalMode: "floating",
		},
		Keys: keymap.Default(),
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return updated.(Model), manager, &started
}

func sendModelKey(t *testing.T, model Model, key tea.KeyMsg) (Model, tea.Cmd) {
	t.Helper()
	updated, command := model.Update(key)
	next, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update returned %T", updated)
	}
	return next, command
}

func TestFocusedTerminalReceivesRouterKeys(t *testing.T) {
	model, manager, started := terminalModel(t)
	defer manager.CloseAll()

	model, _ = sendModelKey(t, model, runeMessage('t'))
	if len(*started) != 1 {
		t.Fatalf("started %d terminals", len(*started))
	}
	model, _ = sendModelKey(t, model, runeMessage('t'))
	model, _ = sendModelKey(t, model, tea.KeyMsg{Type: tea.KeyTab})
	model, command := sendModelKey(t, model, runeMessage('2'))
	if command != nil {
		t.Fatal("a digit started a command while the terminal was focused")
	}
	if model.activeID() != screens.Explorer {
		t.Fatalf("active = %q", model.activeID())
	}
	_, _ = sendModelKey(t, model, runeMessage('q'))
	_, _ = sendModelKey(t, model, tea.KeyMsg{Type: tea.KeyCtrlC})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		input := string((*started)[0].Input())
		if strings.Contains(input, "t\t2q") && strings.Contains(input, "\x03") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("shell input = %q", (*started)[0].Input())
}

func TestDetachedTerminalRestoresRouterKeys(t *testing.T) {
	model, manager, started := terminalModel(t)
	defer manager.CloseAll()

	model, _ = sendModelKey(t, model, runeMessage('t'))
	model, _ = sendModelKey(t, model, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	if model.current().(screens.FileExplorer).CapturesAllKeys() {
		t.Fatal("detach did not release the keyboard")
	}

	before := len((*started)[0].Input())
	model, _ = sendModelKey(t, model, tea.KeyMsg{Type: tea.KeyTab})
	if model.activeID() == screens.Explorer {
		t.Fatal("tab did not switch tabs after detaching")
	}
	if len((*started)[0].Input()) != before {
		t.Fatal("a detached terminal received keys")
	}
}
