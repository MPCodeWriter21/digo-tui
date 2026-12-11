package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/fileops"
)

func pressRune(t *testing.T, screen Screen, value rune) Screen {
	t.Helper()
	next, _ := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{value}})
	return next
}

func pressExplorerKey(t *testing.T, screen Screen, key string) Screen {
	t.Helper()
	next, _ := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return next
}

func TestExplorerSingleRenameAndCreate(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "a")
	screen := NewExplorer(ExplorerOptions{Root: root})

	screen = pressRune(t, screen, 'R')
	finder := screen.(FileExplorer)
	if finder.state.search.prompt != promptRename {
		t.Fatal("R did not open the rename prompt")
	}
	finder.state.search.input = "renamed.txt"
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if _, err := os.Stat(filepath.Join(root, "renamed.txt")); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("old name still exists: %v", err)
	}

	screen = pressRune(t, screen, 'N')
	finder = screen.(FileExplorer)
	finder.state.search.input = "docs"
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	info, err := os.Stat(filepath.Join(root, "docs"))
	if err != nil || !info.IsDir() {
		t.Fatalf("new folder = %v, %v", info, err)
	}

	screen = pressRune(t, screen, 'F')
	finder = screen.(FileExplorer)
	finder.state.search.input = "notes.md"
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if info, err := os.Stat(filepath.Join(root, "notes.md")); err != nil || info.Size() != 0 {
		t.Fatalf("new file = %v, %v", info, err)
	}

	screen = pressRune(t, screen, 'N')
	finder = screen.(FileExplorer)
	finder.state.search.input = "docs"
	_, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(finder.state.search.notice, "already exists") {
		t.Fatalf("collision notice = %q", finder.state.search.notice)
	}
}

func TestExplorerRangeSelectionAndInvert(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		writeExplorerFile(t, filepath.Join(root, name), name)
	}
	screen := NewExplorer(ExplorerOptions{Root: root})

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyShiftDown})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyShiftDown})
	finder := screen.(FileExplorer)
	if len(finder.state.selected) != 3 {
		t.Fatalf("range selected %d, want 3", len(finder.state.selected))
	}

	screen = pressExplorerKey(t, screen, "I")
	finder = screen.(FileExplorer)
	if len(finder.state.selected) != 1 {
		t.Fatalf("invert selected %d, want 1", len(finder.state.selected))
	}
	if _, ok := finder.state.selected[filepath.Join(root, "d.txt")]; !ok {
		t.Fatalf("invert kept the wrong entry: %+v", finder.state.selected)
	}
}

func TestExplorerHistoryAndHome(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "one"), 0o755); err != nil {
		t.Fatal(err)
	}
	screen := NewExplorer(ExplorerOptions{Root: root})
	finder := screen.(FileExplorer)
	finder.state.focusEntry(filepath.Join(root, "one"))
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})

	finder = screen.(FileExplorer)
	if !samePath(finder.state.cwd, filepath.Join(root, "one")) {
		t.Fatalf("cwd = %s", finder.state.cwd)
	}
	screen = pressExplorerKey(t, screen, "[")
	finder = screen.(FileExplorer)
	if !samePath(finder.state.cwd, root) {
		t.Fatalf("back cwd = %s", finder.state.cwd)
	}
	screen = pressExplorerKey(t, screen, "]")
	finder = screen.(FileExplorer)
	if !samePath(finder.state.cwd, filepath.Join(root, "one")) {
		t.Fatalf("forward cwd = %s", finder.state.cwd)
	}
}

