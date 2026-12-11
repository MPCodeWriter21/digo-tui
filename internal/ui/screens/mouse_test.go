package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/explorer"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
)

func TestMouseListIndex(t *testing.T) {
	if index, ok := mouseListIndex(6, 4, 10, 100, 10); !ok || index != 12 {
		t.Fatalf("index = %d ok=%v", index, ok)
	}
	if _, ok := mouseListIndex(3, 4, 10, 100, 10); ok {
		t.Fatal("row above the list mapped")
	}
	if _, ok := mouseListIndex(14, 4, 10, 100, 10); ok {
		t.Fatal("row below the list mapped")
	}
	if _, ok := mouseListIndex(4, 4, 100, 100, 10); ok {
		t.Fatal("index past the row count mapped")
	}
	if _, ok := mouseListIndex(4, 4, 0, 0, 10); ok {
		t.Fatal("empty list mapped")
	}
}

func TestMouseWheelStepClamps(t *testing.T) {
	tests := map[int]int{4: 1, 16: 2, 24: 3, 80: 5}
	for height, want := range tests {
		if got := mouseWheelStep(height); got != want {
			t.Fatalf("height %d step = %d, want %d", height, got, want)
		}
	}
}

func TestOverlayPlaceClamps(t *testing.T) {
	box := "abc\ndef"
	rect := overlay.PlaceBounds(box, 20, 10, 18, 9)
	if rect.Left != 17 || rect.Top != 8 || rect.Right != 20 || rect.Bottom != 10 {
		t.Fatalf("clamped bounds = %+v", rect)
	}
	if !rect.Contains(17, 9) {
		t.Fatal("clamped box rejected its own cell")
	}
	rendered := strings.Split(ansi.Strip(overlay.Place("base", box, 20, 10, 18, 9)), "\n")
	if strings.TrimSpace(rendered[8]) != "abc" || strings.TrimSpace(rendered[9]) != "def" {
		t.Fatalf("placed rows = %q", rendered[8:])
	}
}

func TestOverlayBounds(t *testing.T) {
	box := "abc\ndef\nghi"
	bounds := overlay.Bounds(box, 20, 10)
	if bounds.Left != 8 || bounds.Top != 3 || bounds.Right != 11 || bounds.Bottom != 6 {
		t.Fatalf("bounds = %+v", bounds)
	}
	if !bounds.Contains(8, 3) || !bounds.Contains(10, 5) {
		t.Fatal("inside cell rejected")
	}
	if bounds.Contains(7, 3) || bounds.Contains(11, 3) || bounds.Contains(8, 6) {
		t.Fatal("outside cell accepted")
	}
}

func TestExplorerMouseSelectsRowAndWheelScrolls(t *testing.T) {
	screen := NewExplorer(ExplorerOptions{Root: t.TempDir()})
	finder := screen.(FileExplorer)
	finder.state.entries = []explorer.Entry{
		{Name: "a", Path: "/x/a"},
		{Name: "b", Path: "/x/b"},
		{Name: "c", Path: "/x/c"},
		{Name: "d", Path: "/x/d"},
	}

	// Row 5 is the second visible row because the list starts at line 4.
	next, _ := finder.HandleMouse(testStyles(), 80, 24, MouseEvent{X: 2, Y: 5, Button: MouseButtonLeft})
	finder = next.(FileExplorer)
	if finder.state.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", finder.state.cursor)
	}

	// Clicking below the last row keeps the cursor valid.
	next, _ = finder.HandleMouse(testStyles(), 80, 24, MouseEvent{X: 2, Y: 12, Button: MouseButtonLeft})
	finder = next.(FileExplorer)
	if finder.state.cursor != 1 {
		t.Fatalf("click below the list moved the cursor to %d", finder.state.cursor)
	}

	next, _ = finder.HandleMouse(testStyles(), 80, 24, MouseEvent{Wheel: 1})
	finder = next.(FileExplorer)
	if finder.state.cursor != 3 {
		t.Fatalf("wheel cursor = %d, want 3", finder.state.cursor)
	}
	next, _ = finder.HandleMouse(testStyles(), 80, 24, MouseEvent{Wheel: 1})
	finder = next.(FileExplorer)
	if finder.state.cursor != 3 {
		t.Fatalf("wheel cursor = %d, want clamped 3", finder.state.cursor)
	}
}

