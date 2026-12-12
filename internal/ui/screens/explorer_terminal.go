package screens

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/cvt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/terminal"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// terminalMode is how an active terminal docks in the Explorer.
type terminalMode string

const (
	terminalFloating terminalMode = "floating"
	terminalBottom   terminalMode = "bottom"
	terminalRight    terminalMode = "right"
)

// parseTerminalMode accepts the config values and falls back to floating.
func parseTerminalMode(value string) terminalMode {
	switch terminalMode(value) {
	case terminalBottom:
		return terminalBottom
	case terminalRight:
		return terminalRight
	default:
		return terminalFloating
	}
}

func (m terminalMode) next() terminalMode {
	switch m {
	case terminalBottom:
		return terminalRight
	case terminalRight:
		return terminalFloating
	default:
		return terminalBottom
	}
}

// terminalLayout is the last rendered geometry, used for mouse hit-testing.
type terminalLayout struct {
	rect    overlay.Rect
	cols    int
	rows    int
	chips   []terminalChip
	dockRow int
}

// terminalChip is one clickable minimized-session chip in the dock.
type terminalChip struct {
	id    int
	start int
	end   int
}

// terminalUI is the Explorer's view of terminal sessions. The sessions
// themselves live in the shared manager so they keep running when another tab
// is visible.
type terminalUI struct {
	focused        bool
	visible        bool
	mode           terminalMode
	minimized      map[int]bool
	switcher       bool
	switcherCursor int
	switcherBox    string
	confirmClose   bool
	closeTarget    int
	layout         terminalLayout
}

// terminalWakeMsg reports that a session produced output or exited.
type terminalWakeMsg struct{}

// waitForTerminal blocks until the manager reports activity, so the UI repaints
// while a shell keeps writing.
func waitForTerminal(manager *terminal.Manager) tea.Cmd {
	if manager == nil {
		return nil
	}
	return func() tea.Msg {
		manager.Wait()
		return terminalWakeMsg{}
	}
}

// CapturesAllKeys reports whether the terminal owns the keyboard. The router
// then forwards tab, quit, and digit bindings to the shell.
func (e FileExplorer) CapturesAllKeys() bool {
	ui := e.state.term
	return ui != nil && (ui.focused || ui.switcher || ui.confirmClose)
}

// terminalActiveVisible reports whether the active session should be drawn.
func (e FileExplorer) terminalActiveVisible() bool {
	ui := e.state.term
	manager := e.state.options.Terminals
	if ui == nil || manager == nil {
		return false
	}
	active := manager.Active()
	return active != 0 && !ui.minimized[active]
}

// terminalSplit returns the panel size and whether the active terminal docks
// beside or below the listing instead of floating over it.
func (e FileExplorer) terminalSplit(width, height int) (int, int, bool) {
	ui := e.state.term
	if ui == nil || e.state.options.Terminals == nil || !ui.visible || !e.terminalActiveVisible() {
		return 0, 0, false
	}
	switch ui.mode {
	case terminalRight:
		panelWidth, _ := terminalBoxSize(terminalRight, width, height)
		if width-panelWidth < 24 {
			return 0, 0, false
		}
		return panelWidth, height, true
	case terminalBottom:
		_, panelHeight := terminalBoxSize(terminalBottom, width, height)
		if height-panelHeight < 8 {
			return 0, 0, false
		}
		return width, panelHeight, true
	}
	return 0, 0, false
}

// terminalView returns the UI state, creating it on first use.
func (s *explorerState) terminalView() *terminalUI {
	if s.term == nil {
		s.term = &terminalUI{
			mode:      parseTerminalMode(s.options.TerminalMode),
			minimized: make(map[int]bool),
		}
	}
	if s.term.minimized == nil {
		s.term.minimized = make(map[int]bool)
	}
	return s.term
}

// openTerminal starts a shell in the selected directory and focuses it.
func (e FileExplorer) openTerminal() (Screen, tea.Cmd) {
	state := e.state
	manager := state.options.Terminals
	if manager == nil {
		state.status = "Terminal sessions are not available."
		return e, nil
	}
	dir := state.cwd
	if entry, ok := state.current(); ok && entry.IsDir {
		dir = entry.Path
	}
	ui := state.terminalView()
	info, err := manager.Start(dir, 80, 24)
	if err != nil {
		state.err = err
		state.status = "Could not start a terminal in " + dir + ": " + err.Error()
		return e, nil
	}
	ui.focused = true
	ui.visible = true
	ui.mode = parseTerminalMode(state.options.TerminalMode)
	delete(ui.minimized, info.ID)
	state.err = nil
	state.status = fmt.Sprintf("Terminal %d started in %s.", info.ID, dir)
	return e, nil
}

