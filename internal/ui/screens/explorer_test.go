package screens

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/explorer"
	"github.com/MPCodeWriter21/digo-tui/internal/icons"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/search"
	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

func writeExplorerFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestExplorerListingAndNavigation(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "b.txt"), "bee")
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "a")
	writeExplorerFile(t, filepath.Join(root, ".hidden"), "hidden")
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeExplorerFile(t, filepath.Join(root, "nested", "inner.txt"), "inner")

	screen := NewExplorer(ExplorerOptions{Root: root})
	view := screen.View(testStyles(), 100, 20)
	for _, want := range []string{"Explorer", "a.txt", "b.txt", "nested/"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, ".hidden") {
		t.Fatalf("hidden file was listed:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	view = screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "inner.txt") {
		t.Fatalf("enter did not descend into the directory:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	view = screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "nested/") {
		t.Fatalf("h did not return to the parent:\n%s", view)
	}
	finder := screen.(FileExplorer)
	entry, ok := finder.state.current()
	if !ok || entry.Name != "nested" {
		t.Fatalf("parent cursor = %+v, want nested", entry)
	}
}

func TestExplorerHiddenToggleSaves(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, ".hidden"), "hidden")

	var saved bool
	screen := NewExplorer(ExplorerOptions{
		Root: root,
		SaveShowHidden: func(show bool) error {
			saved = show
			return nil
		},
	})
	if strings.Contains(screen.View(testStyles(), 100, 20), ".hidden") {
		t.Fatal("hidden file was listed before the toggle")
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'.'}})
	if !saved {
		t.Fatal("hidden toggle did not save true")
	}
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, ".hidden") || !strings.Contains(view, "Saved to the config") {
		t.Fatalf("hidden toggle result missing:\n%s", view)
	}
}

func TestExplorerSortDirection(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "small.txt"), "a")
	writeExplorerFile(t, filepath.Join(root, "large.txt"), strings.Repeat("b", 20))

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	finder := screen.(FileExplorer)
	if finder.state.sort != explorer.SortSize || finder.state.reverse {
		t.Fatalf("sort = %q reverse = %v", finder.state.sort, finder.state.reverse)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'S'}})
	finder = screen.(FileExplorer)
	if !finder.state.reverse {
		t.Fatal("S did not reverse the order")
	}
	if finder.state.entries[0].Name != "large.txt" {
		t.Fatalf("descending size order = %+v", finder.state.entries)
	}
}

func TestExplorerDeleteSelectedWithTypedConfirmation(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "delete-me.txt")
	keeper := filepath.Join(root, "keep-me.txt")
	writeExplorerFile(t, target, "delete")
	writeExplorerFile(t, keeper, "keep")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	for _, letter := range "delete" {
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{letter}})
	}
	_, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("confirmed deletion returned no command")
	}
	screen, _ = screen.Update(command())

	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target still exists: %v", err)
	}
	if _, err := os.Stat(keeper); err != nil {
		t.Fatalf("keeper disappeared: %v", err)
	}
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "Permanently deleted 1 entry") {
		t.Fatalf("delete result missing:\n%s", view)
	}
}

func TestExplorerDeleteFallsBackToCursor(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "only.txt"), "x")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "Move to trash?") || !strings.Contains(view, "1 file") {
		t.Fatalf("cursor fallback did not open the delete dialog:\n%s", view)
	}
}

func TestExplorerNerdFontsAndKindLabel(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "main.go"), "package main")
	writeExplorerFile(t, filepath.Join(root, "repo", ".git", "HEAD"), "x")
	if err := os.MkdirAll(filepath.Join(root, "repo", ".git", "objects"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	screen := NewExplorer(ExplorerOptions{Root: root, NerdFonts: true})
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, icons.For("main.go", false, special.None)) {
		t.Fatalf("file icon missing:\n%s", view)
	}
	if !strings.Contains(view, icons.For("repo", true, special.Git)) {
		t.Fatalf("git icon missing:\n%s", view)
	}
	if !strings.Contains(view, "git") {
		t.Fatalf("git label missing:\n%s", view)
	}

	plain := NewExplorer(ExplorerOptions{Root: root})
	plainView := plain.View(testStyles(), 100, 20)
	if strings.Contains(plainView, icons.FolderIcon) || strings.Contains(plainView, icons.File("main.go")) {
		t.Fatalf("icons rendered with nerd fonts off:\n%s", plainView)
	}
	if !strings.Contains(plainView, "git") {
		t.Fatalf("kind label disappeared with nerd fonts off:\n%s", plainView)
	}
}

