package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/icons"
	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

func TestTempScanFlowAndDelete(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "draft.tmp"), "temp")
	writeExplorerFile(t, filepath.Join(root, "empty.txt"), "")
	writeExplorerFile(t, filepath.Join(root, "keep.txt"), "keep")
	if err := os.Mkdir(filepath.Join(root, "empty-dir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	screen := NewTemp(TempOptions{Root: root, UseBuiltinPatterns: true, Workers: 2})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	for steps := 0; steps < 400 && command != nil; steps++ {
		screen, command = screen.Update(command())
	}

	view := screen.View(testStyles(), 100, 24)
	for _, want := range []string{"Temp files", "Temp and backup files", "draft.tmp", "Empty files", "empty.txt", "Empty directories", "empty-dir/"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "keep.txt") {
		t.Fatalf("kept file was listed:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if !screen.(TempFinder).CapturesTextInput() {
		t.Fatal("open delete dialog did not capture text input")
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	for _, letter := range "delete" {
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{letter}})
	}
	screen, command = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("confirmed deletion returned no command")
	}
	screen, _ = screen.Update(command())

	if _, err := os.Stat(filepath.Join(root, "draft.tmp")); !os.IsNotExist(err) {
		t.Fatalf("temp file still exists: %v", err)
	}
	view = screen.View(testStyles(), 100, 24)
	if !strings.Contains(view, "Permanently deleted 1 item") {
		t.Fatalf("delete result missing:\n%s", view)
	}
	if strings.Contains(view, "draft.tmp") {
		t.Fatalf("deleted item is still listed:\n%s", view)
	}
}

func TestTempEmptyView(t *testing.T) {
	screen := NewTemp(TempOptions{Root: t.TempDir(), UseBuiltinPatterns: true})
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "Press enter or s to scan") {
		t.Fatalf("idle instructions missing:\n%s", view)
	}
	if !strings.Contains(view, "Patterns: built-in") {
		t.Fatalf("default pattern mode missing:\n%s", view)
	}
}

func TestTempNerdFontsAndKindLabel(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	screen := NewTemp(TempOptions{Root: root, UseBuiltinPatterns: true, NerdFonts: true})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	for steps := 0; steps < 400 && command != nil; steps++ {
		screen, command = screen.Update(command())
	}

	view := screen.View(testStyles(), 100, 24)
	if !strings.Contains(view, icons.For("node_modules", true, special.NodeModules)) {
		t.Fatalf("modules icon missing:\n%s", view)
	}
	if !strings.Contains(view, "modules") {
		t.Fatalf("modules label missing:\n%s", view)
	}
}