// terminalDetachKey is the configured key that leaves the terminal focused.
func (e FileExplorer) terminalDetachKey() string {
	keys := e.state.options.Keys.Keys("explorer", "terminal_focus")
	if len(keys) > 0 {
		return keys[0]
	}
	return "ctrl+\\"
}

// terminalActionForKey resolves a key to a terminal action for the detached
// Explorer.
func (e FileExplorer) terminalActionForKey(value string) string {
	return e.matchTerminalAction(terminalKeyValue(value), true)
}

// terminalChordActionForKey resolves only modified keys while the shell owns
// the keyboard, so typing `M`, `T`, `D`, or `|` still reaches the shell.
func (e FileExplorer) terminalChordActionForKey(value string) string {
	value = terminalKeyValue(value)
	return e.matchTerminalAction(value, false)
}

// matchTerminalAction scans the configured action keys. Only chord keys match
// when plain is false.
func (e FileExplorer) matchTerminalAction(value string, plain bool) string {
	if !plain && !strings.HasPrefix(value, "ctrl+") && !strings.HasPrefix(value, "alt+") {
		return ""
	}
	for _, action := range []string{
		"terminal_focus", "terminal_minimize", "terminal_switch", "terminal_close", "terminal_split",
	} {
		for _, key := range e.state.options.Keys.Keys("explorer", action) {
			if terminalKeyValue(key) == value {
				return action
			}
		}
	}
	return ""
}

// terminalKeyValue folds Bubble Tea's ctrl+@ into the ctrl+` spelling users
// write in the config. Both describe the same key code.
func terminalKeyValue(value string) string {
	if value == "ctrl+@" {
		return "ctrl+`"
	}
	return value
}

// runTerminalAction runs a detached terminal action.
func (e FileExplorer) runTerminalAction(action string) (Screen, tea.Cmd) {
	switch action {
	case "terminal_focus":
		return e, e.focusActiveTerminal()
	case "terminal_minimize":
		return e.toggleTerminalMinimize()
	case "terminal_switch":
		return e.openTerminalSwitcher()
	case "terminal_close":
		return e.closeActiveTerminal()
	case "terminal_split":
		return e.cycleTerminalMode()
	}
	return e, nil
}

// focusActiveTerminal restores the active or a minimized session without
// starting a new shell.
func (e FileExplorer) focusActiveTerminal() tea.Cmd {
	state := e.state
	manager := state.options.Terminals
	if manager == nil {
		state.status = "Terminal sessions are not available."
		return nil
	}
	ui := state.terminalView()
	if id := manager.Active(); id != 0 {
		ui.focused = true
		ui.visible = true
		delete(ui.minimized, id)
		state.status = fmt.Sprintf("Terminal %d focused.", id)
		return nil
	}
	if id := e.firstMinimized(); id != 0 {
		return e.focusTerminalSession(id)
	}
	state.status = "No terminal session. Press t to start one."
	return nil
}

// reapTerminals removes sessions whose process exited, so a shell that quit
// never leaves a dead pane behind.
func (e FileExplorer) reapTerminals() {
	state := e.state
	manager := state.options.Terminals
	ui := state.term
	if manager == nil || ui == nil {
		return
	}
	exited := make([]terminal.Info, 0, 1)
	for _, info := range manager.List() {
		if info.Running {
			continue
		}
		exited = append(exited, info)
	}
	if len(exited) == 0 {
		return
	}
	wasFocused := ui.focused
	for _, info := range exited {
		_ = manager.Close(info.ID)
		delete(ui.minimized, info.ID)
	}
	active := manager.Active()
	ui.visible = active != 0 && !ui.minimized[active]
	ui.focused = wasFocused && active != 0
	latest := exited[len(exited)-1]
	status := fmt.Sprintf("Terminal %d exited.", latest.ID)
	if latest.ExitErr != nil {
		status = fmt.Sprintf("Terminal %d exited: %v.", latest.ID, latest.ExitErr)
	}
	state.status = status
}

