package screens

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// clipboardState holds the in-app copy or cut buffer.
type clipboardState struct {
	paths []string
	cut   bool
}

// editorDoneEvent reports that an external editor exited.
type editorDoneEvent struct {
	owner ID
	path  string
	err   error
}

func (s *explorerState) extendSelection(delta int) {
	if len(s.entries) == 0 {
		return
	}
	if s.anchor < 0 || s.anchor >= len(s.entries) {
		s.anchor = s.cursor
	}
	s.move(delta)
	s.selectRange(s.anchor, s.cursor)
}

func (s *explorerState) selectTo(index int) {
	if len(s.entries) == 0 {
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= len(s.entries) {
		index = len(s.entries) - 1
	}
	if s.anchor < 0 || s.anchor >= len(s.entries) {
		s.anchor = s.cursor
	}
	s.cursor = index
	s.selectRange(s.anchor, s.cursor)
}

func (s *explorerState) selectRange(left, right int) {
	if left > right {
		left, right = right, left
	}
	for index := left; index <= right; index++ {
		s.selected[s.entries[index].Path] = struct{}{}
	}
}

func (s *explorerState) invertSelection() {
	if len(s.entries) == 0 {
		s.status = "Nothing to select."
		return
	}
	added := 0
	for _, entry := range s.entries {
		if _, ok := s.selected[entry.Path]; ok {
			delete(s.selected, entry.Path)
			continue
		}
		s.selected[entry.Path] = struct{}{}
		added++
	}
	s.status = fmt.Sprintf("Inverted the selection: %d selected.", len(s.selected))
}

func (s *explorerState) pushHistory(dir string) {
	if dir == "" {
		return
	}
	if s.historyPos >= 0 && s.historyPos < len(s.history) && samePath(s.history[s.historyPos], dir) {
		return
	}
	if s.historyPos+1 < len(s.history) {
		s.history = s.history[:s.historyPos+1]
	}
	s.history = append(s.history, dir)
	s.historyPos = len(s.history) - 1
}

func (e FileExplorer) navigateHistory(delta int) (Screen, tea.Cmd) {
	state := e.state
	next := state.historyPos + delta
	if next < 0 || next >= len(state.history) {
		if delta < 0 {
			state.status = "No previous directory."
		} else {
			state.status = "No next directory."
		}
		return e, nil
	}
	target := state.history[next]
	previous := state.cwd
	state.historyPos = next
	return e, state.openDirectory(target, previous, false)
}

func (e FileExplorer) openEditor() (Screen, tea.Cmd) {
	state := e.state
	entry, ok := state.current()
	if !ok {
		state.status = "Nothing to edit."
		return e, nil
	}
	if entry.IsDir {
		state.status = "Only files can be edited."
		return e, nil
	}
	name, arguments, ok := editorCommand()
	if !ok {
		state.status = "Set $VISUAL or $EDITOR to choose an editor."
		return e, nil
	}
	command := exec.Command(name, append(arguments, entry.Path)...)
	path := entry.Path
	state.status = "Editing " + entry.Name + "..."
	return e, tea.ExecProcess(command, func(err error) tea.Msg {
		return editorDoneEvent{owner: Explorer, path: path, err: err}
	})
}

func editorCommand() (string, []string, bool) {
	for _, variable := range []string{"VISUAL", "EDITOR"} {
		fields := strings.Fields(os.Getenv(variable))
		if len(fields) > 0 {
			return fields[0], fields[1:], true
		}
	}
	if runtime.GOOS == "windows" {
		return "notepad", nil, true
	}
	if _, err := exec.LookPath("vi"); err == nil {
		return "vi", nil, true
	}
	return "", nil, false
}

func editorStatus(event editorDoneEvent) string {
	name := event.path
	if event.err != nil {
		return fmt.Sprintf("Editor failed for %s: %v", name, event.err)
	}
	return "Closed the editor for " + name + "."
}

func (s *explorerState) clipboardTargets() []string {
	paths := s.selectedPaths()
	if len(paths) > 0 {
		return paths
	}
	if entry, ok := s.current(); ok {
		return []string{entry.Path}
	}
	return nil
}

func (e FileExplorer) storeClipboard(cut bool) (Screen, tea.Cmd) {
	state := e.state
	paths := state.clipboardTargets()
	if len(paths) == 0 {
		state.status = "Nothing to copy."
		return e, nil
	}
	state.clipboard = clipboardState{paths: paths, cut: cut}
	verb := "Copied"
	if cut {
		verb = "Cut"
	}
	state.status = fmt.Sprintf("%s %d %s. Press P to paste.", verb, len(paths), plural(len(paths), "entry", "entries"))
	return e, nil
}

func (e FileExplorer) openPasteDialog() (Screen, tea.Cmd) {
	state := e.state
	if len(state.clipboard.paths) == 0 {
		state.status = "The clipboard is empty. Use C or X first."
		return e, nil
	}
	state.pasteBox = newPasteDialog(state.cwd, state.clipboard)
	return e, nil
}

func (s *explorerState) finishPaste(event pasteDoneEvent) tea.Cmd {
	s.pasting = false
	s.selected = make(map[string]struct{})
	if event.cut {
		if len(event.failed) == 0 {
			s.clipboard = clipboardState{}
		} else {
			s.clipboard = clipboardState{paths: append([]string(nil), event.failed...), cut: true}
		}
	}
	verb := "Copied"
	if event.cut {
		verb = "Moved"
	}
	switch {
	case len(event.failed) == 0:
		s.err = nil
		s.status = fmt.Sprintf("%s %d %s.", verb, len(event.done), plural(len(event.done), "entry", "entries"))
	case len(event.done) == 0:
		s.err = event.errs[0]
		s.status = fmt.Sprintf("Could not paste %s: %v", filepath.Base(event.failed[0]), event.errs[0])
	default:
		s.err = event.errs[0]
		s.status = fmt.Sprintf("%s %d entries; %d failed. First error: %v",
			verb, len(event.done), len(event.failed), event.errs[0])
	}
	return s.refresh()
}

func (e FileExplorer) openInfo() (Screen, tea.Cmd) {
	state := e.state
	entry, ok := state.current()
	if !ok {
		state.status = "Nothing to inspect."
		return e, nil
	}
	panel, command := newInfoPanel(Explorer, entry.Path)
	state.info = panel
	return e, command
}
