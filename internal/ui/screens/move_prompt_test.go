package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/batch"
)

func TestExplorerBatchMoveRulesAndUndo(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "1_alpha.txt")
	two := filepath.Join(root, "2_beta.txt")
	other := filepath.Join(root, "other.txt")
	for _, item := range []string{one, two, other} {
		writeExplorerFile(t, item, "x")
	}

	screen := NewExplorer(ExplorerOptions{Root: root})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'A'}})
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	finder := screen.(FileExplorer)
	if finder.state.moveBox == nil {
		t.Fatal("v did not open the move dialog")
	}
	view := screen.View(testStyles(), 120, 34)
	for _, want := range []string{"Batch move", "Preview", "Catch all"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}

	dialog := finder.state.moveBox
	dialog.rules = []batch.MoveRule{
		{Name: "first", Kind: batch.RuleGlob, Pattern: "1_*", Destination: "1/", CreateDirs: true},
		{Name: "second", Kind: batch.RuleGlob, Pattern: "2_*", Destination: "2/", CreateDirs: true},
	}
	dialog.policy = batch.MoveAbort
	dialog.rebuild()
	if dialog.planErr != nil {
		t.Fatalf("plan: %v", dialog.planErr)
	}
	if len(dialog.plan.Unmatched()) != 1 {
		t.Fatalf("unmatched = %+v", dialog.plan.Unmatched())
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	finder = screen.(FileExplorer)
	if finder.state.lastMove == nil || len(finder.state.lastMove.Done) != 2 {
		t.Fatalf("move result = %+v", finder.state.lastMove)
	}
	if _, err := os.Stat(filepath.Join(root, "1", "1_alpha.txt")); err != nil {
		t.Fatalf("first move missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "2", "2_beta.txt")); err != nil {
		t.Fatalf("second move missing: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unmatched file moved: %v", err)
	}

	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
	finder = screen.(FileExplorer)
	if finder.state.lastMove != nil {
		t.Fatal("undo did not clear the session result")
	}
	for _, item := range []string{one, two} {
		if _, err := os.Stat(item); err != nil {
			t.Fatalf("undo did not restore %s: %v", item, err)
		}
	}
}

func TestMoveDialogReordersAndEditsRules(t *testing.T) {
	root := t.TempDir()
	dialog := newMoveDialog(root, []string{filepath.Join(root, "a.txt")})

	dialog.addRule()
	if len(dialog.rules) != 2 {
		t.Fatalf("rules = %d, want 2", len(dialog.rules))
	}
	dialog.cursor = 1
	dialog.reorderRule(-1)
	if dialog.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", dialog.cursor)
	}
	dialog.field = moveFieldPattern
	dialog.startEdit()
	dialog.input = "*.txt"
	dialog.handleEditKey(tea.KeyMsg{Type: tea.KeyEnter})
	if dialog.rules[0].Pattern != "*.txt" {
		t.Fatalf("pattern = %q", dialog.rules[0].Pattern)
	}

	dialog.field = moveFieldDestination
	dialog.startEdit()
	dialog.input = "archive/"
	dialog.handleEditKey(tea.KeyMsg{Type: tea.KeyEnter})
	if dialog.rules[0].Destination != "archive/" {
		t.Fatalf("destination = %q", dialog.rules[0].Destination)
	}

	dialog.cursor = 1
	dialog.removeRule()
	if len(dialog.rules) != 1 {
		t.Fatalf("remove left %d rules", len(dialog.rules))
	}
}

func TestMoveDialogPolicyCycle(t *testing.T) {
	dialog := newMoveDialog(t.TempDir(), []string{"x"})
	want := []batch.MovePolicy{batch.MoveSkip, batch.MoveSuffix, batch.MoveOverwrite, batch.MoveAbort}
	for _, policy := range want {
		dialog.cyclePolicy()
		if dialog.policy != policy {
			t.Fatalf("policy = %v, want %v", dialog.policy, policy)
		}
	}
}

func TestMoveDialogOverwriteNeedsTwoPresses(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	writeExplorerFile(t, source, "new")
	writeExplorerFile(t, filepath.Join(root, "target", "a.txt"), "old")

	dialog := newMoveDialog(root, []string{source})
	dialog.rules = []batch.MoveRule{{Pattern: "*", Destination: "target/", CreateDirs: true}}
	dialog.policy = batch.MoveOverwrite
	dialog.rebuild()
	if dialog.plan.Overwrites() != 1 {
		t.Fatalf("overwrites = %d, want 1", dialog.plan.Overwrites())
	}

	if action := dialog.apply(); action != renameActionNone || !dialog.confirmOverwrite {
		t.Fatalf("first press action = %v, confirm = %v", action, dialog.confirmOverwrite)
	}
	if data, err := os.ReadFile(source); err != nil || string(data) != "new" {
		t.Fatalf("source changed before confirmation: %q, %v", data, err)
	}
	if action := dialog.apply(); action != renameActionApplied {
		t.Fatalf("second press action = %v", action)
	}
	if data, err := os.ReadFile(filepath.Join(root, "target", "a.txt")); err != nil || string(data) != "new" {
		t.Fatalf("overwritten target = %q, %v", data, err)
	}
}