func TestActionBarHitIsExact(t *testing.T) {
	styles := testStyles()
	actions := []Action{
		{ID: "scan", Label: "[scan]"},
		{ID: "cancel", Label: "[cancel]"},
		{ID: "min", Label: "[min size]"},
	}
	plain := ansi.Strip(func() string {
		bar, _ := renderActionBar(styles, actions, 200)
		return bar
	}())
	if plain != "[scan]  [cancel]  [min size]" {
		t.Fatalf("bar = %q", plain)
	}
	_, spans := renderActionBar(styles, actions, 200)
	for _, span := range spans {
		if got, ok := actionAt(spans, span.Start); !ok || got != span.ID {
			t.Fatalf("first cell of %s mapped to %q ok=%v", span.ID, got, ok)
		}
		if got, ok := actionAt(spans, span.End-1); !ok || got != span.ID {
			t.Fatalf("last cell of %s mapped to %q ok=%v", span.ID, got, ok)
		}
		if _, ok := actionAt(spans, span.End); ok {
			t.Fatalf("cell after %s still mapped", span.ID)
		}
	}
	if _, ok := actionAt(spans, len([]rune(plain))); ok {
		t.Fatal("bar end mapped to an action")
	}
}

func TestDuplicateScanChipStartsScan(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: t.TempDir()})
	finder := screen.(DuplicateFinder)
	_, spans := renderActionBar(testStyles(), duplicateActions, 200)
	scan := spans[0]
	event := MouseEvent{X: scan.Start, Y: 3, Button: MouseButtonLeft}
	next, cmd := finder.HandleMouse(testStyles(), 80, 24, event)
	finder = next.(DuplicateFinder)
	if !finder.state.running {
		t.Fatal("scan chip did not start a scan")
	}
	if cmd == nil {
		t.Fatal("scan chip returned no command")
	}
	if finder.state.cancel != nil {
		finder.state.cancel()
	}
}

func TestTempAndStatsScanChipsStart(t *testing.T) {
	temp := NewTemp(TempOptions{Root: t.TempDir()}).(TempFinder)
	_, spans := renderActionBar(testStyles(), tempActions, 200)
	next, cmd := temp.HandleMouse(testStyles(), 80, 24, MouseEvent{X: spans[0].Start, Y: 3, Button: MouseButtonLeft})
	temp = next.(TempFinder)
	if !temp.state.running || cmd == nil {
		t.Fatal("temp scan chip did not start a scan")
	}
	if temp.state.cancel != nil {
		temp.state.cancel()
	}

	stats := NewStats(StatsOptions{Root: t.TempDir()}).(StatsScreen)
	_, spans = renderActionBar(testStyles(), statsActions, 200)
	nextStats, cmd := stats.HandleMouse(testStyles(), 80, 24, MouseEvent{X: spans[0].Start, Y: 3, Button: MouseButtonLeft})
	stats = nextStats.(StatsScreen)
	if !stats.state.running || cmd == nil {
		t.Fatal("stats scan chip did not start a scan")
	}
	if stats.state.cancel != nil {
		stats.state.cancel()
	}
}

func TestExplorerNavChipsAndContextMenu(t *testing.T) {
	finder := NewExplorer(ExplorerOptions{Root: t.TempDir()}).(FileExplorer)
	if got := renderExplorerNav(testStyles(), 100); !strings.Contains(ansi.Strip(got), "[back]") {
		t.Fatalf("nav bar = %q", got)
	}
	_, spans := renderActionBar(testStyles(), explorerNavItems, 100)
	next, _ := finder.HandleMouse(testStyles(), 100, 24, MouseEvent{X: spans[0].Start, Y: 3, Button: MouseButtonLeft})
	finder = next.(FileExplorer)
	if finder.state.status == "" {
		t.Fatal("back chip produced no status")
	}

	// A right click opens the context menu instead of navigating.
	next, _ = finder.HandleMouse(testStyles(), 100, 24, MouseEvent{X: 10, Y: 8, Button: MouseButtonRight})
	finder = next.(FileExplorer)
	if finder.state.menu == nil {
		t.Fatal("right click did not open the context menu")
	}
	next, _ = finder.HandleMouse(testStyles(), 100, 24, MouseEvent{X: 1, Y: 1, Button: MouseButtonLeft})
	finder = next.(FileExplorer)
	if finder.state.menu != nil {
		t.Fatal("click outside did not close the context menu")
	}
}

