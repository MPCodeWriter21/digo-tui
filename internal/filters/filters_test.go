package filters

import (
	"path/filepath"
	"testing"
	"time"
)

func target(rel string, isDir bool, size int64, modTime time.Time) Target {
	return Target{
		Path:    filepath.Join("/root", filepath.FromSlash(rel)),
		RelPath: rel,
		Size:    size,
		ModTime: modTime,
		IsDir:   isDir,
	}
}

func TestRuleValidate(t *testing.T) {
	tests := []struct {
		name string
		rule Rule
		ok   bool
	}{
		{name: "empty", rule: Rule{}, ok: true},
		{name: "pattern", rule: Rule{Pattern: "**/*.log"}, ok: true},
		{name: "bad pattern", rule: Rule{Pattern: "[bad"}, ok: false},
		{name: "extension", rule: Rule{Extensions: []string{"log", ".txt"}}, ok: true},
		{name: "empty extension", rule: Rule{Extensions: []string{"."}}, ok: false},
		{name: "negative min", rule: Rule{MinSize: -1}, ok: false},
		{name: "negative max", rule: Rule{MaxSize: -1}, ok: false},
		{name: "min above max", rule: Rule{MinSize: 10, MaxSize: 5}, ok: false},
		{name: "time order", rule: Rule{ModifiedAfter: time.Unix(10, 0), ModifiedBefore: time.Unix(10, 0)}, ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.rule.Validate()
			if test.ok && err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if !test.ok && err == nil {
				t.Fatal("Validate accepted an invalid rule")
			}
		})
	}
}

func TestPatternMatchesBaseNameAndRelativePath(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		rel     string
		want    bool
	}{
		{name: "base match at depth", pattern: "*.log", rel: "deep/a.log", want: true},
		{name: "base miss", pattern: "*.log", rel: "deep/a.txt", want: false},
		{name: "relative path", pattern: "deep/*.log", rel: "deep/a.log", want: true},
		{name: "relative path is anchored", pattern: "deep/*.log", rel: "other/deep/a.log", want: false},
		{name: "doublestar", pattern: "**/*.log", rel: "deep/er/a.log", want: true},
		{name: "brace alternatives", pattern: "**/*.{log,txt}", rel: "a.txt", want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			set, err := FromPatterns([]string{test.pattern}, nil, false)
			if err != nil {
				t.Fatalf("FromPatterns: %v", err)
			}
			if got := set.Allows(target(test.rel, false, 1, time.Time{})); got != test.want {
				t.Fatalf("Allows = %v, want %v", got, test.want)
			}
		})
	}
}

func TestCaseInsensitive(t *testing.T) {
	set, err := FromPatterns([]string{"**/*.LOG"}, nil, true)
	if err != nil {
		t.Fatalf("FromPatterns: %v", err)
	}
	if !set.Allows(target("dir/a.log", false, 1, time.Time{})) {
		t.Fatal("case-insensitive pattern did not match")
	}

	sensitive, err := FromPatterns([]string{"**/*.LOG"}, nil, false)
	if err != nil {
		t.Fatalf("FromPatterns: %v", err)
	}
	if sensitive.Allows(target("dir/a.log", false, 1, time.Time{})) {
		t.Fatal("case-sensitive pattern matched lower-case name")
	}
}

func TestExcludeWins(t *testing.T) {
	set, err := New(
		[]Rule{{Pattern: "**/*.log"}},
		[]Rule{{Pattern: "**/skip/**"}},
		false,
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if set.Allows(target("skip/a.log", false, 1, time.Time{})) {
		t.Fatal("excluded path was allowed")
	}
	if !set.Allows(target("keep/a.log", false, 1, time.Time{})) {
		t.Fatal("included path was rejected")
	}
	if !set.Included(target("keep/a.log", false, 1, time.Time{})) {
		t.Fatal("included path not included")
	}
}

func TestExtensions(t *testing.T) {
	set, err := New([]Rule{{Extensions: []string{"log", ".TXT"}}}, nil, false)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !set.Allows(target("a.log", false, 1, time.Time{})) {
		t.Fatal("log extension did not match")
	}
	if !set.Allows(target("b.txt", false, 1, time.Time{})) {
		t.Fatal("txt extension did not match")
	}
	if set.Allows(target("c.md", false, 1, time.Time{})) {
		t.Fatal("md extension matched")
	}
}

func TestSizeAndAge(t *testing.T) {
	now := time.Now()
	old := now.Add(-48 * time.Hour)
	set, err := New([]Rule{{
		MinSize:        10,
		MaxSize:        100,
		ModifiedAfter:  now.Add(-24 * time.Hour),
		ModifiedBefore: now.Add(time.Hour),
	}}, nil, false)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	tests := []struct {
		name string
		t    Target
		want bool
	}{
		{name: "inside", t: target("a.log", false, 50, now), want: true},
		{name: "too small", t: target("a.log", false, 5, now), want: false},
		{name: "too large", t: target("a.log", false, 500, now), want: false},
		{name: "too old", t: target("a.log", false, 50, old), want: false},
		{name: "directory", t: target("dir", true, 50, now), want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := set.Allows(test.t); got != test.want {
				t.Fatalf("Allows = %v, want %v", got, test.want)
			}
		})
	}
}

func TestEmptySetAllowsEverything(t *testing.T) {
	var set Set
	if !set.Allows(target("anything", false, 0, time.Time{})) {
		t.Fatal("empty set rejected a target")
	}
	if set.Prunes(target("dir", true, 0, time.Time{})) {
		t.Fatal("empty set pruned a directory")
	}
}

func TestPrunesOnlyExcludedDirectories(t *testing.T) {
	set, err := FromPatterns(nil, []string{"**/node_modules/**"}, false)
	if err != nil {
		t.Fatalf("FromPatterns: %v", err)
	}
	if !set.Prunes(target("app/node_modules", true, 0, time.Time{})) {
		t.Fatal("excluded directory was not pruned")
	}
	if set.Prunes(target("app/src", true, 0, time.Time{})) {
		t.Fatal("allowed directory was pruned")
	}
	if set.Prunes(target("app/node_modules/a.js", false, 0, time.Time{})) {
		t.Fatal("file was pruned as a directory")
	}
}

func TestFromPatternsRejectsBadPattern(t *testing.T) {
	if _, err := FromPatterns([]string{"[bad"}, nil, false); err == nil {
		t.Fatal("FromPatterns accepted an invalid pattern")
	}
}