func TestExplorerAnalysisMenuSendsRequest(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	view := screen.View(testStyles(), 100, 20)
	for _, want := range []string{"Analyze directory", "Duplicate finder", "Temp files", "Target:"} {
		if !strings.Contains(view, want) {
			t.Fatalf("analysis menu missing %q: %s", want, view)
		}
	}

	_, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("analysis selection returned no command")
	}
	request, ok := command().(AnalysisRequest)
	if !ok {
		t.Fatalf("selection returned %T", command())
	}
	if request.Target != Overview {
		t.Fatalf("target = %q, want overview", request.Target)
	}
	if request.Root != filepath.Join(root, "nested") {
		t.Fatalf("root = %q, want the focused directory", request.Root)
	}
}

func TestExplorerAnalysisUsesCurrentDirectoryForFiles(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "note.txt"), "text")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyDown})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyDown})
	_, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("analysis selection returned no command")
	}
	request := command().(AnalysisRequest)
	if request.Target != Temp {
		t.Fatalf("target = %q, want temp", request.Target)
	}
	if request.Root != root {
		t.Fatalf("root = %q, want the explorer directory", request.Root)
	}
}

func TestExplorerAnalysisMenuCancels(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "note.txt"), "text")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if view := screen.View(testStyles(), 80, 20); strings.Contains(view, "Analyze directory") {
		t.Fatalf("esc did not close the menu: %s", view)
	}
}

func TestExplorerSelectAllClearAndCopy(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "a")
	writeExplorerFile(t, filepath.Join(root, "b.txt"), "b")
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	finder := screen.(FileExplorer)
	if len(finder.state.selected) != 3 {
		t.Fatalf("selected = %d, want 3", len(finder.state.selected))
	}
	if paths := finder.state.selectedPaths(); len(paths) != 3 {
		t.Fatalf("selected paths = %v", paths)
	}

	if _, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Y'}}); command == nil {
		t.Fatal("Y returned no copy command")
	}
	if _, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}); command == nil {
		t.Fatal("y returned no copy command")
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	finder = screen.(FileExplorer)
	if len(finder.state.selected) != 0 {
		t.Fatalf("selection was not cleared: %v", finder.state.selected)
	}
}

func writeSizedFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := file.Truncate(size); err != nil {
		_ = file.Close()
		t.Fatalf("truncate: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestExplorerRowAlignment(t *testing.T) {
	root := t.TempDir()
	files := []struct {
		name string
		size int64
	}{
		{"empty.txt", 0},
		{"tiny.bin", 1023},
		{"one-kib.bin", 1024},
		{"twelve-mib.bin", 12 * 1024 * 1024},
		{"unicode-文件-名前.go", 4},
		{"emoji-📄-file.txt", 4},
		{"a-very-long-file-name-that-keeps-going-and-going-until-the-name-column-has-to-truncate-it.tar.gz", 7},
	}
	modified := time.Date(2026, 11, 9, 9, 45, 0, 0, time.Local)
	for _, file := range files {
		path := filepath.Join(root, file.name)
		writeSizedFile(t, path, file.size)
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
	}
	for _, name := range []string{"a-directory-with-a-fairly-long-name", "nested"} {
		path := filepath.Join(root, name)
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatalf("chtimes dir: %v", err)
		}
	}

	timeSuffix := regexp.MustCompile(`\d{4}-\d{2}-\d{2} \d{2}:\d{2}$`)
	for _, nerdFonts := range []bool{false, true} {
		for _, width := range []int{66, 80, 100} {
			screen := NewExplorer(ExplorerOptions{Root: root, NerdFonts: nerdFonts})
			view := screen.View(testStyles(), width, 24)
			dateColumn := -1
			datedRows := 0
			for _, line := range strings.Split(view, "\n") {
				if got := lipgloss.Width(line); got > width {
					t.Fatalf("nerd=%v width=%d line is %d cells: %q", nerdFonts, width, got, ansi.Strip(line))
				}
				plain := ansi.Strip(line)
				index := strings.Index(plain, "2026-11-09")
				if index < 0 {
					continue
				}
				column := lipgloss.Width(plain[:index])
				datedRows++
				if !timeSuffix.MatchString(plain) {
					t.Fatalf("nerd=%v width=%d timestamp is cut: %q", nerdFonts, width, plain)
				}
				if dateColumn < 0 {
					dateColumn = column
				} else if column != dateColumn {
					t.Fatalf("nerd=%v width=%d date column %d, want %d: %q", nerdFonts, width, column, dateColumn, plain)
				}
			}
			if datedRows != len(files)+2 {
				t.Fatalf("nerd=%v width=%d dated rows = %d, want %d", nerdFonts, width, datedRows, len(files)+2)
			}
		}
	}
}

