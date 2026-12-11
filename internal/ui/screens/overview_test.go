package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
)

func runOverview(t *testing.T, screen OverviewScreen) OverviewScreen {
	t.Helper()
	next, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	screen = next.(OverviewScreen)
	if command == nil {
		t.Fatal("starting the overview returned no command")
	}
	for command != nil && screen.state.running {
		message := command()
		next, command = screen.Update(message)
		screen = next.(OverviewScreen)
	}
	if screen.state.err != nil {
		t.Fatalf("overview failed: %v", screen.state.err)
	}
	return screen
}

func TestOverviewRunsFullAnalysis(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.go"), "package a\n")
	writeExplorerFile(t, filepath.Join(root, "b.go"), "package a\n")
	writeExplorerFile(t, filepath.Join(root, "junk.tmp"), "tmp")
	writeExplorerFile(t, filepath.Join(root, "project", "go.mod"), "module x\n")
	if err := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExplorerFile(t, filepath.Join(root, "node_modules", "dep.js"), "dep")

	screen := NewOverview(OverviewOptions{
		Root:                   root,
		TopN:                   5,
		Strategy:               analyzer.DuplicateBySizeSamples,
		SampleSize:             4,
		MinSize:                0,
		TempPatterns:           []string{"*.tmp"},
		UseBuiltinTempPatterns: false,
	}).(OverviewScreen)
	view := screen.View(testStyles(), 100, 30)
	if !strings.Contains(view, "Run every analyzer") {
		t.Fatalf("empty overview lost its instructions:\n%s", view)
	}

	screen = runOverview(t, screen)
	view = screen.View(testStyles(), 120, 40)
	for _, want := range []string{
		"Totals:", "File types", "Largest files", "Duplicates",
		"Temp and useless files", "Special directories", "modules",
		"Analysis finished",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("overview missing %q:\n%s", want, view)
		}
	}
	if !screen.state.hasData {
		t.Fatal("overview did not keep its result")
	}
	if screen.state.result.Duplicates.Groups != 1 {
		t.Fatalf("duplicate groups = %d, want 1", screen.state.result.Duplicates.Groups)
	}
}

func TestOverviewSectionLinks(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "a")

	screen := NewOverview(OverviewOptions{
		Root:       root,
		TopN:       5,
		Strategy:   analyzer.DuplicateBySizeSamples,
		SampleSize: 4,
	}).(OverviewScreen)
	screen = runOverview(t, screen)

	for index, line := range screen.state.lines {
		if line.action == overviewDuplicates {
			screen.state.cursor = index
			break
		}
	}
	_, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("duplicate link returned no command")
	}
	request, ok := command().(AnalysisRequest)
	if !ok || request.Target != Duplicates || request.Root != root {
		t.Fatalf("duplicate link = %#v", command())
	}

	for index, line := range screen.state.lines {
		if line.action == overviewStats {
			screen.state.cursor = index
			break
		}
	}
	_, command = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	request, ok = command().(AnalysisRequest)
	if !ok || request.Target != Stats {
		t.Fatalf("stats link = %#v", command())
	}
}

func TestOverviewNavigationClamps(t *testing.T) {
	screen := NewOverview(OverviewOptions{Root: t.TempDir()}).(OverviewScreen)
	screen = runOverview(t, screen)
	if len(screen.state.lines) == 0 {
		t.Fatal("overview produced no rows")
	}
	last := len(screen.state.lines) - 1
	screen.state.cursor = 0
	next, _ := screen.Update(tea.KeyMsg{Type: tea.KeyUp})
	screen = next.(OverviewScreen)
	if screen.state.cursor != 0 {
		t.Fatalf("cursor moved above zero: %d", screen.state.cursor)
	}
	next, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnd})
	screen = next.(OverviewScreen)
	if screen.state.cursor != last {
		t.Fatalf("end cursor = %d, want %d", screen.state.cursor, last)
	}
	view := screen.View(testStyles(), 80, 12)
	if !strings.Contains(view, "Errors") {
		t.Fatalf("viewport did not follow the cursor:\n%s", view)
	}
}
