package screens

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
)

func ruleKey(text string) tea.KeyMsg {
	switch text {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEscape}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)}
	}
}

func TestRuleEditorSeedsFromLegacyStrategy(t *testing.T) {
	editor := newRuleEditor(DuplicateOptions{
		Strategy:   analyzer.DuplicateBySizeSamples,
		SampleSize: 1024,
	})
	rules := editor.rules()
	if len(rules.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(rules.Groups))
	}
	clauses := rules.Groups[0].Clauses
	if len(clauses) != 2 || clauses[0].Type != analyzer.ClauseSize ||
		clauses[1].Type != analyzer.ClauseSizeSamples || clauses[1].SampleSize != 1024 {
		t.Fatalf("clauses = %+v", clauses)
	}
}

func TestRuleEditorSeedsFromRules(t *testing.T) {
	rules := analyzer.DuplicateRules{Groups: []analyzer.DuplicateRuleGroup{
		{Clauses: []analyzer.DuplicateClause{{Type: analyzer.ClauseSize}, {Type: analyzer.ClauseName}}},
		{Clauses: []analyzer.DuplicateClause{{Type: analyzer.ClauseFullHash}}},
	}}
	editor := newRuleEditor(DuplicateOptions{Rules: rules})
	if got := editor.rules().String(); got != "size AND name OR full-hash" {
		t.Fatalf("preview = %q", got)
	}
}

func TestRuleEditorAddRemoveAndCycle(t *testing.T) {
	editor := newRuleEditor(DuplicateOptions{Rules: analyzer.DuplicateRules{Groups: []analyzer.DuplicateRuleGroup{
		{Clauses: []analyzer.DuplicateClause{{Type: analyzer.ClauseSize}}},
	}}})

	editor.addClause()
	if len(editor.groups[0]) != 2 || editor.groups[0][1].Type == analyzer.ClauseSize {
		t.Fatalf("add clause = %+v", editor.groups)
	}
	added := editor.groups[0][1].Type
	editor.cycleType(1)
	if editor.groups[0][1].Type == added {
		t.Fatalf("cycleType did not change %q", added)
	}

	editor.addGroup()
	if len(editor.groups) != 2 || len(editor.groups[1]) != 1 {
		t.Fatalf("add group = %+v", editor.groups)
	}

	editor.removeClause()
	if len(editor.groups) != 1 {
		t.Fatalf("removing the only clause of a group should drop the group: %+v", editor.groups)
	}
	editor.removeClause()
	editor.removeClause()
	if len(editor.groups) == 0 {
		t.Fatal("the editor removed its last group")
	}
	if editor.notice == "" {
		t.Fatal("removing the last clause should explain the limit")
	}
}

func TestRuleEditorToggleOperatorSplitsAndMerges(t *testing.T) {
	editor := newRuleEditor(DuplicateOptions{Rules: analyzer.DuplicateRules{Groups: []analyzer.DuplicateRuleGroup{
		{Clauses: []analyzer.DuplicateClause{{Type: analyzer.ClauseSize}, {Type: analyzer.ClauseName}}},
	}}})
	editor.cursor = 1
	editor.toggleOperator()
	if len(editor.groups) != 2 || len(editor.groups[1]) != 1 || editor.groups[1][0].Type != analyzer.ClauseName {
		t.Fatalf("split = %+v", editor.groups)
	}

	editor.toggleOperator()
	if len(editor.groups) != 1 || len(editor.groups[0]) != 2 {
		t.Fatalf("merge = %+v", editor.groups)
	}

	editor.groups = [][]analyzer.DuplicateClause{
		{{Type: analyzer.ClauseSize}},
		{{Type: analyzer.ClauseSize}},
	}
	editor.cursor = 1
	editor.toggleOperator()
	if editor.notice == "" {
		t.Fatal("merging a repeated clause should be refused")
	}
	if len(editor.groups) != 2 {
		t.Fatalf("refused merge changed groups: %+v", editor.groups)
	}

	editor.groups = [][]analyzer.DuplicateClause{{{Type: analyzer.ClauseSize}}}
	editor.cursor = 0
	editor.notice = ""
	editor.toggleOperator()
	if editor.notice == "" {
		t.Fatal("the first clause has nothing to toggle against")
	}
}