func runCommands(t *testing.T, screen Screen, command tea.Cmd) Screen {
	t.Helper()
	queue := []tea.Cmd{command}
	for steps := 0; steps < 1000 && len(queue) > 0; steps++ {
		next := queue[0]
		queue = queue[1:]
		if next == nil {
			continue
		}
		message := next()
		if batch, ok := message.(tea.BatchMsg); ok {
			queue = append(queue, batch...)
			continue
		}
		var follow tea.Cmd
		screen, follow = screen.Update(message)
		if follow != nil {
			queue = append(queue, follow)
		}
	}
	return screen
}

func TestExplorerDirectorySizesToggle(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "alpha", "one.bin"), 100)
	writeSizedFile(t, filepath.Join(root, "alpha", "two.bin"), 200)
	writeSizedFile(t, filepath.Join(root, "beta.txt"), 5)

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if command == nil {
		t.Fatal("z returned no size commands")
	}
	screen = runCommands(t, screen, command)

	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "300 B") {
		t.Fatalf("directory size missing:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	view = screen.View(testStyles(), 100, 20)
	if strings.Contains(view, "300 B") {
		t.Fatalf("directory size stayed visible after z:\n%s", view)
	}
}

func TestExplorerDeletePopupShowsDirectorySize(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "alpha", "one.bin"), 100)
	writeSizedFile(t, filepath.Join(root, "beta.txt"), 5)

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if command == nil {
		t.Fatal("delete dialog returned no size command for a directory")
	}

	view := screen.View(testStyles(), 100, 40)
	if !strings.Contains(view, "Move to trash?") || !strings.Contains(view, "1 directory") {
		t.Fatalf("delete popup summary missing:\n%s", view)
	}
	if !strings.Contains(view, "Calculating directory sizes") {
		t.Fatalf("delete popup did not mark directory size as pending:\n%s", view)
	}
	if !strings.Contains(view, "beta.txt") {
		t.Fatalf("underlying listing was not visible:\n%s", view)
	}

	screen = runCommands(t, screen, command)
	view = screen.View(testStyles(), 100, 40)
	if !strings.Contains(view, "100 B") {
		t.Fatalf("delete popup did not receive the directory size:\n%s", view)
	}
}

func TestExplorerSizeCacheSurvivesHiddenToggle(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "alpha", "one.bin"), 100)
	writeExplorerFile(t, filepath.Join(root, ".hidden.txt"), "x")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	screen = runCommands(t, screen, command)

	state := screen.(FileExplorer).state
	if size, ok := state.dirSizes[filepath.Join(root, "alpha")]; !ok || !size.done {
		t.Fatalf("directory size was not cached: %+v", state.dirSizes)
	}

	screen, command = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'.'}})
	if command != nil {
		t.Fatal("toggling hidden files recalculated cached directory sizes")
	}
	if state := screen.(FileExplorer).state; !state.showHidden {
		t.Fatal("hidden files were not shown")
	}

	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "100 B") {
		t.Fatalf("cached directory size disappeared:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	screen, command = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	if command != nil {
		t.Fatal("toggling sizes off and on recalculated cached directories")
	}
	view = screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "100 B") {
		t.Fatalf("cached directory size disappeared after toggling:\n%s", view)
	}
}

func TestExplorerSortBySizeUsesDirectorySizes(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "a-small", "file.bin"), 10)
	writeSizedFile(t, filepath.Join(root, "z-big", "file.bin"), 2000)

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	screen = runCommands(t, screen, command)
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})

	state := screen.(FileExplorer).state
	if state.sort != explorer.SortSize {
		t.Fatalf("sort = %v, want size", state.sort)
	}
	if len(state.entries) != 2 {
		t.Fatalf("entries = %d", len(state.entries))
	}
	if state.entries[0].Name != "a-small" || state.entries[1].Name != "z-big" {
		t.Fatalf("size order = %s, %s", state.entries[0].Name, state.entries[1].Name)
	}
}

