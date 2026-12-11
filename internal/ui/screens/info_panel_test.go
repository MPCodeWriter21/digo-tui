package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/info"
)

func TestExplorerInfoPanelOpensAndCloses(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "note.txt")
	writeExplorerFile(t, path, "abc")
	screen := NewExplorer(ExplorerOptions{Root: root})
	finder := screen.(FileExplorer)
	finder.state.focusEntry(path)

	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	finder = screen.(FileExplorer)
	if finder.state.info == nil {
		t.Fatal("i did not open the info panel")
	}
	if command == nil {
		t.Fatal("info panel did not start a probe")
	}
	screen, _ = screen.Update(command())
	view := screen.View(testStyles(), 120, 40)
	for _, want := range []string{"File info", "note.txt", "MIME", "Checksum"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}

	screen, command = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	finder = screen.(FileExplorer)
	if !finder.state.info.hashing {
		t.Fatal("h did not start the hash")
	}
	if command == nil {
		t.Fatal("hash command missing")
	}
	screen, _ = screen.Update(command())
	view = screen.View(testStyles(), 120, 40)
	if !strings.Contains(view, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
		t.Fatalf("hash missing:\n%s", view)
	}

	screen = pressRune(t, screen, 'i')
	finder = screen.(FileExplorer)
	if finder.state.info != nil {
		t.Fatal("i did not close the info panel")
	}
}

func TestInfoPanelDiscardsStaleProbe(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "a.txt")
	writeExplorerFile(t, first, "a")
	panel, _ := newInfoPanel(Explorer, first)
	panel.applyProbe(infoProbeEvent{owner: Explorer, run: panel.run - 1, path: first, content: info.Content{MIME: "stale"}})
	if panel.content.MIME != "" {
		t.Fatalf("stale probe was applied: %+v", panel.content)
	}
	panel.applyProbe(infoProbeEvent{owner: Explorer, run: panel.run, path: first, content: info.Content{MIME: "text/plain"}})
	if panel.content.MIME != "text/plain" {
		t.Fatalf("current probe missing: %+v", panel.content)
	}
}

func TestInfoPanelHashSkipsDirectories(t *testing.T) {
	root := t.TempDir()
	panel, _ := newInfoPanel(Explorer, root)
	if _, ok := panel.startHash(); ok {
		t.Fatal("hash started for a directory")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("root vanished: %v", err)
	}
}