// handleTerminalKey routes keys to the focused session or terminal modal. It
// reports false when the terminal does not own the keyboard.
func (e FileExplorer) handleTerminalKey(key tea.KeyMsg) (tea.Cmd, bool) {
	ui := e.state.term
	if ui == nil {
		return nil, false
	}
	if ui.switcher {
		return e.handleTerminalSwitcherKey(key), true
	}
	if ui.confirmClose {
		return e.handleTerminalCloseKey(key), true
	}
	if ui.focused {
		if terminalKeyValue(key.String()) == terminalKeyValue(e.terminalDetachKey()) {
			ui.focused = false
			e.state.status = "Terminal detached. Press " + e.terminalDetachKey() + " to focus it again."
			return nil, true
		}
		if action := e.terminalChordActionForKey(key.String()); action != "" {
			_, command := e.runTerminalAction(action)
			return command, true
		}
		e.forwardTerminalKey(key)
		return nil, true
	}
	return nil, false
}

// forwardTerminalKey encodes one Bubble Tea key for the active pty.
func (e FileExplorer) forwardTerminalKey(key tea.KeyMsg) {
	manager := e.state.options.Terminals
	id := manager.Active()
	if id == 0 {
		return
	}
	if key.Paste {
		manager.Paste(id, string(key.Runes))
		return
	}
	if key.Type == tea.KeyRunes {
		text := string(key.Runes)
		if text == "" {
			return
		}
		event := cvt.KeyPressEvent{Code: key.Runes[0], Text: text}
		if key.Alt {
			event.Mod |= cvt.ModAlt
		}
		manager.SendKey(id, event)
		return
	}
	event, ok := terminalKeyEvent(key)
	if !ok {
		return
	}
	manager.SendKey(id, event)
}