func TestExplorerSizeSortReappliedWhenSizesArrive(t *testing.T) {
	root := t.TempDir()
	writeSizedFile(t, filepath.Join(root, "a-big", "file.bin"), 2000)
	writeSizedFile(t, filepath.Join(root, "z-small", "file.bin"), 10)

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	screen = runCommands(t, screen, command)

	state := screen.(FileExplorer).state
	if state.entries[0].Name != "z-small" || state.entries[1].Name != "a-big" {
		t.Fatalf("sizes did not reapply the sort: %s, %s", state.entries[0].Name, state.entries[1].Name)
	}
}

type fakeWatcher struct {
	events chan struct{}
	closed bool
}

func newFakeWatcher() *fakeWatcher {
	return &fakeWatcher{events: make(chan struct{}, 1)}
}

func (f *fakeWatcher) Events() <-chan struct{} { return f.events }

func (f *fakeWatcher) Close() error {
	if !f.closed {
		f.closed = true
		close(f.events)
	}
	return nil
}

func watchExplorer(t *testing.T, screen Screen, watch *fakeWatcher) {
	t.Helper()
	explorer := screen.(FileExplorer)
	explorer.state.watch = watch
	explorer.state.watchDir = explorer.state.cwd
}

func TestExplorerWatchRefreshesListing(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "a")

	screen := NewExplorer(ExplorerOptions{Root: root})
	watchExplorer(t, screen, newFakeWatcher())

	writeExplorerFile(t, filepath.Join(root, "b.txt"), "b")
	screen, _ = screen.Update(watchEvent{owner: Explorer, dir: root})

	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "b.txt") {
		t.Fatalf("external change was not picked up:\n%s", view)
	}
}

func TestExplorerWatchPreservesCursorSelectionAndStatus(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeExplorerFile(t, filepath.Join(root, name), name)
	}

	screen := NewExplorer(ExplorerOptions{Root: root})
	watchExplorer(t, screen, newFakeWatcher())
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})

	state := screen.(FileExplorer).state
	state.status = "Sorted by name (ascending)."
	focused, _ := state.current()

	writeExplorerFile(t, filepath.Join(root, "d.txt"), "d")
	screen, _ = screen.Update(watchEvent{owner: Explorer, dir: root})

	state = screen.(FileExplorer).state
	after, ok := state.current()
	if !ok || after.Name != focused.Name {
		t.Fatalf("cursor moved from %q to %q", focused.Name, after.Name)
	}
	if _, ok := state.selected[focused.Path]; !ok {
		t.Fatalf("selection was lost after refresh: %v", state.selected)
	}
	if state.status != "Sorted by name (ascending)." {
		t.Fatalf("refresh replaced the status: %q", state.status)
	}
}

func TestExplorerWatchSkipsRefreshWhileDeleting(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "gone.txt"), "x")

	screen := NewExplorer(ExplorerOptions{Root: root})
	watchExplorer(t, screen, newFakeWatcher())
	screen.(FileExplorer).state.deleting = true
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatalf("remove: %v", err)
	}

	screen, _ = screen.Update(watchEvent{owner: Explorer, dir: root})
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "gone.txt") {
		t.Fatalf("listing changed during deletion:\n%s", view)
	}
}

func TestExplorerKindTagSeparatedFromSize(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "uta")
	writeExplorerFile(t, filepath.Join(project, "package.json"), `{"name":"uta"}`)
	writeSizedFile(t, filepath.Join(project, "payload.bin"), 3*1024*1024)

	screen := NewExplorer(ExplorerOptions{Root: root})
	view := screen.View(testStyles(), 100, 20)
	for _, line := range strings.Split(ansi.Strip(view), "\n") {
		if !strings.Contains(line, "uta/") {
			continue
		}
		if strings.Contains(line, "node3") || strings.Contains(line, "node.") {
			t.Fatalf("kind tag touches the size: %q", line)
		}
		if !strings.Contains(line, "node ") {
			t.Fatalf("kind tag is missing from the row: %q", line)
		}
		return
	}
	t.Fatalf("project row missing:\n%s", ansi.Strip(view))
}

func typePrompt(t *testing.T, screen Screen, text string) Screen {
	t.Helper()
	for _, char := range text {
		if char == ' ' {
			screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeySpace})
			continue
		}
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{char}})
	}
	return screen
}

