package screens

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/trash"
)

var errDeleteSize = errors.New("permission denied")

func TestDeleteDialogCountsFilesAndDirectories(t *testing.T) {
	dialog := newDeleteDialog([]deleteTarget{
		{Path: "/data/a.txt", Size: 10, SizeKnown: true},
		{Path: "/data/logs", IsDir: true},
	})
	if got := deleteCountLine(dialog.counts()); got != "1 file and 1 directory" {
		t.Fatalf("count line = %q", got)
	}
	if got := dialog.sizeLine(); !strings.Contains(got, "calculating directories") {
		t.Fatalf("pending size line = %q", got)
	}

	dialog.applySize(deleteSizeEvent{index: 1, bytes: 90})
	if got := dialog.sizeLine(); got != "100 B" {
		t.Fatalf("size line = %q, want 100 B", got)
	}
	if paths := dialog.paths(); len(paths) != 2 || paths[1] != "/data/logs" {
		t.Fatalf("paths = %v", paths)
	}
	sizes, unknown := dialog.sizeMap()
	if unknown || sizes["/data/logs"] != 90 {
		t.Fatalf("sizes = %v unknown=%v", sizes, unknown)
	}
}

func TestDeleteDialogReportsUnknownDirectorySize(t *testing.T) {
	dialog := newDeleteDialog([]deleteTarget{{Path: "/data/logs", IsDir: true}})
	dialog.applySize(deleteSizeEvent{index: 0, err: errDeleteSize})
	if got := dialog.sizeLine(); !strings.Contains(got, "unavailable") {
		t.Fatalf("size line = %q", got)
	}
	_, unknown := dialog.sizeMap()
	if !unknown {
		t.Fatal("failed directory size was reported as known")
	}
}

func TestDeleteDialogPermanentSwitch(t *testing.T) {
	dialog := newDeleteDialog([]deleteTarget{{Path: "/a.txt", Size: 1, SizeKnown: true}})
	if got := dialog.handleKey(tea.KeyMsg{Type: tea.KeyEnter}); got != deleteActionConfirm {
		t.Fatalf("trash enter = %v", got)
	}
	dialog.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	if dialog.mode != trash.ModePermanent {
		t.Fatalf("mode = %v", dialog.mode)
	}
	if got := dialog.handleKey(tea.KeyMsg{Type: tea.KeyEnter}); got != deleteActionNone {
		t.Fatalf("unconfirmed permanent enter = %v", got)
	}
	for _, letter := range "delete" {
		dialog.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{letter}})
	}
	if got := dialog.handleKey(tea.KeyMsg{Type: tea.KeyEnter}); got != deleteActionConfirm {
		t.Fatalf("confirmed permanent enter = %v", got)
	}
}

func TestDeletedSizeLabel(t *testing.T) {
	if got := deletedSizeLabel(0, false); got != "empty" {
		t.Fatalf("empty = %q", got)
	}
	if got := deletedSizeLabel(0, true); got != "size unknown" {
		t.Fatalf("unknown = %q", got)
	}
	if got := deletedSizeLabel(2048, false); got != "2.0 KiB" {
		t.Fatalf("known = %q", got)
	}
}

func TestDeleteDialogShowsRelativePaths(t *testing.T) {
	root := filepath.Join("project", "tmp")
	dialog := newDeleteDialog([]deleteTarget{
		{Path: filepath.Join(root, "a.txt"), Size: 1, SizeKnown: true},
		{Path: filepath.Join(root, "logs"), IsDir: true, Size: 2, SizeKnown: true},
	})
	view := dialog.view(testStyles(), 100, 20)
	if !strings.Contains(view, "a.txt") || !strings.Contains(view, "logs/") {
		t.Fatalf("relative paths missing: %s", view)
	}
	if strings.Contains(view, "project") {
		t.Fatalf("common prefix was not removed: %s", view)
	}
}
