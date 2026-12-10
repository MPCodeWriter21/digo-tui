package batch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func paths(names ...string) []string {
	return names
}

func TestPlanRegexCaptureGroups(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "12_Holiday.mp4")
	writeFile(t, old, "x")

	plan, err := PlanRename(paths(old), RenameOptions{
		Root:        root,
		Regex:       `^(\d+)_(.*)$`,
		Replacement: "${1}-${2}",
	})
	if err != nil {
		t.Fatalf("PlanRename: %v", err)
	}
	if len(plan.Changes) != 1 {
		t.Fatalf("changes = %+v", plan.Changes)
	}
	if got := filepath.Base(plan.Changes[0].New); got != "12-Holiday.mp4" {
		t.Fatalf("new = %q", got)
	}
	if plan.Changes[0].Status != StatusOK {
		t.Fatalf("status = %q: %s", plan.Changes[0].Status, plan.Changes[0].Reason)
	}
}

func TestPlanSimpleTransformsAndNumbering(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "photo one.jpg")
	b := filepath.Join(root, "photo two.jpg")
	writeFile(t, a, "a")
	writeFile(t, b, "b")

	plan, err := PlanRename(paths(a, b), RenameOptions{
		Root:    root,
		Find:    "photo",
		Replace: "trip",
		Prefix:  "2024-",
		Suffix:  "-edit",
		Numbering: Numbering{
			Enabled: true, Start: 7, Step: 2, Padding: 3, Position: NumberSuffix,
		},
	})
	if err != nil {
		t.Fatalf("PlanRename: %v", err)
	}
	got := make([]string, 0, len(plan.Changes))
	for _, change := range plan.Changes {
		got = append(got, filepath.Base(change.New))
	}
	want := []string{"2024-trip one 007-edit.jpg", "2024-trip two 009-edit.jpg"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("names = %v, want %v", got, want)
	}
}

func TestTransformNumberPrefixAndDirectorySuffix(t *testing.T) {
	pattern := regexp.MustCompile(`o`)
	got, err := TransformName("one", true, 0, pattern, RenameOptions{
		Replacement: "0",
		Numbering:   Numbering{Enabled: true, Start: 1, Padding: 2, Position: NumberPrefix},
	})
	if err != nil {
		t.Fatalf("TransformName: %v", err)
	}
	if got != "01 0ne" {
		t.Fatalf("directory name = %q", got)
	}
}

func TestPlanRejectsOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "x.txt")
	writeFile(t, outside, "x")
	if _, err := PlanRename(paths(outside), RenameOptions{Root: root, Prefix: "x-"}); err == nil {
		t.Fatal("outside path was accepted")
	}
}

func TestPlanInvalidNames(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	writeFile(t, file, "x")

	cases := []RenameOptions{
		{Root: root, Find: "a.txt", Replace: ""},
		{Root: root, Regex: ".*", Replacement: "CON"},
		{Root: root, Suffix: "/"},
		{Root: root, Regex: `[`},
	}
	for index, options := range cases {
		plan, err := PlanRename(paths(file), options)
		if index == len(cases)-1 {
			if err == nil {
				t.Fatal("invalid regex was accepted")
			}
			continue
		}
		if err != nil {
			t.Fatalf("case %d: %v", index, err)
		}
		if plan.Changes[0].Status != StatusInvalid {
			t.Fatalf("case %d status = %q, want invalid", index, plan.Changes[0].Status)
		}
	}
}