func TestExplorerContextMenuClickRunsItem(t *testing.T) {
	finder := NewExplorer(ExplorerOptions{Root: t.TempDir()}).(FileExplorer)
	next, _ := finder.HandleMouse(testStyles(), 100, 30, MouseEvent{X: 4, Y: 8, Button: MouseButtonRight})
	finder = next.(FileExplorer)
	menu := finder.state.menu
	if menu == nil || menu.x != 4 || menu.y != 8 {
		t.Fatalf("menu = %+v, want it at the clicked cell", menu)
	}

	// The menu is placed at the clicked cell, so the label rows sit at the
	// placed top plus one for the "Actions" title row.
	box := finder.renderExplorerMenu(testStyles())
	rect := overlay.PlaceBounds(box, 100, 30, menu.x+1, menu.y)
	labelRow := -1
	for index, item := range explorerMenuItems {
		if item.id == "refresh" {
			labelRow = index
		}
	}
	if labelRow < 0 {
		t.Fatal("refresh is missing from the menu")
	}
	clickMenu := func(x, y int) tea.Cmd {
		next, cmd := finder.HandleMouse(testStyles(), 100, 30, MouseEvent{X: x, Y: y, Button: MouseButtonLeft})
		finder = next.(FileExplorer)
		return cmd
	}

	// A click outside the placed menu closes it without running anything.
	clickMenu(rect.Left+2, rect.Bottom+1)
	if finder.state.menu != nil {
		t.Fatal("a click outside the placed menu should close it")
	}

	// Reopen and run one item; the menu closes and the command reports.
	next, _ = finder.HandleMouse(testStyles(), 100, 30, MouseEvent{X: 4, Y: 8, Button: MouseButtonRight})
	finder = next.(FileExplorer)
	clickMenu(rect.Left+2, rect.Top+1+labelRow)
	if finder.state.menu != nil {
		t.Fatal("running a menu item left the menu open")
	}
	if finder.state.status == "" {
		t.Fatal("refresh from the context menu produced no status")
	}
}

func TestExplorerSideButtonsFollowHistory(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	finder := NewExplorer(ExplorerOptions{Root: root}).(FileExplorer)
	finder.state.navigate(child, root)
	if finder.state.cwd != child {
		t.Fatalf("cwd = %q", finder.state.cwd)
	}
	next, _ := finder.HandleMouse(testStyles(), 100, 30, MouseEvent{Button: MouseButtonBackward})
	finder = next.(FileExplorer)
	if finder.state.cwd != root {
		t.Fatalf("back button left cwd at %q", finder.state.cwd)
	}
	next, _ = finder.HandleMouse(testStyles(), 100, 30, MouseEvent{Button: MouseButtonForward})
	finder = next.(FileExplorer)
	if finder.state.cwd != child {
		t.Fatalf("forward button left cwd at %q", finder.state.cwd)
	}
}

func TestDestructiveDialogClickOutsideCancels(t *testing.T) {
	finder := directoryFinder("/tree")
	finder.state.dialog = newDeleteDialog([]deleteTarget{{
		Path: "/tree/old", IsDir: true, Size: 30, SizeKnown: true,
	}})
	next, _ := finder.HandleMouse(testStyles(), 80, 24, MouseEvent{X: 1, Y: 1, Button: MouseButtonLeft})
	finder = next.(DuplicateFinder)
	if finder.state.dialog != nil {
		t.Fatal("click outside the delete dialog did not cancel it")
	}
}
