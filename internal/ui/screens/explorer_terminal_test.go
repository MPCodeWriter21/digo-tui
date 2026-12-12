package screens

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/pty"
	"github.com/MPCodeWriter21/digo-tui/internal/pty/ptyfake"
	"github.com/MPCodeWriter21/digo-tui/internal/terminal"
)

// terminalExplorer builds an Explorer with a fake terminal manager.
func terminalExplorer(t *testing.T, mode string) (Screen, *terminal.Manager, *[]*ptyfake.Session) {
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
	if mode == "" {
		mode = "floating"
	}
	screen := NewExplorer(ExplorerOptions{
		Root:         t.TempDir(),
		Keys:         keymap.Default(),
		Terminals:    manager,
		TerminalMode: mode,
	})
	return screen, manager, &started
}

// altBacktick builds the minimize chord as Windows and unix send it.
func altBacktick() tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'`'}, Alt: true}
}

func updateExplorer(t *testing.T, screen Screen, key tea.KeyMsg) Screen {
	t.Helper()
	next, _ := screen.Update(key)
	if next == nil {
		t.Fatal("Update returned a nil screen")
	}
	return next
}

func waitInput(t *testing.T, session *ptyfake.Session, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(string(session.Input()), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("input never contained %q: %q", want, session.Input())
}

func waitView(t *testing.T, screen Screen, want string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var view string
	for time.Now().Before(deadline) {
		view = screen.View(testStyles(), 100, 30)
		if strings.Contains(view, want) {
			return view
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("view never contained %q:\n%s", want, view)
	return ""
}

func TestExplorerTerminalStartsAndRenders(t *testing.T) {
	screen, manager, started := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	if manager.Active() == 0 || len(*started) != 1 {
		t.Fatalf("active = %d started = %d", manager.Active(), len(*started))
	}
	if !screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("a new terminal does not capture keys")
	}

	(*started)[0].Emit("\x1b[32mready-prompt\x1b[0m\r\n")
	view := waitView(t, screen, "ready-prompt")
	for _, want := range []string{"#1 bash", "detach"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestExplorerTerminalForwardsKeysAndDetaches(t *testing.T) {
	screen, manager, started := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	for _, value := range []rune{'x', '1'} {
		screen = pressRune(t, screen, value)
	}
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyTab})
	waitInput(t, (*started)[0], "x")
	waitInput(t, (*started)[0], "1")
	waitInput(t, (*started)[0], "\t")

	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	if screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("detach did not release the keys")
	}
	before := len((*started)[0].Input())
	pressRune(t, screen, 'j')
	if len((*started)[0].Input()) != before {
		t.Fatal("a detached terminal still received keys")
	}
}

func TestExplorerTerminalMinimizeAndRestore(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	screen = updateExplorer(t, screen, altBacktick())
	view := waitView(t, screen, "Terminals:")
	if !strings.Contains(view, "[1 bash]") {
		t.Fatalf("dock missing the session:\n%s", view)
	}
	if screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("a minimized terminal still captures keys")
	}

	screen = updateExplorer(t, screen, altBacktick())
	if manager.Active() == 0 || !screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("alt+` did not restore the session")
	}
}

func TestExplorerTerminalDockMouseRestores(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	screen = updateExplorer(t, screen, altBacktick())
	if _, err := manager.Get(1); !err {
		t.Fatal("session disappeared")
	}
	explorer := screen.(FileExplorer)
	screen.View(testStyles(), 100, 30)
	layout := explorer.state.term.layout
	if len(layout.chips) != 1 {
		t.Fatalf("chips = %+v", layout.chips)
	}
	next, _ := screen.(FileExplorer).HandleMouse(testStyles(), 100, 30, MouseEvent{
		X: layout.chips[0].start, Y: layout.dockRow, Button: MouseButtonLeft,
	})
	if next == nil || !next.(FileExplorer).CapturesAllKeys() {
		t.Fatal("clicking the dock chip did not restore the session")
	}
}

func TestExplorerTerminalSwitcher(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	screen = pressRune(t, screen, 'T')
	view := waitView(t, screen, "Terminal sessions")
	for _, want := range []string{"1", "2", "running"} {
		if !strings.Contains(view, want) {
			t.Fatalf("switcher missing %q:\n%s", want, view)
		}
	}
	if !screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("the session list does not capture keys")
	}
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyEnter})
	if manager.Active() == 0 || screen.(FileExplorer).state.term.switcher {
		t.Fatal("enter did not focus the selected session")
	}
}

func TestExplorerTerminalCloseConfirmsRunningProcess(t *testing.T) {
	screen, manager, started := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	screen = pressRune(t, screen, 'D')
	view := waitView(t, screen, "still has a running process")
	if !screen.(FileExplorer).state.term.confirmClose {
		t.Fatalf("close did not ask for confirmation:\n%s", view)
	}

	screen = pressRune(t, screen, 'n')
	if manager.Active() == 0 || len(manager.List()) != 1 {
		t.Fatal("cancelling the close killed the session")
	}
	if len(manager.List()) != 1 {
		t.Fatal("session list changed after cancelling")
	}

	screen = pressRune(t, screen, 'D')
	pressRune(t, screen, 'y')
	if len(manager.List()) != 0 {
		t.Fatalf("sessions = %d", len(manager.List()))
	}
	if !(*started)[0].Killed() {
		t.Fatal("close did not kill the shell")
	}
}

