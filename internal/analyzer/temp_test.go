package analyzer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

func runTempScan(t *testing.T, root string, options TempOptions) TempResult {
	t.Helper()
	options.Root = root
	result, err := FindTempFiles(context.Background(), options)
	if err != nil {
		t.Fatalf("FindTempFiles: %v", err)
	}
	return result
}

func tempGroup(result TempResult, category TempCategory) []string {
	var paths []string
	for _, group := range result.Groups {
		if group.Category != category {
			continue
		}
		for _, item := range group.Items {
			paths = append(paths, item.RelPath)
		}
	}
	return paths
}

func TestFindTempFilesCategories(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "keep.txt"), "keep")
	writeTestFile(t, filepath.Join(root, "draft.tmp"), "temp")
	writeTestFile(t, filepath.Join(root, "backup.bak"), "backup")
	writeTestFile(t, filepath.Join(root, "custom.keepme"), "custom")
	writeTestFile(t, filepath.Join(root, "empty.txt"), "")
	if err := os.Mkdir(filepath.Join(root, "empty-dir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeTestFile(t, filepath.Join(root, "full-dir", "child.txt"), "child")

	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "broken-link")); err != nil {
		t.Logf("symlinks unavailable: %v", err)
	}

	result := runTempScan(t, root, TempOptions{
		Workers:            2,
		UseBuiltinPatterns: true,
		Patterns:           []string{"*.keepme"},
	})

	if got := tempGroup(result, TempPatternFiles); strings.Join(got, ",") != "backup.bak,custom.keepme,draft.tmp" {
		t.Fatalf("pattern group = %v", got)
	}
	if got := tempGroup(result, TempEmptyFiles); strings.Join(got, ",") != "empty.txt" {
		t.Fatalf("empty files = %v", got)
	}
	if got := tempGroup(result, TempEmptyDirectories); strings.Join(got, ",") != "empty-dir" {
		t.Fatalf("empty dirs = %v", got)
	}
	if _, err := os.Lstat(filepath.Join(root, "broken-link")); err == nil {
		if got := tempGroup(result, TempBrokenSymlinks); strings.Join(got, ",") != "broken-link" {
			t.Fatalf("broken links = %v", got)
		}
	}
	if result.Items != int64(len(tempGroup(result, TempPatternFiles))+len(tempGroup(result, TempEmptyFiles))+len(tempGroup(result, TempEmptyDirectories))+len(tempGroup(result, TempBrokenSymlinks))) {
		t.Fatalf("items = %d, groups = %+v", result.Items, result.Groups)
	}
}

func TestFindTempFilesUserPatternsOnly(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.tmp"), "x")
	writeTestFile(t, filepath.Join(root, "b.keepme"), "x")

	result := runTempScan(t, root, TempOptions{Patterns: []string{"*.keepme"}})
	if got := tempGroup(result, TempPatternFiles); strings.Join(got, ",") != "b.keepme" {
		t.Fatalf("pattern group = %v", got)
	}
}

func TestFindTempFilesRejectsInvalidPattern(t *testing.T) {
	if _, err := FindTempFiles(context.Background(), TempOptions{
		Root:     t.TempDir(),
		Patterns: []string{"["},
	}); err == nil {
		t.Fatal("invalid pattern was accepted")
	}
}

func TestFindTempFilesProgressPhases(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.tmp"), "x")
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	var phases = make(map[TempPhase]bool)
	result := runTempScan(t, root, TempOptions{
		UseBuiltinPatterns: true,
		Progress: func(progress TempProgress) {
			phases[progress.Phase] = true
		},
	})
	if !phases[TempScanning] || !phases[TempChecking] || !phases[TempDone] {
		t.Fatalf("phases = %+v", phases)
	}
	if result.Items != 2 {
		t.Fatalf("items = %d, want 2", result.Items)
	}
}

func TestMatchTempPatterns(t *testing.T) {
	entry := Entry{Name: "Photo.TMP", RelPath: "photos/Photo.TMP"}
	if pattern, ok := matchTempPatterns(BuiltinTempPatterns, entry, true); !ok || pattern != "*.tmp" {
		t.Fatalf("case-insensitive match = %q, %v", pattern, ok)
	}
	if _, ok := matchTempPatterns(BuiltinTempPatterns, entry, false); ok {
		t.Fatal("case-sensitive match accepted Photo.TMP")
	}

	entry = Entry{Name: "draft.tmp", RelPath: "deep/draft.tmp"}
	if pattern, ok := matchTempPatterns([]string{"deep/*.tmp"}, entry, false); !ok || pattern != "deep/*.tmp" {
		t.Fatalf("relative path match = %q, %v", pattern, ok)
	}
}

func TestTempItemDetectsKind(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".git", "HEAD"), "x")
	if err := os.MkdirAll(filepath.Join(dir, ".git", "objects"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	item := tempItem(Entry{Path: dir, Name: ".git", Kind: KindDirectory}, "")
	if item.Kind != special.Git {
		t.Fatalf("kind = %q, want %q", item.Kind, special.Git)
	}
}
