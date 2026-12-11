package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDuplicateRulesValidate(t *testing.T) {
	valid := DuplicateRules{Groups: []DuplicateRuleGroup{{
		Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseName}},
	}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid rules rejected: %v", err)
	}

	cases := []struct {
		name  string
		rules DuplicateRules
		want  string
	}{
		{name: "empty", rules: DuplicateRules{}, want: "at least one group"},
		{name: "empty group", rules: DuplicateRules{Groups: []DuplicateRuleGroup{{}}}, want: "no clauses"},
		{name: "unknown clause", rules: DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{Type: "magic"}},
		}}}, want: "unknown type"},
		{name: "duplicate clause", rules: DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseSize}},
		}}}, want: "repeats clause"},
		{name: "negative sample", rules: DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{Type: ClauseSizeSamples, SampleSize: -1}},
		}}}, want: "sample size"},
		{name: "bad threshold", rules: DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{Type: ClauseMediaNameFuzzy, FuzzyThreshold: 2}},
		}}}, want: "fuzzy threshold"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := test.rules.Validate()
			if err == nil {
				t.Fatal("invalid rules accepted")
			}
			if !contains(err.Error(), test.want) {
				t.Fatalf("error = %q, want %q", err, test.want)
			}
		})
	}
}

func TestDuplicateRulesString(t *testing.T) {
	rules := DuplicateRules{Groups: []DuplicateRuleGroup{
		{Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseName}}},
		{Clauses: []DuplicateClause{{Type: ClauseFullHash}}},
	}}
	if got := rules.String(); got != "size AND name OR full-hash" {
		t.Fatalf("summary = %q", got)
	}
}

func TestLegacyDuplicateRulesMapEveryStrategy(t *testing.T) {
	strategies := []DuplicateStrategy{
		DuplicateBySizeSamples, DuplicateByFullHash, DuplicateByFullBytes,
		DuplicateByName, DuplicateByMediaName, DuplicateByMediaNameFuzzy,
	}
	for _, strategy := range strategies {
		rules := LegacyDuplicateRules(strategy, 1024, 0.8)
		if err := rules.Validate(); err != nil {
			t.Fatalf("%s: %v", strategy, err)
		}
		if len(rules.Groups) != 1 {
			t.Fatalf("%s: groups = %d, want 1", strategy, len(rules.Groups))
		}
	}
}

