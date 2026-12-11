package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOverviewFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func overviewTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeOverviewFile(t, filepath.Join(root, "a.go"), "package a\n")
	writeOverviewFile(t, filepath.Join(root, "b.go"), "package a\n")
	writeOverviewFile(t, filepath.Join(root, "notes.txt"), "hello")
	writeOverviewFile(t, filepath.Join(root, "junk.tmp"), "tmp")
	writeOverviewFile(t, filepath.Join(root, "empty.txt"), "")
	writeOverviewFile(t, filepath.Join(root, "project", "go.mod"), "module x\n")
	writeOverviewFile(t, filepath.Join(root, "node_modules", "dep.js"), strings.Repeat("x", 20))
	if err := os.Mkdir(filepath.Join(root, "emptydir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return root
}

func TestAnalyzeOverviewAggregatesFinders(t *testing.T) {
	root := overviewTree(t)
	result, err := AnalyzeOverview(context.Background(), OverviewOptions{
		Root:       root,
		TopN:       2,
		Strategy:   DuplicateBySizeSamples,
		SampleSize: 4,
		MinSize:    0,
		TempPatterns: []string{
			"*.tmp",
		},
	})
	if err != nil {
		t.Fatalf("AnalyzeOverview: %v", err)
	}

	if result.Files != 7 {
		t.Fatalf("files = %d, want 7", result.Files)
	}
	if result.Directories != 3 {
		t.Fatalf("directories = %d, want 3", result.Directories)
	}
	if result.EmptyFiles != 1 {
		t.Fatalf("empty files = %d, want 1", result.EmptyFiles)
	}
	if result.EmptyDirs != 1 {
		t.Fatalf("empty dirs = %d, want 1", result.EmptyDirs)
	}
	if result.BrokenLinks != 0 {
		t.Fatalf("broken links = %d, want 0", result.BrokenLinks)
	}
	if len(result.Largest) != 2 {
		t.Fatalf("largest = %d rows, want 2", len(result.Largest))
	}
	if result.Largest[0].Size != 20 {
		t.Fatalf("largest file = %+v, want 20 bytes", result.Largest[0])
	}
	if len(result.Types) == 0 || result.Types[0].Extension != "go" {
		t.Fatalf("types = %+v, want go first", result.Types)
	}

	if result.Duplicates.Groups != 1 || result.Duplicates.Files != 2 {
		t.Fatalf("duplicates = %+v", result.Duplicates)
	}
	if result.Duplicates.Wasted != int64(len("package a\n")) {
		t.Fatalf("wasted = %d", result.Duplicates.Wasted)
	}

	if result.Temp.Patterns != 1 {
		t.Fatalf("temp patterns = %d, want 1", result.Temp.Patterns)
	}
	if result.Temp.Empty != 1 || result.Temp.Dirs != 1 {
		t.Fatalf("temp summary = %+v", result.Temp)
	}

	kinds := make(map[string]OverviewSpecial, len(result.Specials))
	for _, item := range result.Specials {
		kinds[string(item.Kind)] = item
	}
	if _, ok := kinds["go"]; !ok {
		t.Fatalf("go module not detected: %+v", result.Specials)
	}
	if node, ok := kinds["node-modules"]; !ok || node.Bytes != 20 {
		t.Fatalf("node_modules = %+v", result.Specials)
	}
	if result.Duration <= 0 {
		t.Fatal("duration was not measured")
	}
}

func TestAnalyzeOverviewReportsProgress(t *testing.T) {
	root := overviewTree(t)
	phases := make(map[string]bool)
	result, err := AnalyzeOverview(context.Background(), OverviewOptions{
		Root:       root,
		TopN:       1,
		Strategy:   DuplicateBySizeSamples,
		SampleSize: 4,
		Progress: func(progress OverviewProgress) {
			phases[progress.Phase] = true
			if progress.Total != 4 {
				t.Fatalf("total stages = %d, want 4", progress.Total)
			}
		},
	})
	if err != nil {
		t.Fatalf("AnalyzeOverview: %v", err)
	}
	if result.Files == 0 {
		t.Fatal("no files were scanned")
	}
	for _, phase := range []string{"files", "duplicates", "temp", "special", "done"} {
		if !phases[phase] {
			t.Fatalf("phase %q was never reported: %v", phase, phases)
		}
	}
}

func TestAnalyzeOverviewCancellation(t *testing.T) {
	root := overviewTree(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AnalyzeOverview(ctx, OverviewOptions{Root: root}); err == nil {
		t.Fatal("cancelled scan returned no error")
	}
}

func TestAnalyzeOverviewEmptyTree(t *testing.T) {
	root := t.TempDir()
	result, err := AnalyzeOverview(context.Background(), OverviewOptions{Root: root})
	if err != nil {
		t.Fatalf("AnalyzeOverview: %v", err)
	}
	if result.Files != 0 || result.Directories != 0 || result.Bytes != 0 {
		t.Fatalf("empty tree result = %+v", result)
	}
	if len(result.Types) != 0 || len(result.Largest) != 0 || len(result.Specials) != 0 {
		t.Fatalf("empty tree lists = %+v", result)
	}
	if result.Duplicates.Groups != 0 || result.Temp.Items != 0 {
		t.Fatalf("empty tree summaries = %+v / %+v", result.Duplicates, result.Temp)
	}
}
