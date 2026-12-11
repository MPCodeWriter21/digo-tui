package batch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlanMoveRulePriorityAndGlobs(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "1_alpha.txt")
	two := filepath.Join(root, "2_beta.txt")
	other := filepath.Join(root, "other.txt")
	for _, item := range []string{one, two, other} {
		writeFile(t, item, "x")
	}

	plan, err := PlanMove([]string{one, two, other}, MoveOptions{
		Root: root,
		Rules: []MoveRule{
			{Name: "first", Kind: RuleGlob, Pattern: "1_*", Destination: "one/", CreateDirs: true},
			{Name: "second", Kind: RuleGlob, Pattern: "2_*", Destination: "two/", CreateDirs: true},
			{Name: "rest", Kind: RuleGlob, Pattern: "*", Destination: "rest/", CreateDirs: true},
			{Name: "never", Kind: RuleGlob, Pattern: "*", Destination: "never/", CreateDirs: true},
		},
	}, time.Now())
	if err != nil {
		t.Fatalf("PlanMove: %v", err)
	}
	destinations := make(map[string]string)
	for _, change := range plan.Changes {
		if change.Status != StatusOK {
			t.Fatalf("change %s = %q: %s", filepath.Base(change.Old), change.Status, change.Reason)
		}
		destinations[filepath.Base(change.Old)] = filepath.ToSlash(change.New)
	}
	if got := destinations["1_alpha.txt"]; got != filepath.ToSlash(filepath.Join(root, "one", "1_alpha.txt")) {
		t.Fatalf("first destination = %q", got)
	}
	if got := destinations["2_beta.txt"]; got != filepath.ToSlash(filepath.Join(root, "two", "2_beta.txt")) {
		t.Fatalf("second destination = %q", got)
	}
	if got := destinations["other.txt"]; got != filepath.ToSlash(filepath.Join(root, "rest", "other.txt")) {
		t.Fatalf("rest destination = %q", got)
	}
}

func TestPlanMoveRegexCapturesAndTemplate(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "12_Holiday.MP4")
	writeFile(t, source, "x")
	stamp := time.Date(2024, 3, 5, 10, 0, 0, 0, time.Local)
	if err := os.Chtimes(source, stamp, stamp); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	plan, err := PlanMove([]string{source}, MoveOptions{
		Root: root,
		Rules: []MoveRule{{
			Name:        "captures",
			Kind:        RuleRegex,
			Pattern:     `^(\d+)_(.*)$`,
			Destination: "${2}/${year}-${month}-${day}/${1}${ext}",
			CreateDirs:  true,
		}},
	}, time.Now())
	if err != nil {
		t.Fatalf("PlanMove: %v", err)
	}
	change := plan.Changes[0]
	if change.Status != StatusOK {
		t.Fatalf("status = %q: %s", change.Status, change.Reason)
	}
	// The regex captures the extension as part of the base name, so the
	// resulting extension follows the captured stem.
	want := filepath.Join(root, "Holiday.MP4", "2024-03-05", "12.MP4")
	if change.New != want {
		t.Fatalf("destination = %q, want %q", change.New, want)
	}
}

func TestPlanMoveUnmatchedAndInvalid(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "note.txt")
	writeFile(t, source, "x")

	plan, err := PlanMove([]string{source}, MoveOptions{
		Root:  root,
		Rules: []MoveRule{{Pattern: "*.jpg", Destination: "pics/"}},
	}, time.Now())
	if err != nil {
		t.Fatalf("PlanMove: %v", err)
	}
	if plan.Changes[0].Status != StatusUnmatched {
		t.Fatalf("status = %q, want unmatched", plan.Changes[0].Status)
	}
	if len(plan.Unmatched()) != 1 {
		t.Fatalf("unmatched = %+v", plan.Unmatched())
	}

	cases := []MoveRule{
		{Pattern: "*", Destination: "${bogus}/"},
		{Pattern: "*", Destination: "../outside"},
		{Pattern: "*", Destination: "missing/"},
	}
	for index, rule := range cases {
		plan, err = PlanMove([]string{source}, MoveOptions{Root: root, Rules: []MoveRule{rule}}, time.Now())
		if err != nil {
			t.Fatalf("case %d: %v", index, err)
		}
		if plan.Changes[0].Status != StatusInvalid {
			t.Fatalf("case %d status = %q, want invalid", index, plan.Changes[0].Status)
		}
	}
}

func TestPlanMoveCollisionPolicies(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	writeFile(t, source, "a")
	writeFile(t, filepath.Join(root, "target", "a.txt"), "b")

	base := MoveOptions{
		Root:  root,
		Rules: []MoveRule{{Pattern: "*", Destination: "target/", CreateDirs: true}},
	}

	abort, err := PlanMove([]string{source}, base, time.Now())
	if err != nil {
		t.Fatalf("abort plan: %v", err)
	}
	if abort.Changes[0].Status != StatusConflict {
		t.Fatalf("abort status = %q", abort.Changes[0].Status)
	}
	if _, err := abort.Apply(false); err == nil {
		t.Fatal("abort applied a conflict")
	}

	base.Policy = MoveSkip
	skip, err := PlanMove([]string{source}, base, time.Now())
	if err != nil {
		t.Fatalf("skip plan: %v", err)
	}
	if skip.Changes[0].Status != StatusSkip {
		t.Fatalf("skip status = %q", skip.Changes[0].Status)
	}
	if result, err := skip.Apply(false); err != nil || len(result.Done) != 0 {
		t.Fatalf("skip apply = %+v, %v", result, err)
	}

	base.Policy = MoveSuffix
	suffix, err := PlanMove([]string{source}, base, time.Now())
	if err != nil {
		t.Fatalf("suffix plan: %v", err)
	}
	if got := filepath.Base(suffix.Changes[0].New); got != "a (2).txt" {
		t.Fatalf("suffix destination = %q", got)
	}

	base.Policy = MoveOverwrite
	overwrite, err := PlanMove([]string{source}, base, time.Now())
	if err != nil {
		t.Fatalf("overwrite plan: %v", err)
	}
	if overwrite.Changes[0].Status != StatusOverwrite || overwrite.Overwrites() != 1 {
		t.Fatalf("overwrite status = %q", overwrite.Changes[0].Status)
	}
	if _, err := overwrite.Apply(false); err == nil {
		t.Fatal("overwrite ran without confirmation")
	}
	result, err := overwrite.Apply(true)
	if err != nil || len(result.Done) != 1 {
		t.Fatalf("confirmed overwrite = %+v, %v", result, err)
	}
}