func TestFindDuplicatesANDGroups(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "alpha", "dup.txt"), "hello")
	writeTestFile(t, filepath.Join(root, "beta", "dup.txt"), "hello")
	writeTestFile(t, filepath.Join(root, "gamma", "dup.txt"), "world")
	writeTestFile(t, filepath.Join(root, "alpha", "other.txt"), "hello")

	result := runDuplicates(t, root, DuplicateOptions{
		MinSize: 1,
		Rules: DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseName}},
		}}},
	})
	if !hasGroup(result.Groups, "alpha/dup.txt", "beta/dup.txt", "gamma/dup.txt") {
		t.Fatalf("AND group missing: %+v", groupPaths(result.Groups))
	}
	if hasGroup(result.Groups, "alpha/other.txt") {
		t.Fatalf("AND group ignored the name clause: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesORGroupsMergeOverlaps(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "alpha", "dup.txt"), "hello")
	writeTestFile(t, filepath.Join(root, "beta", "dup.txt"), "hello")
	writeTestFile(t, filepath.Join(root, "gamma", "dup.txt"), "world")
	writeTestFile(t, filepath.Join(root, "alpha", "other.txt"), "hello")

	result := runDuplicates(t, root, DuplicateOptions{
		MinSize: 1,
		Rules: DuplicateRules{Groups: []DuplicateRuleGroup{
			{Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseName}}},
			{Clauses: []DuplicateClause{{Type: ClauseFullHash}}},
		}},
	})
	want := []string{
		"alpha/dup.txt", "alpha/other.txt", "beta/dup.txt", "gamma/dup.txt",
	}
	if !hasGroup(result.Groups, want...) {
		t.Fatalf("OR groups were not merged: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicatesLegacyEquivalence(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "nested", "b.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "same-name", "c.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "same-name", "a.bin"), "0123456789abcdefghXX")
	writeTestFile(t, filepath.Join(root, "Movie.2020.1080p.mp4"), "high")
	writeTestFile(t, filepath.Join(root, "Movie.2020.720p.mkv"), "low")
	writeTestFile(t, filepath.Join(root, "Show.S01E01.1080p.mkv"), "episode")

	for _, strategy := range []DuplicateStrategy{
		DuplicateBySizeSamples, DuplicateByFullHash, DuplicateByFullBytes,
		DuplicateByName, DuplicateByMediaName, DuplicateByMediaNameFuzzy,
	} {
		t.Run(string(strategy), func(t *testing.T) {
			base := DuplicateOptions{
				Strategy:       strategy,
				SampleSize:     4,
				MinSize:        1,
				FuzzyThreshold: 0.6,
			}
			legacy := runDuplicates(t, root, base)
			base.Rules = LegacyDuplicateRules(strategy, 4, 0.6)
			composed := runDuplicates(t, root, base)
			if !sameGroupPaths(legacy.Groups, composed.Groups) {
				t.Fatalf("exact groups differ:\nlegacy=%v\nrules=%v",
					groupPaths(legacy.Groups), groupPaths(composed.Groups))
			}
			if !sameGroupPaths(legacy.FuzzyGroups, composed.FuzzyGroups) {
				t.Fatalf("fuzzy groups differ:\nlegacy=%v\nrules=%v",
					groupPaths(legacy.FuzzyGroups), groupPaths(composed.FuzzyGroups))
			}
		})
	}
}

func TestRuleEngineReusesDigestsAcrossGroups(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "b.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "c.bin"), sampleBody)
	writeTestFile(t, filepath.Join(root, "unique.bin"), "unique-content")

	entries := []struct {
		name string
		body string
	}{
		{"a.bin", sampleBody}, {"b.bin", sampleBody}, {"c.bin", sampleBody},
	}
	candidates := make([]duplicateCandidate, 0, len(entries))
	for _, item := range entries {
		path := filepath.Join(root, item.name)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		candidates = append(candidates, duplicateCandidate{entry: Entry{
			Path:    path,
			RelPath: item.name,
			Name:    item.name,
			Kind:    KindFile,
			Size:    info.Size(),
		}})
	}
	_ = os.WriteFile(filepath.Join(root, "unique.bin"), []byte("unique-content"), 0o644)

	rules := DuplicateRules{Groups: []DuplicateRuleGroup{
		{Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseName}}},
		{Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseSizeSamples, SampleSize: 4}}},
		{Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseFullHash}}},
	}}
	engine := newRuleEngine(context.Background(), candidates, 2, nil, DuplicateOptions{SampleSize: 4})

	// Cheap-only rules must not touch the digest caches.
	_, _, _, err := engine.run(DuplicateRules{Groups: []DuplicateRuleGroup{{
		Clauses: []DuplicateClause{{Type: ClauseSize}, {Type: ClauseName}},
	}}})
	if err != nil {
		t.Fatalf("cheap run: %v", err)
	}
	for index, done := range engine.hashCache.done {
		if done {
			t.Fatalf("file %d was hashed by a name-only rule", index)
		}
	}
	if len(engine.sampleCaches) != 0 {
		t.Fatalf("sample cache was filled by a name-only rule")
	}

	if _, _, _, err := engine.run(rules); err != nil {
		t.Fatalf("digest run: %v", err)
	}
	cache := engine.sampleCaches[4]
	if cache == nil {
		t.Fatal("sample cache was not populated")
	}
	cached := countDone(cache.done)
	if cached != len(candidates) {
		t.Fatalf("sample hashes = %d, want %d", cached, len(candidates))
	}

	// Removing a file after the first run proves the second run reuses the
	// cached digests instead of reading the file again.
	if err := os.Remove(filepath.Join(root, "a.bin")); err != nil {
		t.Fatal(err)
	}
	_, _, errs, err := engine.run(rules)
	if err != nil {
		t.Fatalf("cached run: %v", err)
	}
	if len(errs) != 0 {
		t.Fatalf("cached run re-read files: %+v", errs)
	}
	if got := countDone(cache.done); got != cached {
		t.Fatalf("cache grew from %d to %d entries", cached, got)
	}
}

func contains(text, want string) bool {
	return len(want) == 0 || (len(text) >= len(want) && indexOf(text, want) >= 0)
}

func indexOf(text, want string) int {
	for i := 0; i+len(want) <= len(text); i++ {
		if text[i:i+len(want)] == want {
			return i
		}
	}
	return -1
}

func countDone(done []bool) int {
	total := 0
	for _, value := range done {
		if value {
			total++
		}
	}
	return total
}

func sameGroupPaths(left, right []DuplicateGroup) bool {
	leftPaths := groupPaths(left)
	rightPaths := groupPaths(right)
	if len(leftPaths) != len(rightPaths) {
		return false
	}
	for index := range leftPaths {
		if len(leftPaths[index]) != len(rightPaths[index]) {
			return false
		}
		for file := range leftPaths[index] {
			if leftPaths[index][file] != rightPaths[index][file] {
				return false
			}
		}
	}
	return true
}
