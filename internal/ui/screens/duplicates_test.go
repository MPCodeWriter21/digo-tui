package screens

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/icons"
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

func TestParseSizeInput(t *testing.T) {
	tests := map[string]int64{
		"0":       0,
		"512":     512,
		"4k":      4 * 1024,
		"4 KiB":   4 * 1024,
		"1.5 MiB": 3 * 512 * 1024,
		"2g":      2 * 1024 * 1024 * 1024,
		"1024b":   1024,
	}
	for input, want := range tests {
		got, err := parseSizeInput(input)
		if err != nil {
			t.Fatalf("parseSizeInput(%q): %v", input, err)
		}
		if got != want {
			t.Fatalf("parseSizeInput(%q) = %d, want %d", input, got, want)
		}
	}

	for _, input := range []string{"", "nope", "-1", "1.2.3k"} {
		if _, err := parseSizeInput(input); err == nil {
			t.Fatalf("parseSizeInput(%q) was accepted", input)
		}
	}
}

func TestMinSizeDialogFiltersAndSaves(t *testing.T) {
	var saved int64
	screen := NewDuplicates(DuplicateOptions{
		Root:    "/tmp/project",
		MinSize: 1,
		SaveMinSize: func(size int64) error {
			saved = size
			return nil
		},
	})
	finder := screen.(DuplicateFinder)
	finder.state.result = analyzer.DuplicateResult{
		Groups: []analyzer.DuplicateGroup{
			{
				Size: 2,
				Files: []analyzer.DuplicateFile{
					{Path: "/tmp/project/a.txt", RelPath: "a.txt", Size: 2},
					{Path: "/tmp/project/b.txt", RelPath: "b.txt", Size: 2},
				},
				Wasted: 2,
			},
			{
				Size: 8192,
				Files: []analyzer.DuplicateFile{
					{Path: "/tmp/project/big-a.bin", RelPath: "big-a.bin", Size: 8192},
					{Path: "/tmp/project/big-b.bin", RelPath: "big-b.bin", Size: 8192},
				},
				Wasted: 8192,
			},
		},
		Candidates: 4,
		Bytes:      16388,
	}
	finder.state.rows = flattenGroups(finder.state.result)
	finder.state.selected["/tmp/project/a.txt"] = struct{}{}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if screen.(DuplicateFinder).state.minDialog == nil {
		t.Fatal("m did not open the minimum-size dialog")
	}
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	for _, digit := range "5000" {
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{digit}})
	}
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})

	finder = screen.(DuplicateFinder)
	if saved != 5000 {
		t.Fatalf("saved = %d, want 5000", saved)
	}
	if finder.state.options.MinSize != 5000 {
		t.Fatalf("min size = %d, want 5000", finder.state.options.MinSize)
	}
	if len(finder.state.result.Groups) != 1 || finder.state.result.Groups[0].Size != 8192 {
		t.Fatalf("groups after filter = %+v", finder.state.result.Groups)
	}
	if _, ok := finder.state.selected["/tmp/project/a.txt"]; ok {
		t.Fatal("selection of a filtered file was kept")
	}
	for _, want := range []string{"Minimum size set to 4.9 KiB", "Hid 1 group", "Saved to the config"} {
		if !strings.Contains(finder.state.status, want) {
			t.Fatalf("status missing %q: %q", want, finder.state.status)
		}
	}
}

func TestMinSizeDialogRejectsInvalidInput(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp/project", MinSize: 4096})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	for _, letter := range "nope" {
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{letter}})
	}
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})

	finder := screen.(DuplicateFinder)
	if finder.state.minDialog == nil {
		t.Fatal("invalid input closed the dialog")
	}
	view := finder.View(testStyles(), 80, 20)
	if !strings.Contains(view, "invalid size") {
		t.Fatalf("invalid size notice missing:\n%s", view)
	}
	if finder.state.options.MinSize != 4096 {
		t.Fatalf("min size changed to %d", finder.state.options.MinSize)
	}
}