func TestPlanMoveApplyAndUndo(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	dir := filepath.Join(root, "folder")
	writeFile(t, source, "alpha")
	writeFile(t, filepath.Join(dir, "inner.txt"), "beta")

	plan, err := PlanMove([]string{source, dir}, MoveOptions{
		Root: root,
		Rules: []MoveRule{{
			Pattern: "*", Destination: "1/", CreateDirs: true,
		}},
	}, time.Now())
	if err != nil {
		t.Fatalf("PlanMove: %v", err)
	}
	result, err := plan.Apply(false)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(result.Done) != 2 {
		t.Fatalf("done = %d, want 2", len(result.Done))
	}
	if _, err := os.Stat(filepath.Join(root, "1", "a.txt")); err != nil {
		t.Fatalf("moved file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "1", "folder", "inner.txt")); err != nil {
		t.Fatalf("moved directory missing: %v", err)
	}
	if err := result.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	for _, item := range []string{source, filepath.Join(dir, "inner.txt")} {
		if _, err := os.Stat(item); err != nil {
			t.Fatalf("restore missing %s: %v", item, err)
		}
	}
}

func TestPlanMoveRuleValidation(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	writeFile(t, source, "x")
	cases := []MoveOptions{
		{Root: root},
		{Root: root, Rules: []MoveRule{{Pattern: "", Destination: "x/"}}},
		{Root: root, Rules: []MoveRule{{Pattern: "*", Destination: ""}}},
		{Root: root, Rules: []MoveRule{{Kind: RuleRegex, Pattern: "[", Destination: "x/"}}},
		{Root: root, Rules: []MoveRule{{Kind: RuleGlob, Pattern: "[", Destination: "x/"}}},
	}
	for index, options := range cases {
		if _, err := PlanMove([]string{source}, options, time.Now()); err == nil {
			t.Fatalf("case %d was accepted", index)
		}
	}
}

func TestCopyPathVerifiesTrees(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	writeFile(t, filepath.Join(source, "a.txt"), "alpha")
	writeFile(t, filepath.Join(source, "nested", "b.txt"), "beta")
	destination := filepath.Join(root, "destination")
	if err := copyPath(source, destination); err != nil {
		t.Fatalf("copyPath: %v", err)
	}
	if ok, err := sameTree(source, destination); err != nil || !ok {
		t.Fatalf("sameTree = %v, %v", ok, err)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "nested", "b.txt")); err != nil || string(data) != "beta" {
		t.Fatalf("copied file = %q, %v", data, err)
	}
}

func TestPlanMoveIsInsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "x.txt")
	writeFile(t, outside, "x")
	if _, err := PlanMove([]string{outside}, MoveOptions{
		Root:  root,
		Rules: []MoveRule{{Pattern: "*", Destination: "in/", CreateDirs: true}},
	}, time.Now()); err == nil {
		t.Fatal("outside source was accepted")
	}
}

func TestPlanMoveDuplicateDestinationConflicts(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.txt")
	b := filepath.Join(root, "b.txt")
	writeFile(t, a, "a")
	writeFile(t, b, "b")
	plan, err := PlanMove([]string{a, b}, MoveOptions{
		Root: root,
		Rules: []MoveRule{{
			Kind: RuleRegex, Pattern: `^[ab]`, Destination: "same.txt", CreateDirs: true,
		}},
		Policy: MoveOverwrite,
	}, time.Now())
	if err != nil {
		t.Fatalf("PlanMove: %v", err)
	}
	if plan.Conflicts() == 0 {
		t.Fatalf("shared destination was accepted: %+v", plan.Changes)
	}
}

func TestMovePolicyParsing(t *testing.T) {
	for _, value := range []string{"abort", "skip", "auto-suffix", "overwrite"} {
		if _, err := ParseMovePolicy(value); err != nil {
			t.Fatalf("ParseMovePolicy(%q): %v", value, err)
		}
	}
	if _, err := ParseMovePolicy("explode"); err == nil {
		t.Fatal("bad policy accepted")
	}
	if got, _ := ParseRuleKind("regex"); got != RuleRegex {
		t.Fatalf("kind = %v", got)
	}
	if _, err := ParseRuleKind("fuzzy"); err == nil {
		t.Fatal("bad kind accepted")
	}
}

func TestPlanMoveKeepsNameWithTrailingSeparator(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "photo.jpg")
	writeFile(t, source, "x")
	plan, err := PlanMove([]string{source}, MoveOptions{
		Root:  root,
		Rules: []MoveRule{{Pattern: "*", Destination: "moved/", CreateDirs: true}},
	}, time.Now())
	if err != nil {
		t.Fatalf("PlanMove: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(plan.Changes[0].New), "/moved/photo.jpg") {
		t.Fatalf("destination = %q", plan.Changes[0].New)
	}
}