func TestExplorerPasteCopyAndCut(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "alpha")
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	screen := NewExplorer(ExplorerOptions{Root: root})
	finder := screen.(FileExplorer)
	finder.state.focusEntry(filepath.Join(root, "a.txt"))

	screen = pressRune(t, screen, 'C')
	finder = screen.(FileExplorer)
	if len(finder.state.clipboard.paths) != 1 || finder.state.clipboard.cut {
		t.Fatalf("clipboard = %+v", finder.state.clipboard)
	}

	finder.state.navigate(filepath.Join(root, "sub"), "")
	screen = screen.(FileExplorer)
	screen = pressRune(t, screen, 'P')
	finder = screen.(FileExplorer)
	if finder.state.pasteBox == nil {
		t.Fatal("P did not open the paste dialog")
	}
	if finder.state.pasteBox.conflicts() != 0 {
		t.Fatalf("conflicts = %d", finder.state.pasteBox.conflicts())
	}
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	finder = screen.(FileExplorer)
	if !finder.state.pasting {
		t.Fatal("paste did not start")
	}
	if command == nil {
		t.Fatal("paste returned no command")
	}
	screen, _ = screen.Update(command())
	finder = screen.(FileExplorer)
	if data, err := os.ReadFile(filepath.Join(root, "sub", "a.txt")); err != nil || string(data) != "alpha" {
		t.Fatalf("copied file = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err != nil {
		t.Fatalf("copy removed the source: %v", err)
	}

	if err := os.Remove(filepath.Join(root, "sub", "a.txt")); err != nil {
		t.Fatal(err)
	}
	finder.state.navigate(root, "")
	screen = screen.(FileExplorer)
	finder = screen.(FileExplorer)
	finder.state.focusEntry(filepath.Join(root, "a.txt"))
	screen = pressRune(t, screen, 'X')
	finder = screen.(FileExplorer)
	if !finder.state.clipboard.cut {
		t.Fatal("X did not mark the clipboard as a cut")
	}
	finder.state.navigate(filepath.Join(root, "sub"), "")
	screen = screen.(FileExplorer)
	screen = pressRune(t, screen, 'P')
	screen, command = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if command == nil {
		t.Fatal("cut returned no command")
	}
	_, _ = screen.Update(command())
	if _, err := os.Stat(filepath.Join(root, "sub", "a.txt")); err != nil {
		t.Fatalf("cut paste failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("cut left the source behind: %v", err)
	}
}

func TestPasteDialogCollisionPolicies(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	writeExplorerFile(t, source, "new")
	target := filepath.Join(root, "target")
	writeExplorerFile(t, filepath.Join(target, "a.txt"), "old")

	dialog := newPasteDialog(target, clipboardState{paths: []string{source}})
	if dialog.conflicts() != 1 {
		t.Fatalf("abort conflicts = %d", dialog.conflicts())
	}
	if action := dialog.apply(); action != pasteActionNone {
		t.Fatalf("abort action = %v", action)
	}

	dialog.cyclePolicy()
	if dialog.policy != pasteSkip || dialog.ready() != 0 {
		t.Fatalf("skip policy = %v, ready = %d", dialog.policy, dialog.ready())
	}
	dialog.cyclePolicy()
	if dialog.policy != pasteSuffix {
		t.Fatalf("policy = %v", dialog.policy)
	}
	if dialog.items[0].Destination != fileops.Unique(filepath.Join(target, "a.txt")) {
		t.Fatalf("suffix destination = %s", dialog.items[0].Destination)
	}

	dialog.cyclePolicy()
	if dialog.policy != pasteOverwrite {
		t.Fatalf("policy = %v", dialog.policy)
	}
	if action := dialog.apply(); action != pasteActionNone || !dialog.confirmOverwrite {
		t.Fatalf("first overwrite action = %v, confirm = %v", action, dialog.confirmOverwrite)
	}
}

func TestPasteDialogRefusesSelfPaste(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "sub")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	dialog := newPasteDialog(source, clipboardState{paths: []string{source}})
	if dialog.conflicts() == 0 {
		t.Fatalf("self paste was accepted: %+v", dialog.items)
	}
}

func TestEditorCommandUsesVisualThenEditor(t *testing.T) {
	t.Setenv("VISUAL", "nvim -f")
	t.Setenv("EDITOR", "vi")
	name, arguments, ok := editorCommand()
	if !ok || name != "nvim" || len(arguments) != 1 || arguments[0] != "-f" {
		t.Fatalf("editor = %q %v %v", name, arguments, ok)
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "nano")
	name, arguments, ok = editorCommand()
	if !ok || name != "nano" || len(arguments) != 0 {
		t.Fatalf("editor = %q %v %v", name, arguments, ok)
	}
}

func TestReplacePathKeepsOldUntilCopyFinishes(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.txt")
	writeExplorerFile(t, source, "new")
	target := filepath.Join(root, "target.txt")
	writeExplorerFile(t, target, "old")

	if err := replacePath(source, target, false); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "new" {
		t.Fatalf("target = %q, %v", data, err)
	}
	if data, err := os.ReadFile(source); err != nil || string(data) != "new" {
		t.Fatalf("copy replace removed the source: %q, %v", data, err)
	}

	if err := replacePath(source, target, true); err != nil {
		t.Fatalf("cut replace: %v", err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "new" {
		t.Fatalf("target after cut = %q, %v", data, err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("cut replace left the source: %v", err)
	}
}
