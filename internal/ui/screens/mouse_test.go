package screens

import (
	"testing"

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