func TestPlanConflictPolicies(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	taken := filepath.Join(root, "b.txt")
	writeFile(t, source, "a")
	writeFile(t, taken, "b")

	options := RenameOptions{Root: root, Find: "a", Replace: "b"}
	abort, err := PlanRename(paths(source), options)
	if err != nil {
		t.Fatalf("abort plan: %v", err)
	}
	if abort.Changes[0].Status != StatusConflict || abort.Conflicts() != 1 {
		t.Fatalf("abort status = %q", abort.Changes[0].Status)
	}
	if _, err := abort.Apply(); err == nil {
		t.Fatal("abort policy applied a conflicting plan")
	}

	options.Policy = PolicySkip
	skip, err := PlanRename(paths(source), options)
	if err != nil {
		t.Fatalf("skip plan: %v", err)
	}
	if skip.Changes[0].Status != StatusSkip {
		t.Fatalf("skip status = %q", skip.Changes[0].Status)
	}
	result, err := skip.Apply()
	if err != nil || len(result.Done) != 0 {
		t.Fatalf("skip apply = %+v, %v", result, err)
	}

	options.Policy = PolicySuffix
	suffix, err := PlanRename(paths(source), options)
	if err != nil {
		t.Fatalf("suffix plan: %v", err)
	}
	if got := filepath.Base(suffix.Changes[0].New); got != "b (2).txt" {
		t.Fatalf("suffix new = %q", got)
	}
	result, err = suffix.Apply()
	if err != nil || len(result.Done) != 1 {
		t.Fatalf("suffix apply = %+v, %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); !os.IsNotExist(err) {
		t.Fatal("old name still exists")
	}
	if _, err := os.Stat(filepath.Join(root, "b (2).txt")); err != nil {
		t.Fatalf("suffixed name missing: %v", err)
	}
}

func TestPlanSameTargetConflict(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	b := filepath.Join(root, "b.txt")
	writeFile(t, a, "a")
	writeFile(t, b, "b")

	plan, err := PlanRename(paths(a, b), RenameOptions{Root: root, Find: ".txt", Replace: ".md"})
	if err != nil {
		t.Fatalf("PlanRename: %v", err)
	}
	if plan.Changes[0].Status != StatusOK || plan.Changes[1].Status != StatusOK {
		t.Fatalf("clean plan has conflicts: %+v", plan.Changes)
	}

	// Renaming both onto one name must conflict, not overwrite.
	plan, err = PlanRename(paths(a, b), RenameOptions{Root: root, Regex: `^[ab]`, Replacement: "same"})
	if err != nil {
		t.Fatalf("PlanRename: %v", err)
	}
	if plan.Conflicts() == 0 {
		t.Fatalf("shared target was accepted: %+v", plan.Changes)
	}
}

func TestApplyAndUndo(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	b := filepath.Join(root, "b.txt")
	dir := filepath.Join(root, "old-dir")
	writeFile(t, a, "a")
	writeFile(t, b, "b")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	plan, err := PlanRename(paths(a, b, dir), RenameOptions{Root: root, Prefix: "new-"})
	if err != nil {
		t.Fatalf("PlanRename: %v", err)
	}
	result, err := plan.Apply()
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(result.Done) != 3 {
		t.Fatalf("done = %d, want 3", len(result.Done))
	}
	if _, err := os.Stat(filepath.Join(root, "new-a.txt")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "new-old-dir")); err != nil {
		t.Fatalf("renamed directory missing: %v", err)
	}
	if err := result.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	for _, path := range []string{a, b, dir} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("restored path missing %s: %v", path, err)
		}
	}
}

func TestPlanDeduplicatesPaths(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	writeFile(t, file, "x")
	plan, err := PlanRename(paths(file, file), RenameOptions{Root: root, Prefix: "x-"})
	if err != nil {
		t.Fatalf("PlanRename: %v", err)
	}
	if len(plan.Changes) != 1 {
		t.Fatalf("changes = %d, want 1", len(plan.Changes))
	}
}

func TestParsePolicyAndPosition(t *testing.T) {
	for _, value := range []string{"abort", "skip", "auto-suffix"} {
		if _, err := ParsePolicy(value); err != nil {
			t.Fatalf("ParsePolicy(%q): %v", value, err)
		}
	}
	if _, err := ParsePolicy("explode"); err == nil {
		t.Fatal("bad policy accepted")
	}
	if got, _ := ParseNumberPosition("prefix"); got != NumberPrefix {
		t.Fatalf("position = %v", got)
	}
	if _, err := ParseNumberPosition("middle"); err == nil {
		t.Fatal("bad position accepted")
	}
}
