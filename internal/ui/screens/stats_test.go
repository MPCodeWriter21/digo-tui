package screens

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestStatsScanFlow(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.go"), strings.Repeat("x", 100))
	writeExplorerFile(t, filepath.Join(root, "nested", "b.deep"), "yy")
	writeExplorerFile(t, filepath.Join(root, "c.txt"), strings.Repeat("z", 200))

	screen := NewStats(StatsOptions{Root: root, Tree: true, Workers: 2})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	for steps := 0; steps < 400 && command != nil; steps++ {
		screen, command = screen.Update(command())
	}

	view := screen.View(testStyles(), 100, 24)
	for _, want := range []string{"Statistics", "whole tree", "TYPE", "go", "deep", "txt", "66.2%"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}

	// Direct scope drops the nested file and rescans.
	screen, command = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	for steps := 0; steps < 400 && command != nil; steps++ {
		screen, command = screen.Update(command())
	}
	view = screen.View(testStyles(), 100, 24)
	if !strings.Contains(view, "this directory") || strings.Contains(view, "deep") {
		t.Fatalf("direct scope did not apply:\n%s", view)
	}
}

func TestStatsSortByCount(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.go"), "1")
	writeExplorerFile(t, filepath.Join(root, "b.go"), "1")
	writeExplorerFile(t, filepath.Join(root, "c.txt"), strings.Repeat("z", 100))

	screen := NewStats(StatsOptions{Root: root, Tree: true})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	for steps := 0; steps < 400 && command != nil; steps++ {
		screen, command = screen.Update(command())
	}

	if got := screen.(StatsScreen).state.result.Types[0].Extension; got != "txt" {
		t.Fatalf("size order = %q, want txt", got)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if got := screen.(StatsScreen).state.result.Types[0].Extension; got != "go" {
		t.Fatalf("count order = %q, want go", got)
	}
}

func TestStatsEmptyView(t *testing.T) {
	screen := NewStats(StatsOptions{Root: t.TempDir()})
	view := screen.View(testStyles(), 90, 20)
	if !strings.Contains(view, "Press enter or s") {
		t.Fatalf("idle instructions missing:\n%s", view)
	}
}

func TestStatBarClamps(t *testing.T) {
	if got := statBar(0, 4); got != "░░░░" {
		t.Fatalf("zero bar = %q", got)
	}
	if got := statBar(100, 4); got != "████" {
		t.Fatalf("full bar = %q", got)
	}
	if got := statBar(150, 3); got != "███" {
		t.Fatalf("clamped bar = %q", got)
	}
}