func TestExplorerFilterCurrentView(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "alpha.txt"), "a")
	writeExplorerFile(t, filepath.Join(root, "beta.log"), "b")
	writeExplorerFile(t, filepath.Join(root, "gamma.txt"), "c")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	screen = typePrompt(t, screen, "txt")

	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "alpha.txt") || strings.Contains(view, "beta.log") {
		t.Fatalf("live filter did not apply:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	finder := screen.(FileExplorer)
	if finder.state.filter != "txt" || len(finder.state.entries) != 2 || len(finder.state.allEntries) != 3 {
		t.Fatalf("filter state = %q entries=%d all=%d", finder.state.filter, len(finder.state.entries), len(finder.state.allEntries))
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	view = screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "beta.log") {
		t.Fatalf("esc did not clear the filter:\n%s", view)
	}
}

func TestExplorerRecursiveNameSearch(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "nested", "find-me.txt")
	writeExplorerFile(t, target, "x")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	screen = typePrompt(t, screen, "find-me")
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("search returned no command")
	}
	screen = runCommands(t, screen, command)

	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "find-me.txt") || !strings.Contains(view, "1 matches") {
		t.Fatalf("search results missing:\n%s", view)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	finder := screen.(FileExplorer)
	if !samePath(finder.state.cwd, filepath.Join(root, "nested")) {
		t.Fatalf("did not jump to the match directory: %s", finder.state.cwd)
	}
	entry, ok := finder.state.current()
	if !ok || entry.Name != "find-me.txt" {
		t.Fatalf("match was not focused: %+v", entry)
	}
}

func TestExplorerRecursiveContentSearch(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "notes.md"), "first\nA secret is here\n")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	screen = typePrompt(t, screen, "secret")
	screen, command := screen.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if command == nil {
		t.Fatal("content search returned no command")
	}
	screen = runCommands(t, screen, command)

	view := screen.View(testStyles(), 110, 20)
	if !strings.Contains(view, "notes.md:2") || !strings.Contains(view, "secret") {
		t.Fatalf("content match missing:\n%s", view)
	}
}

func TestExplorerSearchEscapeClosesResults(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "find-me.txt"), "x")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	screen = typePrompt(t, screen, "find-me")
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})

	staleRun := screen.(FileExplorer).state.search.run
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEsc})
	screen, _ = screen.Update(searchResultEvent{owner: Explorer, run: staleRun, query: "find-me", matches: []search.Match{{Path: filepath.Join(root, "find-me.txt")}}})
	if screen.(FileExplorer).state.search.active || len(screen.(FileExplorer).state.search.results) != 0 {
		t.Fatal("closed search accepted a stale result")
	}
}

func TestExplorerJumpToPath(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "nested", "inner.txt"), "x")

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'J'}})
	relative := filepath.Join("nested", "inner.txt")
	screen = typePrompt(t, screen, relative)
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyEnter})

	finder := screen.(FileExplorer)
	if !samePath(finder.state.cwd, filepath.Join(root, "nested")) {
		t.Fatalf("jump cwd = %s", finder.state.cwd)
	}
	entry, ok := finder.state.current()
	if !ok || entry.Name != "inner.txt" {
		t.Fatalf("jump did not focus the file: %+v", entry)
	}
}

func TestResolveJumpPathRejectsMissing(t *testing.T) {
	base := t.TempDir()
	if _, _, err := resolveJumpPath(base, filepath.Join("missing", "path")); err == nil {
		t.Fatal("missing path was accepted")
	}
}

func TestExplorerHonoursCustomKeymap(t *testing.T) {
	root := t.TempDir()
	writeExplorerFile(t, filepath.Join(root, "a.txt"), "a")
	writeExplorerFile(t, filepath.Join(root, "b.txt"), "b")

	keys, err := keymap.Build(map[string]map[string][]string{
		"explorer": {"move_down": {"x"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	screen := NewExplorer(ExplorerOptions{Root: root, Keys: keys})
	screen, _ = screen.Update(runeKey('x'))
	finder := screen.(FileExplorer)
	if finder.state.cursor != 1 {
		t.Fatalf("custom key did not move: cursor = %d", finder.state.cursor)
	}

	screen, _ = screen.Update(runeKey('j'))
	finder = screen.(FileExplorer)
	if finder.state.cursor != 1 {
		t.Fatalf("removed default key still moved: cursor = %d", finder.state.cursor)
	}
}
