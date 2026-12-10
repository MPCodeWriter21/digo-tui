package screens

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

func testStyles() theme.Styles {
	return theme.NewStyles(theme.Default())
}

func TestHumanBytes(t *testing.T) {
	tests := map[int64]string{
		0:               "0 B",
		512:             "512 B",
		1024:            "1.0 KiB",
		1536:            "1.5 KiB",
		1024 * 1024:     "1.0 MiB",
		3 * 1024 * 1024: "3.0 MiB",
	}
	for input, want := range tests {
		if got := humanBytes(input); got != want {
			t.Fatalf("humanBytes(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestDuplicatesIdleView(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp/project", Strategy: analyzer.DuplicateBySizeSamples})
	view := screen.View(testStyles(), 70, 14)
	if !strings.Contains(view, "Duplicate finder") {
		t.Fatalf("view missing title:\n%s", view)
	}
	if !strings.Contains(view, "Press enter or s to scan") {
		t.Fatalf("view missing start hint:\n%s", view)
	}
	if !strings.Contains(view, "/tmp/project") {
		t.Fatalf("view missing root:\n%s", view)
	}
}

func TestDuplicateStateRenderingAndSelection(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp/project", Strategy: analyzer.DuplicateByFullHash})
	finder := screen.(DuplicateFinder)

	finder.state.apply(duplicateEvent{result: &analyzer.DuplicateResult{
		Candidates: 3,
		Bytes:      30,
		Groups: []analyzer.DuplicateGroup{{
			Size:   10,
			Wasted: 20,
			Files: []analyzer.DuplicateFile{
				{Path: "/tmp/project/a.txt", RelPath: "a.txt", Name: "a.txt", Size: 10},
				{Path: "/tmp/project/b.txt", RelPath: "b.txt", Name: "b.txt", Size: 10},
				{Path: "/tmp/project/c.txt", RelPath: "c.txt", Name: "c.txt", Size: 10},
			},
		}},
	}})

	if len(finder.state.rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(finder.state.rows))
	}
	finder.state.cursor = 1
	finder.state.toggleSelection()
	count, bytes := finder.state.selectionTotals()
	if count != 1 || bytes != 10 {
		t.Fatalf("selection = %d files, %d bytes", count, bytes)
	}

	view := finder.View(testStyles(), 80, 20)
	for _, want := range []string{"a.txt", "b.txt", "[x]", "3 files", "20 B wasted"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}

	finder.state.cursor = 0
	finder.state.toggleSelection()
	count, _ = finder.state.selectionTotals()
	if count != 3 {
		t.Fatalf("group toggle selected %d files, want 3", count)
	}
}

func TestDuplicatesNavigationClamps(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp"})
	finder := screen.(DuplicateFinder)
	finder.state.rows = []duplicateRow{{group: 0, file: -1}, {group: 0, file: 0}}

	finder.state.move(-1)
	if finder.state.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", finder.state.cursor)
	}
	finder.state.move(5)
	if finder.state.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", finder.state.cursor)
	}
}

func TestDuplicatesViewFitsHeight(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp", Strategy: analyzer.DuplicateByFullHash})
	finder := screen.(DuplicateFinder)
	finder.state.apply(duplicateEvent{result: &analyzer.DuplicateResult{
		Groups: []analyzer.DuplicateGroup{{
			Size:   1,
			Wasted: 1,
			Files: []analyzer.DuplicateFile{
				{Path: "/tmp/a", RelPath: "a", Size: 1},
				{Path: "/tmp/b", RelPath: "b", Size: 1},
			},
		}},
	}})

	view := finder.View(testStyles(), 40, 6)
	if got := strings.Count(view, "\n") + 1; got > 6 {
		t.Fatalf("view height = %d, want at most 6\n%s", got, view)
	}
}