// terminalKeyEvent maps a special Bubble Tea key to a cvt key event.
func terminalKeyEvent(key tea.KeyMsg) (cvt.KeyPressEvent, bool) {
	var code rune
	switch key.Type {
	case tea.KeyUp:
		code = cvt.KeyUp
	case tea.KeyDown:
		code = cvt.KeyDown
	case tea.KeyRight:
		code = cvt.KeyRight
	case tea.KeyLeft:
		code = cvt.KeyLeft
	case tea.KeyInsert:
		code = cvt.KeyInsert
	case tea.KeyDelete:
		code = cvt.KeyDelete
	case tea.KeyHome:
		code = cvt.KeyHome
	case tea.KeyEnd:
		code = cvt.KeyEnd
	case tea.KeyPgUp:
		code = cvt.KeyPgUp
	case tea.KeyPgDown:
		code = cvt.KeyPgDown
	case tea.KeyShiftUp:
		return cvt.KeyPressEvent{Code: cvt.KeyUp, Mod: cvt.ModShift}, true
	case tea.KeyShiftDown:
		return cvt.KeyPressEvent{Code: cvt.KeyDown, Mod: cvt.ModShift}, true
	case tea.KeyShiftRight:
		return cvt.KeyPressEvent{Code: cvt.KeyRight, Mod: cvt.ModShift}, true
	case tea.KeyShiftLeft:
		return cvt.KeyPressEvent{Code: cvt.KeyLeft, Mod: cvt.ModShift}, true
	case tea.KeyShiftHome:
		return cvt.KeyPressEvent{Code: cvt.KeyHome, Mod: cvt.ModShift}, true
	case tea.KeyShiftEnd:
		return cvt.KeyPressEvent{Code: cvt.KeyEnd, Mod: cvt.ModShift}, true
	case tea.KeyCtrlUp:
		return cvt.KeyPressEvent{Code: cvt.KeyUp, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlDown:
		return cvt.KeyPressEvent{Code: cvt.KeyDown, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlRight:
		return cvt.KeyPressEvent{Code: cvt.KeyRight, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlLeft:
		return cvt.KeyPressEvent{Code: cvt.KeyLeft, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlHome:
		return cvt.KeyPressEvent{Code: cvt.KeyHome, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlEnd:
		return cvt.KeyPressEvent{Code: cvt.KeyEnd, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlPgUp:
		return cvt.KeyPressEvent{Code: cvt.KeyPgUp, Mod: cvt.ModCtrl}, true
	case tea.KeyCtrlPgDown:
		return cvt.KeyPressEvent{Code: cvt.KeyPgDown, Mod: cvt.ModCtrl}, true
	case tea.KeyF1:
		code = cvt.KeyF1
	case tea.KeyF2:
		code = cvt.KeyF2
	case tea.KeyF3:
		code = cvt.KeyF3
	case tea.KeyF4:
		code = cvt.KeyF4
	case tea.KeyF5:
		code = cvt.KeyF5
	case tea.KeyF6:
		code = cvt.KeyF6
	case tea.KeyF7:
		code = cvt.KeyF7
	case tea.KeyF8:
		code = cvt.KeyF8
	case tea.KeyF9:
		code = cvt.KeyF9
	case tea.KeyF10:
		code = cvt.KeyF10
	case tea.KeyF11:
		code = cvt.KeyF11
	case tea.KeyF12:
		code = cvt.KeyF12
	case tea.KeyShiftTab:
		return cvt.KeyPressEvent{Code: cvt.KeyTab, Mod: cvt.ModShift}, true
	case tea.KeySpace:
		code = cvt.KeySpace
	case tea.KeyEnter:
		code = cvt.KeyEnter
	case tea.KeyTab:
		code = cvt.KeyTab
	case tea.KeyBackspace:
		code = cvt.KeyBackspace
	case tea.KeyEsc:
		code = cvt.KeyEscape
	default:
		value := rune(key.Type)
		if value < 0 || (value > 31 && value != 127) {
			return cvt.KeyPressEvent{}, false
		}
		code = value
	}
	event := cvt.KeyPressEvent{Code: code}
	if key.Alt {
		event.Mod |= cvt.ModAlt
	}
	return event, true
}

// terminalSwitcherSessions lists sessions in stable ID order.
func (e FileExplorer) terminalSwitcherSessions() []terminal.Info {
	manager := e.state.options.Terminals
	if manager == nil {
		return nil
	}
	return manager.List()
}

// openTerminalSwitcher shows the session list.
func (e FileExplorer) openTerminalSwitcher() (Screen, tea.Cmd) {
	state := e.state
	if state.options.Terminals == nil {
		state.status = "Terminal sessions are not available."
		return e, nil
	}
	sessions := e.terminalSwitcherSessions()
	if len(sessions) == 0 {
		state.status = "No terminal sessions. Press t to start one."
		return e, nil
	}
	ui := state.terminalView()
	ui.switcher = true
	ui.switcherCursor = 0
	active := state.options.Terminals.Active()
	for index, info := range sessions {
		if info.ID == active {
			ui.switcherCursor = index
			break
		}
	}
	state.status = "Select a terminal session."
	return e, nil
}

// handleTerminalSwitcherKey handles the session list.
func (e FileExplorer) handleTerminalSwitcherKey(key tea.KeyMsg) tea.Cmd {
	state := e.state
	ui := state.term
	sessions := e.terminalSwitcherSessions()
	ui.switcherCursor = clampMouseIndex(ui.switcherCursor, len(sessions))
	switch key.String() {
	case "esc", "q", "T":
		ui.switcher = false
		state.status = "Terminal session list closed."
	case "j", "down":
		ui.switcherCursor = clampMouseIndex(ui.switcherCursor+1, len(sessions))
	case "k", "up":
		ui.switcherCursor = clampMouseIndex(ui.switcherCursor-1, len(sessions))
	case "g", "home":
		ui.switcherCursor = 0
	case "G", "end":
		ui.switcherCursor = maxInt(0, len(sessions)-1)
	case "enter":
		if ui.switcherCursor < len(sessions) {
			return e.focusTerminalSession(sessions[ui.switcherCursor].ID)
		}
	case "m":
		if ui.switcherCursor < len(sessions) {
			ui.switcher = false
			return e.minimizeTerminalSession(sessions[ui.switcherCursor].ID)
		}
	case "d", "D", "x":
		if ui.switcherCursor < len(sessions) {
			ui.switcher = false
			return e.requestCloseTerminal(sessions[ui.switcherCursor].ID)
		}
	}
	return nil
}

// focusTerminalSession restores and focuses one session.
func (e FileExplorer) focusTerminalSession(id int) tea.Cmd {
	state := e.state
	manager := state.options.Terminals
	if manager == nil || !manager.SetActive(id) {
		state.status = "That terminal session is gone."
		return nil
	}
	ui := state.terminalView()
	delete(ui.minimized, id)
	ui.switcher = false
	ui.focused = true
	ui.visible = true
	state.status = fmt.Sprintf("Terminal %d focused.", id)
	return nil
}

// toggleTerminalMinimize minimizes the active session, or restores it.
func (e FileExplorer) toggleTerminalMinimize() (Screen, tea.Cmd) {
	state := e.state
	manager := state.options.Terminals
	if manager == nil {
		state.status = "Terminal sessions are not available."
		return e, nil
	}
	ui := state.terminalView()
	id := manager.Active()
	if id == 0 {
		if session := e.firstMinimized(); session != 0 {
			return e, e.focusTerminalSession(session)
		}
		state.status = "No terminal session. Press t to start one."
		return e, nil
	}
	if ui.minimized[id] {
		return e, e.focusTerminalSession(id)
	}
	return e, e.minimizeTerminalSession(id)
}

// minimizeTerminalSession sends one session to the dock.
func (e FileExplorer) minimizeTerminalSession(id int) tea.Cmd {
	state := e.state
	manager := state.options.Terminals
	if manager == nil {
		return nil
	}
	ui := state.terminalView()
	ui.minimized[id] = true
	ui.visible = false
	ui.focused = false
	if next := e.nextVisibleSession(id); next != 0 {
		manager.SetActive(next)
		ui.visible = true
		state.status = fmt.Sprintf("Terminal %d minimized; terminal %d shown.", id, next)
		return nil
	}
	manager.SetActive(id)
	state.status = fmt.Sprintf("Terminal %d minimized. Press M to restore it.", id)
	return nil
}

// firstMinimized returns the ID of one minimized session, or zero.
func (e FileExplorer) firstMinimized() int {
	ui := e.state.term
	for _, info := range e.terminalSwitcherSessions() {
		if ui.minimized[info.ID] {
			return info.ID
		}
	}
	return 0
}

// nextVisibleSession picks another session that is not minimized.
func (e FileExplorer) nextVisibleSession(exclude int) int {
	ui := e.state.term
	for _, info := range e.terminalSwitcherSessions() {
		if info.ID != exclude && !ui.minimized[info.ID] {
			return info.ID
		}
	}
	return 0
}

// cycleTerminalMode moves the terminal between floating, bottom, and right.
func (e FileExplorer) cycleTerminalMode() (Screen, tea.Cmd) {
	state := e.state
	ui := state.terminalView()
	ui.mode = ui.mode.next()
	ui.visible = state.options.Terminals != nil && state.options.Terminals.Active() != 0
	state.status = fmt.Sprintf("Terminal docking: %s.", ui.mode)
	return e, nil
}

// requestCloseTerminal asks first when the process still runs.
func (e FileExplorer) requestCloseTerminal(id int) tea.Cmd {
	state := e.state
	manager := state.options.Terminals
	if manager == nil {
		return nil
	}
	ui := state.terminalView()
	if manager.Running(id) {
		ui.confirmClose = true
		ui.closeTarget = id
		state.status = fmt.Sprintf("Close terminal %d? Its process is still running. Press y to close, n to keep it.", id)
		return nil
	}
	return e.closeTerminalSession(id)
}

// closeActiveTerminal closes the foreground session.
func (e FileExplorer) closeActiveTerminal() (Screen, tea.Cmd) {
	state := e.state
	manager := state.options.Terminals
	if manager == nil || manager.Active() == 0 {
		state.status = "No terminal session to close."
		return e, nil
	}
	return e, e.requestCloseTerminal(manager.Active())
}

// closeTerminalSession drops one session and repairs the view state.
func (e FileExplorer) closeTerminalSession(id int) tea.Cmd {
	state := e.state
	manager := state.options.Terminals
	ui := state.terminalView()
	if err := manager.Close(id); err != nil {
		state.err = err
		state.status = fmt.Sprintf("Could not close terminal %d: %v", id, err)
		return nil
	}
	delete(ui.minimized, id)
	ui.confirmClose = false
	ui.closeTarget = 0
	active := manager.Active()
	if active == 0 {
		ui.visible = false
		ui.focused = false
		ui.switcher = false
		state.status = fmt.Sprintf("Terminal %d closed.", id)
		return nil
	}
	ui.visible = !ui.minimized[active]
	state.status = fmt.Sprintf("Terminal %d closed; terminal %d is active.", id, active)
	return nil
}

// handleTerminalCloseKey confirms or cancels closing a running session.
func (e FileExplorer) handleTerminalCloseKey(key tea.KeyMsg) tea.Cmd {
	state := e.state
	ui := state.term
	switch key.String() {
	case "y", "Y", "enter":
		target := ui.closeTarget
		ui.confirmClose = false
		ui.closeTarget = 0
		return e.closeTerminalSession(target)
	case "n", "N", "esc", "q":
		ui.confirmClose = false
		ui.closeTarget = 0
		state.status = "Close cancelled; the terminal keeps running."
	}
	return nil
}

// renderTerminalBox draws the active session in the layout its mode requests.
func (e FileExplorer) renderTerminalOverlay(styles theme.Styles, base string, width, height int) string {
	ui := e.state.term
	if ui == nil {
		return base
	}
	boxWidth, boxHeight := terminalBoxSize(terminalFloating, width, height)
	box := e.renderTerminalFrame(styles, boxWidth, boxHeight)
	if box == "" {
		return base
	}
	left, top := terminalBoxOrigin(terminalFloating, width, height, boxWidth, boxHeight)
	ui.layout.rect = overlay.PlaceBounds(box, width, height, left, top)
	return overlay.Place(base, box, width, height, left, top)
}

// renderTerminalFrame draws the active session at an exact outer size. It
// returns an empty string when there is no live session.
func (e FileExplorer) renderTerminalFrame(styles theme.Styles, boxWidth, boxHeight int) string {
	state := e.state
	manager := state.options.Terminals
	ui := state.term
	if manager == nil || ui == nil {
		return ""
	}
	id := manager.Active()
	if id == 0 {
		return ""
	}
	info, ok := manager.Get(id)
	if !ok {
		ui.visible = false
		ui.focused = false
		return ""
	}
	innerWidth := maxInt(1, boxWidth-6)
	innerHeight := maxInt(1, boxHeight-4)
	manager.EnsureSize(id, innerWidth, innerHeight)

	rendered, _ := manager.Render(id)
	title := fmt.Sprintf("#%d %s · %s", info.ID, terminalShellName(info.Command), info.Dir)
	title = ansi.Truncate(title, innerWidth, "…")
	hint := e.terminalHint(info)

	body := terminalBody(rendered, innerWidth, innerHeight)
	content := []string{styles.Title.Render(title)}
	content = append(content, strings.Split(body, "\n")...)
	content = append(content, styles.Muted.Render(hint))
	box := terminalBox(styles, e.terminalBorderColor(styles), content, innerWidth)
	ui.layout.cols = innerWidth
	ui.layout.rows = innerHeight
	return box
}

// joinTerminalSplit puts a docked panel beside or below the listing and records
// its click rectangle. The base already uses the reduced listing size.
func (e FileExplorer) joinTerminalSplit(styles theme.Styles, base string, listWidth, listHeight, panelWidth, panelHeight int) string {
	ui := e.state.term
	panel := e.renderTerminalFrame(styles, panelWidth, panelHeight)
	if panel == "" {
		return base
	}
	panelLines := strings.Split(panel, "\n")
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < listHeight {
		baseLines = append(baseLines, "")
	}
	baseLines = baseLines[:listHeight]

	if ui.mode == terminalRight {
		for index := 0; index < listHeight; index++ {
			panelLine := ""
			if index < len(panelLines) {
				panelLine = panelLines[index]
			}
			baseLines[index] = padTerminalLine(ansi.Truncate(baseLines[index], listWidth, ""), listWidth) +
				padTerminalLine(panelLine, panelWidth)
		}
		ui.layout.rect = overlay.Rect{
			Left: listWidth, Top: 0, Right: listWidth + panelWidth, Bottom: listHeight,
		}
		return strings.Join(baseLines, "\n")
	}

	for index := 0; index < panelHeight; index++ {
		panelLine := ""
		if index < len(panelLines) {
			panelLine = panelLines[index]
		}
		baseLines = append(baseLines, padTerminalLine(ansi.Truncate(panelLine, listWidth, ""), listWidth))
	}
	ui.layout.rect = overlay.Rect{
		Left: 0, Top: listHeight, Right: listWidth, Bottom: listHeight + panelHeight,
	}
	return strings.Join(baseLines, "\n")
}

// terminalBorderColor dims the frame while the terminal is detached.
func (e FileExplorer) terminalBorderColor(styles theme.Styles) lipgloss.TerminalColor {
	if e.state.term.focused {
		return styles.Palette.Accent
	}
	return styles.Palette.Border
}

// terminalBox pads every content row to the interior width and frames it. The
// explicit padding keeps the border aligned and stops lipgloss from word
// wrapping paths that fill the row.
func terminalBox(styles theme.Styles, border lipgloss.TerminalColor, lines []string, width int) string {
	padded := make([]string, len(lines))
	for index, line := range lines {
		padded[index] = padTerminalLine(ansi.Truncate(line, width, "…"), width)
	}
	popup := styles.Popup
	if border != nil {
		popup = popup.BorderForeground(border)
	}
	return popup.Render(strings.Join(padded, "\n"))
}

// terminalHint describes the keys that work without being sent to the shell.
func (e FileExplorer) terminalHint(info terminal.Info) string {
	detach := e.terminalDetachKey()
	if e.state.term.focused {
		hint := detach + " detach"
		if chords := e.terminalMinimizeHint(true); chords != "" {
			hint += "  " + chords + " minimize"
		}
		return hint
	}
	minimize := e.terminalMinimizeHint(false)
	if !info.Running {
		return "Process exited. " + minimize + " minimize  D close  T sessions"
	}
	return detach + " focus  " + minimize + " minimize  | dock  D close  T sessions"
}

// terminalMinimizeHint lists the configured minimize keys for the hint line.
// chordOnly keeps the ctrl/alt chords that still work while the shell owns the
// keyboard; plain letters go to the shell.
func (e FileExplorer) terminalMinimizeHint(chordOnly bool) string {
	keys := e.state.options.Keys.Keys("explorer", "terminal_minimize")
	shown := make([]string, 0, len(keys))
	for _, key := range keys {
		if chordOnly && !strings.HasPrefix(key, "ctrl+") && !strings.HasPrefix(key, "alt+") {
			continue
		}
		shown = append(shown, keymap.DisplayKey(key))
	}
	return strings.Join(shown, "/")
}

// terminalBoxSize returns the outer size of the terminal frame.
func terminalBoxSize(mode terminalMode, width, height int) (int, int) {
	width = maxInt(20, width)
	height = maxInt(6, height)
	switch mode {
	case terminalBottom:
		return width, clampInt(height/2, 8, maxInt(8, height-2))
	case terminalRight:
		return clampInt(width/2, 40, width), height
	default:
		return clampInt(width-8, 40, 100), clampInt(height-6, 10, 24)
	}
}

// terminalBoxOrigin returns the top-left corner of the frame.
func terminalBoxOrigin(mode terminalMode, width, height, boxWidth, boxHeight int) (int, int) {
	switch mode {
	case terminalBottom:
		return 0, maxInt(0, height-boxHeight)
	case terminalRight:
		return maxInt(0, width-boxWidth), 0
	default:
		return maxInt(0, (width-boxWidth)/2), maxInt(0, (height-boxHeight)/2)
	}
}

// terminalBody fits the emulator screen into the frame interior.
func terminalBody(rendered string, width, height int) string {
	lines := strings.Split(rendered, "\n")
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	for index := range lines {
		lines[index] = padTerminalLine(ansi.Truncate(lines[index], width, ""), width)
	}
	return strings.Join(lines, "\n")
}

// padTerminalLine fills one ANSI line to the requested visible width. Byte
// length is not display width, so colored emulator rows would otherwise leave
// the frame border ragged.
func padTerminalLine(text string, width int) string {
	if pad := width - ansi.StringWidth(text); pad > 0 {
		return text + strings.Repeat(" ", pad)
	}
	return text
}

// terminalShellName shortens the shell command for the frame title.
func terminalShellName(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "shell"
	}
	name := filepath.Base(fields[0])
	if name == "" {
		return "shell"
	}
	return name
}

// renderTerminalDock draws minimized sessions on the footer row.
func (e FileExplorer) renderTerminalDock(styles theme.Styles, width int) string {
	state := e.state
	ui := state.term
	if ui == nil || state.options.Terminals == nil {
		return ""
	}
	sessions := e.terminalSwitcherSessions()
	if len(sessions) == 0 || len(ui.minimized) == 0 {
		return ""
	}
	prefix := "Terminals: "
	line := styles.Muted.Render(prefix)
	column := len(prefix)
	chips := make([]terminalChip, 0, len(ui.minimized))
	for _, info := range sessions {
		if !ui.minimized[info.ID] {
			continue
		}
		label := fmt.Sprintf("[%d %s]", info.ID, terminalShellName(info.Command))
		if !info.Running {
			label = fmt.Sprintf("[%d %s ✕]", info.ID, terminalShellName(info.Command))
		}
		chip := terminalChip{id: info.ID, start: column, end: column + len(label)}
		chips = append(chips, chip)
		line += styles.Accent.Render(label) + " "
		column += len(label) + 1
	}
	line += styles.Muted.Render("T sessions  M restore")
	ui.layout.chips = chips
	return ansi.Truncate(line, width, "…")
}

// handleTerminalMouse clicks and wheels for terminal surfaces.
func (e FileExplorer) handleTerminalMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd, bool) {
	state := e.state
	ui := state.term
	manager := state.options.Terminals
	if ui == nil || manager == nil {
		return e, nil, false
	}
	if ui.switcher {
		box := e.renderTerminalSwitcher(styles, width, height)
		if event.Wheel != 0 {
			sessions := e.terminalSwitcherSessions()
			ui.switcherCursor = clampMouseIndex(ui.switcherCursor+event.Wheel, len(sessions))
			return e, nil, true
		}
		if event.Button == MouseButtonLeft {
			if mouseOutside(box, width, height, event) {
				ui.switcher = false
				state.status = "Terminal session list closed."
				return e, nil, true
			}
			if index, ok := terminalSwitcherHit(box, width, height, event); ok {
				sessions := e.terminalSwitcherSessions()
				if index < len(sessions) {
					return e, e.focusTerminalSession(sessions[index].ID), true
				}
			}
		}
		return e, nil, true
	}
	if ui.confirmClose {
		if event.Wheel == 0 && event.Button == MouseButtonLeft &&
			mouseOutside(e.renderTerminalClose(styles, width, height), width, height, event) {
			ui.confirmClose = false
			ui.closeTarget = 0
			state.status = "Close cancelled; the terminal keeps running."
		}
		return e, nil, true
	}
	if ui.visible && ui.layout.rect != (overlay.Rect{}) && ui.layout.rect.Contains(event.X, event.Y) {
		if !ui.focused {
			ui.focused = true
			state.status = "Terminal focused."
		}
		return e, nil, true
	}
	if ui.focused {
		if event.Wheel == 0 && event.Button == MouseButtonLeft && ui.layout.rect != (overlay.Rect{}) {
			ui.focused = false
			state.status = "Terminal detached. Press " + e.terminalDetachKey() + " to focus it again."
			return e, nil, true
		}
		return e, nil, false
	}
	if event.Wheel == 0 && event.Button == MouseButtonLeft {
		for _, chip := range ui.layout.chips {
			if event.Y == ui.layout.dockRow && event.X >= chip.start && event.X < chip.end {
				return e, e.focusTerminalSession(chip.id), true
			}
		}
	}
	if event.Wheel != 0 && event.Y == ui.layout.dockRow {
		if session := e.firstMinimized(); session != 0 {
			return e, e.focusTerminalSession(session), true
		}
	}
	return e, nil, false
}

// renderTerminalSwitcher draws the session list and caches its box.
func (e FileExplorer) renderTerminalSwitcher(styles theme.Styles, width, height int) string {
	ui := e.state.term
	sessions := e.terminalSwitcherSessions()
	boxWidth := clampInt(width-8, 40, 90)
	textWidth := maxInt(20, boxWidth-6)
	lines := []string{
		styles.Title.Render("Terminal sessions"),
		styles.Muted.Render("enter focus  m minimize  d close  esc close"),
		"",
	}
	for index, info := range sessions {
		marker := "  "
		style := styles.Body
		if index == ui.switcherCursor {
			marker = styles.Accent.Render("> ")
			style = styles.Accent
		}
		state := "running"
		if !info.Running {
			state = "exited"
		}
		label := fmt.Sprintf("%d  %s  %s  %s", info.ID, terminalShellName(info.Command), state, info.Dir)
		if info.LastOutput != "" && info.LastOutput != info.Dir {
			label += " · " + info.LastOutput
		}
		lines = append(lines, marker+style.Render(ansi.Truncate(label, textWidth, "…")))
	}
	box := terminalBox(styles, styles.Palette.Accent, lines, textWidth)
	ui.switcherBox = box
	return box
}

// renderTerminalClose draws the running-process confirmation.
func (e FileExplorer) renderTerminalClose(styles theme.Styles, width, height int) string {
	ui := e.state.term
	boxWidth := clampInt(width-10, 36, 70)
	textWidth := maxInt(20, boxWidth-6)
	lines := []string{
		styles.Title.Render("Close terminal?"),
		"",
		styles.Body.Render(ansi.Truncate(fmt.Sprintf(
			"Terminal %d still has a running process. Closing it ends the shell.", ui.closeTarget), textWidth, "…")),
		"",
		styles.Muted.Render("y / enter close    n / esc keep it"),
	}
	return terminalBox(styles, styles.Palette.Accent, lines, textWidth)
}

// terminalSwitcherHit maps a popup row to a session index.
func terminalSwitcherHit(box string, width, height int, event MouseEvent) (int, bool) {
	bounds := overlay.Bounds(box, width, height)
	if event.Y < bounds.Top || event.Y >= bounds.Bottom {
		return 0, false
	}
	// The first three content rows are the title, the hint, and a blank row;
	// the popup adds one border row.
	index := event.Y - bounds.Top - 4
	if index < 0 {
		return 0, false
	}
	return index, true
}