func TestRuleEditorParamEditing(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{
		Root:       t.TempDir(),
		Strategy:   analyzer.DuplicateByMediaNameFuzzy,
		SampleSize: 1024,
	})
	screen, _ = screen.Update(ruleKey("R"))
	finder := screen.(DuplicateFinder)
	if finder.state.rules == nil {
		t.Fatal("R did not open the rule editor")
	}

	// Parse failure keeps the input open with a notice.
	screen, _ = screen.Update(ruleKey("enter"))
	finder = screen.(DuplicateFinder)
	if finder.state.rules.edit == nil {
		t.Fatal("enter did not open the parameter editor")
	}
	for range []rune("0.50") {
		screen, _ = screen.Update(ruleKey("backspace"))
	}
	for _, digit := range "abc" {
		screen, _ = screen.Update(ruleKey(string(digit)))
	}
	screen, _ = screen.Update(ruleKey("enter"))
	finder = screen.(DuplicateFinder)
	if finder.state.rules.edit == nil || finder.state.rules.edit.notice == "" {
		t.Fatalf("invalid threshold accepted: %+v", finder.state.rules.edit)
	}

	for len(finder.state.rules.edit.input) > 0 {
		screen, _ = screen.Update(ruleKey("backspace"))
		finder = screen.(DuplicateFinder)
	}
	for _, digit := range "0.42" {
		screen, _ = screen.Update(ruleKey(string(digit)))
	}
	screen, _ = screen.Update(ruleKey("enter"))
	finder = screen.(DuplicateFinder)
	if finder.state.rules.edit != nil {
		t.Fatalf("valid threshold kept the editor open: %+v", finder.state.rules.edit)
	}
	if got := finder.state.rules.groups[0][0].FuzzyThreshold; got != 0.42 {
		t.Fatalf("fuzzy threshold = %v", got)
	}
}

func TestRuleEditorSaveAndScan(t *testing.T) {
	root := t.TempDir()
	var saved analyzer.DuplicateRules
	screen := NewDuplicates(DuplicateOptions{
		Root:       root,
		Strategy:   analyzer.DuplicateBySizeSamples,
		SaveRules:  func(rules analyzer.DuplicateRules) error { saved = rules; return nil },
		MinSize:    1,
		SampleSize: 16,
	})
	screen, _ = screen.Update(ruleKey("R"))
	screen, _ = screen.Update(ruleKey("a"))
	screen, _ = screen.Update(ruleKey("s"))

	finder := screen.(DuplicateFinder)
	if finder.state.rules != nil {
		t.Fatal("save did not close the editor")
	}
	if err := saved.Validate(); err != nil {
		t.Fatalf("saved rules are invalid: %v", err)
	}
	if len(saved.Groups) != 1 || len(saved.Groups[0].Clauses) != 3 {
		t.Fatalf("saved rules = %+v", saved)
	}
	if finder.state.options.Rules.Empty() {
		t.Fatal("saved rules were not applied to the session")
	}
	if !finder.state.running {
		t.Fatal("save did not start a scan")
	}
}

func TestRuleEditorSaveReportsWriterError(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{
		Root:      t.TempDir(),
		Strategy:  analyzer.DuplicateBySizeSamples,
		SaveRules: func(analyzer.DuplicateRules) error { return fmt.Errorf("disk full") },
	})
	screen, _ = screen.Update(ruleKey("R"))
	screen, _ = screen.Update(ruleKey("s"))
	finder := screen.(DuplicateFinder)
	if finder.state.rules == nil {
		t.Fatal("a failed save closed the editor")
	}
	if !strings.Contains(finder.state.rules.notice, "disk full") {
		t.Fatalf("notice = %q", finder.state.rules.notice)
	}
}

func TestRuleEditorEscCancels(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{Root: t.TempDir(), Strategy: analyzer.DuplicateByFullHash})
	screen, _ = screen.Update(ruleKey("R"))
	screen, _ = screen.Update(ruleKey("esc"))
	finder := screen.(DuplicateFinder)
	if finder.state.rules != nil {
		t.Fatal("esc did not close the editor")
	}
	if !finder.state.options.Rules.Empty() {
		t.Fatal("esc persisted unsaved rules")
	}
}

func TestRuleEditorViewFitsHeight(t *testing.T) {
	screen := NewDuplicates(DuplicateOptions{
		Root:     t.TempDir(),
		Strategy: analyzer.DuplicateBySizeSamples,
	})
	screen, _ = screen.Update(ruleKey("R"))
	finder := screen.(DuplicateFinder)
	for _, height := range []int{6, 10, 20} {
		for _, width := range []int{40, 80} {
			view := finder.View(testStyles(), width, height)
			if got := strings.Count(view, "\n") + 1; got > height {
				t.Fatalf("%dx%d rendered %d lines", width, height, got)
			}
			if !strings.Contains(ansi.Strip(view), "AND") {
				t.Fatalf("%dx%d lost the AND label:\n%s", width, height, ansi.Strip(view))
			}
		}
	}
}