func TestFormatCount(t *testing.T) {
	tests := map[int64]string{
		0:       "0",
		999:     "999",
		1000:    "1,000",
		1234567: "1,234,567",
		-1234:   "-1,234",
	}
	for input, want := range tests {
		if got := formatCount(input); got != want {
			t.Fatalf("formatCount(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestProgressBar(t *testing.T) {
	bar, percent := progressBar(50, 100, 10)
	if percent != 50 {
		t.Fatalf("percent = %d, want 50", percent)
	}
	if bar != "[█████░░░░░]" {
		t.Fatalf("bar = %q", bar)
	}

	bar, percent = progressBar(0, 0, 10)
	if percent != 0 || bar != "[░░░░░░░░░░]" {
		t.Fatalf("empty bar = %q percent %d", bar, percent)
	}
}

func TestDuplicatesStatusTextTracksProgress(t *testing.T) {
	finder := NewDuplicates(DuplicateOptions{Root: "/tmp"}).(DuplicateFinder)
	finder.state.running = true
	finder.state.progress = analyzer.DuplicateProgress{
		Phase:   analyzer.DuplicateScanning,
		Scanned: 83960,
		Bytes:   10 * 1024 * 1024 * 1024,
	}

	scanning := finder.state.statusText(100)
	for _, want := range []string{"Scanning", "83,960", "GiB", "[", "░"} {
		if !strings.Contains(scanning, want) {
			t.Fatalf("scanning status missing %q: %q", want, scanning)
		}
	}
	finder.state.spinner = 1
	if moved := finder.state.statusText(100); moved == scanning {
		t.Fatalf("indeterminate bar did not move: %q", moved)
	}

	finder.state.progress = analyzer.DuplicateProgress{
		Phase:          analyzer.DuplicateComparing,
		Processed:      500,
		Candidates:     1000,
		ProcessedBytes: 5 * 1024 * 1024,
	}
	comparing := finder.state.statusText(100)
	for _, want := range []string{"Comparing", "50%", "500/1,000", "5.0 MiB", "█"} {
		if !strings.Contains(comparing, want) {
			t.Fatalf("comparing status missing %q: %q", want, comparing)
		}
	}

	view := finder.View(testStyles(), 100, 20)
	if strings.Contains(view, "Scanning the selected path") {
		t.Fatalf("view still shows the static scanning line:\n%s", view)
	}
}

func TestDuplicatesTickKeepsWaiting(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp"})
	finder := screen.(DuplicateFinder)
	finder.state.running = true

	next, cmd := screen.Update(duplicateTickMsg{})
	if cmd == nil {
		t.Fatal("tick returned no wait command while running")
	}
	if next.(DuplicateFinder).state.spinner != 1 {
		t.Fatal("tick did not advance the spinner")
	}

	finder.state.running = false
	if _, cmd := screen.Update(duplicateTickMsg{}); cmd != nil {
		t.Fatal("tick kept scheduling after the scan finished")
	}
}

func TestDuplicatesCancelMessage(t *testing.T) {
	status := formatDuplicateResult(analyzer.DuplicateResult{}, context.Canceled)
	if !strings.Contains(status, "cancelled") {
		t.Fatalf("cancel status = %q", status)
	}
}

func TestDuplicatesScanFlow(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("duplicate content"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	screen := NewDuplicates(DuplicateOptions{
		Root:       root,
		Strategy:   analyzer.DuplicateByFullHash,
		MinSize:    1,
		SampleSize: 0,
	})
	screen, cmd := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if cmd == nil {
		t.Fatal("scan key returned no command")
	}

	for steps := 0; steps < 200 && cmd != nil; steps++ {
		message := cmd()
		screen, cmd = screen.Update(message)
	}

	view := screen.View(testStyles(), 80, 20)
	if !strings.Contains(view, "a.txt") || !strings.Contains(view, "b.txt") {
		t.Fatalf("scan results missing:\n%s", view)
	}
	if !strings.Contains(view, "1 group,") {
		t.Fatalf("summary missing group count:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if command != nil {
		t.Fatal("opening the delete dialog returned a command")
	}
	view = screen.View(testStyles(), 80, 20)
	if !strings.Contains(view, "Move 2 files") {
		t.Fatalf("delete dialog missing:\n%s", view)
	}
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	view = screen.View(testStyles(), 80, 20)
	if !strings.Contains(view, "cancelled") {
		t.Fatalf("cancel status missing:\n%s", view)
	}
}

func TestDuplicatesPermanentDeleteRequiresTypedConfirmation(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("same content"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}

	screen := NewDuplicates(DuplicateOptions{
		Root:     root,
		Strategy: analyzer.DuplicateByFullHash,
		MinSize:  1,
	})
	screen, cmd := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	for steps := 0; steps < 200 && cmd != nil; steps++ {
		screen, cmd = screen.Update(cmd())
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyDown})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})

	view := screen.View(testStyles(), 80, 20)
	if !strings.Contains(view, "Permanently delete 1 file") {
		t.Fatalf("permanent dialog missing:\n%s", view)
	}

	screen, cmd = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("permanent delete started without the typed confirmation")
	}
	view = screen.View(testStyles(), 80, 20)
	if !strings.Contains(view, `Type "delete" exactly`) {
		t.Fatalf("typed-confirmation warning missing:\n%s", view)
	}

	for _, letter := range "delete" {
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{letter}})
	}
	screen, cmd = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("confirmed permanent delete returned no command")
	}
	screen, _ = screen.Update(cmd())

	view = screen.View(testStyles(), 80, 20)
	if !strings.Contains(view, "Permanently deleted 1 file") {
		t.Fatalf("delete result missing:\n%s", view)
	}
	remaining := 0
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			remaining++
		}
	}
	if remaining != 1 {
		t.Fatalf("remaining files = %d, want 1", remaining)
	}
}