func TestCapturesTextInput(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: "/tmp/project", MinSize: 4096})
	if screen.(DuplicateFinder).CapturesTextInput() {
		t.Fatal("idle screen captured text input")
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if !screen.(DuplicateFinder).CapturesTextInput() {
		t.Fatal("minimum-size dialog did not capture text input")
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if screen.(DuplicateFinder).CapturesTextInput() {
		t.Fatal("closed dialog still captured text input")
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

	// One "Duplicate files" section header, one group header, and three
	// file rows.
	if len(finder.state.rows) != 5 {
		t.Fatalf("rows = %d, want 5", len(finder.state.rows))
	}
	finder.state.cursor = 2
	finder.state.toggleSelection()
	count, bytes := finder.state.selectionTotals()
	if count != 1 || bytes != 10 {
		t.Fatalf("selection = %d files, %d bytes", count, bytes)
	}

	view := finder.View(testStyles(), 80, 20)
	for _, want := range []string{"a.txt", "b.txt", "▌", "3 files", "20 B wasted"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}

	finder.state.cursor = 1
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
	if !strings.Contains(view, "Move to trash?") || !strings.Contains(view, "2 files") {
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
	if !strings.Contains(view, "Permanently delete?") || !strings.Contains(view, "1 file") {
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

func TestDuplicatesNerdFonts(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{NerdFonts: true})
	finder := screen.(DuplicateFinder)
	finder.state.result = analyzer.DuplicateResult{Groups: []analyzer.DuplicateGroup{{
		Size:  4,
		Files: []analyzer.DuplicateFile{{Path: "/a.go", RelPath: "a.go", Name: "a.go"}},
	}}}
	finder.state.rows = flattenGroups(finder.state.result)

	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, icons.File("a.go")) {
		t.Fatalf("duplicate file icon missing:\n%s", view)
	}
}

func TestDuplicateAnalyzeRestartsRunningScan(t *testing.T) {
	firstRoot := t.TempDir()
	secondRoot := t.TempDir()

	screen := NewDuplicates(DuplicateOptions{Root: firstRoot})
	finder := screen.(DuplicateFinder)
	next, _ := finder.Analyze(firstRoot)
	finder = next.(DuplicateFinder)
	if !finder.state.running {
		t.Fatal("first analysis did not start")
	}
	firstRun := finder.state.run

	next, command := finder.Analyze(secondRoot)
	finder = next.(DuplicateFinder)
	if command == nil {
		t.Fatal("second analysis returned no command")
	}
	if finder.state.run != firstRun+1 {
		t.Fatalf("run = %d, want %d", finder.state.run, firstRun+1)
	}
	if finder.state.options.Root != secondRoot {
		t.Fatalf("root = %q, want %q", finder.state.options.Root, secondRoot)
	}
	if !finder.state.running {
		t.Fatal("second analysis is not running")
	}

	stale := duplicateEvent{run: firstRun, result: &analyzer.DuplicateResult{
		Groups: []analyzer.DuplicateGroup{{Size: 2, Files: []analyzer.DuplicateFile{{Path: "/stale"}}}},
	}}
	updated, _ := finder.Update(stale)
	finder = updated.(DuplicateFinder)
	if !finder.state.running {
		t.Fatal("stale result ended the new scan")
	}
	if len(finder.state.result.Groups) != 0 {
		t.Fatalf("stale result was applied: %+v", finder.state.result)
	}
	if finder.state.cancel != nil {
		finder.state.cancel()
	}
}

func TestDuplicateSelectionAndGroupJump(t *testing.T) {
	finder := NewDuplicates(DuplicateOptions{}).(DuplicateFinder)
	finder.state.apply(duplicateEvent{result: &analyzer.DuplicateResult{
		Groups: []analyzer.DuplicateGroup{
			{Size: 4, Files: []analyzer.DuplicateFile{{Path: "/a", Name: "a"}, {Path: "/b", Name: "b"}}},
			{Size: 5, Files: []analyzer.DuplicateFile{{Path: "/c", Name: "c"}, {Path: "/d", Name: "d"}}},
		},
	}})

	finder.state.selectAll()
	if len(finder.state.selected) != 4 {
		t.Fatalf("selected = %d, want 4", len(finder.state.selected))
	}
	finder.state.clearSelection()
	if len(finder.state.selected) != 0 {
		t.Fatalf("selection was not cleared: %v", finder.state.selected)
	}

	// Rows are: section, group one header, group one files, group two header,
	// group two files. Jumping to the next group lands on the second header.
	finder.state.cursor = 2
	finder.state.jumpGroup(1)
	if finder.state.cursor != 4 || finder.state.rows[finder.state.cursor].file >= 0 {
		t.Fatalf("next group cursor = %d", finder.state.cursor)
	}
	finder.state.jumpGroup(-1)
	if finder.state.cursor != 1 {
		t.Fatalf("previous group cursor = %d", finder.state.cursor)
	}
}

func TestDuplicateFuzzyGroupsAreSeparateAndNotAutoSelected(t *testing.T) {
	finder := NewDuplicates(DuplicateOptions{}).(DuplicateFinder)
	finder.state.result = analyzer.DuplicateResult{
		Groups: []analyzer.DuplicateGroup{{
			Size:   4,
			Files:  []analyzer.DuplicateFile{{Path: "/a.mkv", RelPath: "a.mkv"}, {Path: "/b.mp4", RelPath: "b.mp4"}},
			Wasted: 4,
		}},
		FuzzyGroups: []analyzer.DuplicateGroup{{
			Size:       8,
			Files:      []analyzer.DuplicateFile{{Path: "/c.mkv", RelPath: "c.mkv"}, {Path: "/d.mp4", RelPath: "d.mp4"}},
			Wasted:     6,
			Similarity: 0.9,
		}},
	}
	finder.state.rows = flattenGroups(finder.state.result)

	view := finder.View(testStyles(), 100, 20)
	if !strings.Contains(view, "Similar titles") || !strings.Contains(view, "90% similar") {
		t.Fatalf("fuzzy section missing:\n%s", view)
	}

	finder.state.selectAll()
	if _, ok := finder.state.selected["/c.mkv"]; ok {
		t.Fatal("select all included a fuzzy group")
	}
	if _, ok := finder.state.selected["/a.mkv"]; !ok {
		t.Fatal("select all skipped an exact group")
	}
}
