package analyzer

import (
	"path/filepath"
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
)

func TestAnalyzeTypesAggregatesByExtension(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.go"), "12345")
	writeTestFile(t, filepath.Join(root, "nested", "b.go"), "12")
	writeTestFile(t, filepath.Join(root, "c.txt"), "1234567890")
	writeTestFile(t, filepath.Join(root, "Makefile"), "1")
	writeTestFile(t, filepath.Join(root, ".gitignore"), "ignored")

	stats, err := AnalyzeTypes(t.Context(), Options{Root: root})
	if err != nil {
		t.Fatalf("AnalyzeTypes: %v", err)
	}
	if stats.TotalFiles != 5 || stats.TotalBytes != 25 {
		t.Fatalf("totals = %d files, %d bytes", stats.TotalFiles, stats.TotalBytes)
	}

	byExtension := make(map[string]TypeStat, len(stats.Types))
	for _, stat := range stats.Types {
		byExtension[stat.Extension] = stat
	}
	if got := byExtension["go"]; got.Count != 2 || got.Bytes != 7 {
		t.Fatalf("go = %+v", got)
	}
	if got := byExtension["txt"]; got.Count != 1 || got.Bytes != 10 {
		t.Fatalf("txt = %+v", got)
	}
	if got := byExtension[ExtensionNone]; got.Count != 2 || got.Bytes != 8 {
		t.Fatalf("no extension = %+v", got)
	}
	if stats.Types[0].Extension != "txt" {
		t.Fatalf("types are not sorted by size: %+v", stats.Types)
	}
}

func TestAnalyzeTypesPercentages(t *testing.T) {
	stats := TypeStatistics{
		Types: []TypeStat{
			{Extension: "a", Count: 1, Bytes: 1},
			{Extension: "b", Count: 1, Bytes: 1},
			{Extension: "c", Count: 1, Bytes: 1},
		},
		TotalFiles: 3,
		TotalBytes: 3,
	}
	for index := range stats.Types {
		stats.Types[index].CountPercent = percentOf(stats.Types[index].Count, stats.TotalFiles)
		stats.Types[index].SizePercent = percentOf(stats.Types[index].Bytes, stats.TotalBytes)
	}
	if got := stats.Types[0].CountPercent; got != 33.3 {
		t.Fatalf("count percent = %v, want 33.3", got)
	}
	if got := percentOf(2, 3); got != 66.7 {
		t.Fatalf("66.7 rounding = %v", got)
	}
	if got := percentOf(1, 16); got != 6.3 {
		t.Fatalf("6.3 rounding = %v", got)
	}
	if got := percentOf(1, 0); got != 0 {
		t.Fatalf("zero total = %v", got)
	}
}

func TestAnalyzeTypesHonoursFiltersAndDepth(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "keep.go"), "12")
	writeTestFile(t, filepath.Join(root, "nested", "deep.txt"), "12345")
	set, err := filters.New([]filters.Rule{{Extensions: []string{".go"}}}, nil, false)
	if err != nil {
		t.Fatalf("filters: %v", err)
	}

	stats, err := AnalyzeTypes(t.Context(), Options{
		Root:     root,
		MaxDepth: 1,
		Filters:  set,
	})
	if err != nil {
		t.Fatalf("AnalyzeTypes: %v", err)
	}
	if stats.TotalFiles != 1 {
		t.Fatalf("depth filter did not apply: %+v", stats.Types)
	}
}

func TestTypeLabel(t *testing.T) {
	tests := map[string]string{
		"file.GO":     "go",
		"archive.tar": "tar",
		"Makefile":    ExtensionNone,
		".gitignore":  ExtensionNone,
		".env.local":  "local",
		"trailing.":   ExtensionNone,
		"UPPER.MP4":   "mp4",
	}
	for name, want := range tests {
		if got := TypeLabel(name); got != want {
			t.Fatalf("TypeLabel(%q) = %q, want %q", name, got, want)
		}
	}
}