func TestExplorerTerminalExitClosesSession(t *testing.T) {
	screen, manager, started := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	(*started)[0].Exit(errors.New("exit 1"))
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !manager.Running(1) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	next, _ := screen.Update(terminalWakeMsg{})
	screen = next
	if len(manager.List()) != 0 {
		t.Fatalf("exited session still listed: %+v", manager.List())
	}
	explorer := screen.(FileExplorer)
	if explorer.state.term.focused || explorer.state.term.visible {
		t.Fatal("exited session stayed focused")
	}
	if !strings.Contains(explorer.state.status, "exited") {
		t.Fatalf("status = %q", explorer.state.status)
	}
}

func TestExplorerTerminalAttachKey(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	if screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("detach did not release the keys")
	}
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	if !screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("the detach key did not focus the terminal again")
	}
}

func TestExplorerTerminalMinimizeToggleKey(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, altBacktick())
	view := waitView(t, screen, "Terminals:")
	if !strings.Contains(view, "[1 bash]") {
		t.Fatalf("dock missing the session:\n%s", view)
	}
	screen = updateExplorer(t, screen, altBacktick())
	if !screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("alt+` did not restore the focused session")
	}
}

func TestExplorerTerminalFocusedLettersReachTheShell(t *testing.T) {
	screen, manager, started := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = pressRune(t, screen, 'M')
	waitInput(t, (*started)[0], "M")
	if !screen.(FileExplorer).CapturesAllKeys() {
		t.Fatal("typing M minimized the focused shell")
	}
}

func TestExplorerTerminalRightSplitReflowsListing(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "right")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	explorer := screen.(FileExplorer)
	view := explorer.View(testStyles(), 100, 30)
	rect := explorer.state.term.layout.rect
	if rect.Left <= 0 || rect.Right != 100 {
		t.Fatalf("right panel rect = %+v", rect)
	}
	lines := strings.Split(view, "\n")
	if len(lines) != 30 {
		t.Fatalf("view height = %d", len(lines))
	}
	plain := ansi.Strip(lines[0])
	if !strings.Contains(plain, "Explorer") {
		t.Fatalf("first row = %q", plain)
	}
	if strings.Contains(plain[:rect.Left], "│") {
		t.Fatalf("the listing paints over the terminal panel: %q", plain)
	}
	if !strings.Contains(plain[rect.Left:], "╭") {
		t.Fatalf("terminal border missing at column %d: %q", rect.Left, plain)
	}
}

func TestExplorerTerminalModes(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "floating")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	screen = updateExplorer(t, screen, tea.KeyMsg{Type: tea.KeyCtrlBackslash})
	explorer := screen.(FileExplorer)
	explorer.View(testStyles(), 100, 30)
	floating := explorer.state.term.layout

	screen = pressRune(t, screen, '|')
	explorer = screen.(FileExplorer)
	explorer.View(testStyles(), 100, 30)
	bottom := explorer.state.term.layout
	if bottom.rect.Left == floating.rect.Left && bottom.rect.Top == floating.rect.Top &&
		bottom.rect.Right == floating.rect.Right {
		t.Fatalf("bottom dock did not change the layout: %+v vs %+v", bottom.rect, floating.rect)
	}

	screen = pressRune(t, screen, '|')
	explorer = screen.(FileExplorer)
	explorer.View(testStyles(), 100, 30)
	right := explorer.state.term.layout
	if right.rect.Right != 100 {
		t.Fatalf("right dock = %+v", right.rect)
	}
	if explorer.state.term.mode != terminalRight {
		t.Fatalf("mode = %q", explorer.state.term.mode)
	}

	screen = pressRune(t, screen, '|')
	explorer = screen.(FileExplorer)
	explorer.View(testStyles(), 100, 30)
	if explorer.state.term.mode != terminalFloating {
		t.Fatalf("mode = %q after a full cycle", explorer.state.term.mode)
	}
}

func TestExplorerTerminalSplitFromConfig(t *testing.T) {
	screen, manager, _ := terminalExplorer(t, "bottom")
	defer manager.CloseAll()

	screen = pressRune(t, screen, 't')
	explorer := screen.(FileExplorer)
	explorer.View(testStyles(), 80, 24)
	if explorer.state.term.mode != terminalBottom {
		t.Fatalf("mode = %q", explorer.state.term.mode)
	}
	if layout := explorer.state.term.layout; layout.rect.Left != 0 {
		t.Fatalf("bottom dock left = %d", layout.rect.Left)
	}
}

func TestExplorerTerminalMissingManager(t *testing.T) {
	screen := NewExplorer(ExplorerOptions{Root: t.TempDir(), Keys: keymap.Default()})
	screen = pressRune(t, screen, 't')
	explorer := screen.(FileExplorer)
	if explorer.state.term != nil {
		t.Fatal("a terminal view was created without a manager")
	}
	if !strings.Contains(explorer.state.status, "not available") {
		t.Fatalf("status = %q", explorer.state.status)
	}
}
