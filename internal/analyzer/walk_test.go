package analyzer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func collect(t *testing.T, opts Options) (Result, []Entry, error) {
	t.Helper()
	var entries []Entry
	opts.Visit = func(entry Entry) error {
		entries = append(entries, entry)
		return nil
	}
	result, err := Walk(context.Background(), opts)
	sort.Slice(entries, func(i, j int) bool { return entries[i].RelPath < entries[j].RelPath })
	return result, entries, err
}

func relPaths(entries []Entry) []string {
	paths := make([]string, len(entries))
	for i, entry := range entries {
		paths[i] = entry.RelPath
	}
	return paths
}

func TestWalkSkipsFilesBelowMinFileSize(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "small.txt"), "x")
	writeTestFile(t, filepath.Join(root, "big.txt"), "abcdef")
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	result, entries, err := collect(t, Options{
		Root:        root,
		Workers:     2,
		MinFileSize: 5,
	})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}

	want := []string{"big.txt", "sub"}
	if got := relPaths(entries); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if result.Files != 1 || result.Bytes != 6 {
		t.Fatalf("result = %+v", result)
	}
}

func TestWalkRejectsNegativeMinFileSize(t *testing.T) {
	if _, err := Walk(context.Background(), Options{Root: t.TempDir(), MinFileSize: -1}); err == nil {
		t.Fatal("negative minimum file size was accepted")
	}
}

func TestWalkCollectsTree(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), "abc")
	writeTestFile(t, filepath.Join(root, ".hidden"), "x")
	writeTestFile(t, filepath.Join(root, "sub", "b.log"), "hello")
	if err := os.Mkdir(filepath.Join(root, "sub", "empty"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	var last Progress
	result, entries, err := collect(t, Options{
		Root:    root,
		Workers: 2,
		Progress: func(progress Progress) {
			last = progress
		},
	})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}

	want := []string{".hidden", "a.txt", "sub", "sub/b.log", "sub/empty"}
	if got := relPaths(entries); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if result.Entries != 5 || result.Files != 3 || result.Directories != 2 {
		t.Fatalf("result = %+v", result)
	}
	if result.Bytes != 9 {
		t.Fatalf("bytes = %d, want 9", result.Bytes)
	}
	if last.Entries != result.Entries || last.Files != result.Files {
		t.Fatalf("final progress = %+v, result = %+v", last, result)
	}
}

func TestWalkMaxDepth(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), "a")
	writeTestFile(t, filepath.Join(root, "sub", "b.txt"), "b")
	writeTestFile(t, filepath.Join(root, "sub", "deep", "c.txt"), "c")

	_, depthOne, err := collect(t, Options{Root: root, MaxDepth: 1})
	if err != nil {
		t.Fatalf("Walk depth 1: %v", err)
	}
	if got := relPaths(depthOne); strings.Join(got, ",") != "a.txt,sub" {
		t.Fatalf("depth 1 entries = %v", got)
	}

	_, depthTwo, err := collect(t, Options{Root: root, MaxDepth: 2})
	if err != nil {
		t.Fatalf("Walk depth 2: %v", err)
	}
	if got := strings.Join(relPaths(depthTwo), ","); got != "a.txt,sub,sub/b.txt,sub/deep" {
		t.Fatalf("depth 2 entries = %v", got)
	}
}

func TestWalkFilters(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.log"), "a")
	writeTestFile(t, filepath.Join(root, "b.txt"), "b")
	writeTestFile(t, filepath.Join(root, "skip", "c.log"), "c")
	writeTestFile(t, filepath.Join(root, "keep", "d.log"), "d")

	set, err := filters.FromPatterns([]string{"**/*.log"}, []string{"**/skip/**"}, false)
	if err != nil {
		t.Fatalf("FromPatterns: %v", err)
	}

	result, entries, err := collect(t, Options{Root: root, Filters: set})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if got := strings.Join(relPaths(entries), ","); got != "a.log,keep/d.log" {
		t.Fatalf("entries = %v", got)
	}
	if result.Directories != 0 {
		t.Fatalf("directories = %d, want 0", result.Directories)
	}
}

func TestWalkExcludePrunesDirectory(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "keep", "a.txt"), "a")
	writeTestFile(t, filepath.Join(root, "skip", "b.txt"), "b")

	set, err := filters.FromPatterns(nil, []string{"**/skip/**"}, false)
	if err != nil {
		t.Fatalf("FromPatterns: %v", err)
	}
	_, entries, err := collect(t, Options{Root: root, Filters: set})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	got := strings.Join(relPaths(entries), ",")
	if strings.Contains(got, "skip") {
		t.Fatalf("excluded directory was traversed: %v", got)
	}
	if !strings.Contains(got, "keep/a.txt") {
		t.Fatalf("included file missing: %v", got)
	}
}

func TestWalkVisitorErrorStops(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), "a")
	writeTestFile(t, filepath.Join(root, "b.txt"), "b")

	sentinel := errors.New("stop")
	result, err := Walk(context.Background(), Options{
		Root: root,
		Visit: func(Entry) error {
			return sentinel
		},
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
	if result.Entries > 1 {
		t.Fatalf("visitor kept receiving entries after an error: %d", result.Entries)
	}
}

func TestWalkCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 200; i++ {
		writeTestFile(t, filepath.Join(root, fmt.Sprintf("file-%03d.txt", i)), "x")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result, err := Walk(ctx, Options{
		Root: root,
		Visit: func(Entry) error {
			cancel()
			return nil
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if result.Entries == 0 || result.Entries >= 200 {
		t.Fatalf("entries = %d, want a partial count", result.Entries)
	}
}

func TestWalkRejectsInvalidRoots(t *testing.T) {
	if _, err := Walk(context.Background(), Options{Root: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("Walk accepted a missing root")
	}

	root := t.TempDir()
	file := filepath.Join(root, "a.txt")
	writeTestFile(t, file, "a")
	if _, err := Walk(context.Background(), Options{Root: file}); err == nil {
		t.Fatal("Walk accepted a file as root")
	}
	if _, err := Walk(context.Background(), Options{Root: root, MaxDepth: -1}); err == nil {
		t.Fatal("Walk accepted a negative max depth")
	}
}

func TestWalkSymlinks(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.txt"), "abc")
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink("a.txt", link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	broken := filepath.Join(root, "broken")
	if err := os.Symlink("missing", broken); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	result, entries, err := collect(t, Options{Root: root})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if result.Symlinks != 2 || result.Files != 1 {
		t.Fatalf("result = %+v", result)
	}
	byRel := make(map[string]Entry)
	for _, entry := range entries {
		byRel[entry.RelPath] = entry
	}
	if byRel["link.txt"].Kind != KindSymlink || byRel["link.txt"].LinkTarget != "a.txt" || byRel["link.txt"].LinkBroken {
		t.Fatalf("link entry = %+v", byRel["link.txt"])
	}
	if !byRel["broken"].LinkBroken {
		t.Fatalf("broken entry = %+v", byRel["broken"])
	}
	if result.Bytes != 3 {
		t.Fatalf("bytes = %d, want 3", result.Bytes)
	}

	followed, linkedEntries, err := collect(t, Options{Root: root, FollowSymlinks: true})
	if err != nil {
		t.Fatalf("Walk following links: %v", err)
	}
	byRel = make(map[string]Entry)
	for _, entry := range linkedEntries {
		byRel[entry.RelPath] = entry
	}
	if byRel["link.txt"].Kind != KindFile || byRel["link.txt"].Size != 3 {
		t.Fatalf("followed link = %+v", byRel["link.txt"])
	}
	if !byRel["broken"].LinkBroken {
		t.Fatalf("broken link followed: %+v", byRel["broken"])
	}
	if followed.Files != 2 || followed.Symlinks != 1 {
		t.Fatalf("followed result = %+v", followed)
	}
}

func TestWalkFollowSymlinkDirectoryOnce(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "d", "x.txt"), "x")
	if err := os.Symlink("d", filepath.Join(root, "linkd")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(".", filepath.Join(root, "loop")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, entries, err := collect(t, Options{Root: root, FollowSymlinks: true})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}

	count := 0
	for _, entry := range entries {
		if entry.Name == "x.txt" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("x.txt emitted %d times:\n%v", count, relPaths(entries))
	}
}

func TestKindString(t *testing.T) {
	tests := map[Kind]string{
		KindOther:     "other",
		KindFile:      "file",
		KindDirectory: "directory",
		KindSymlink:   "symlink",
	}
	for kind, want := range tests {
		if got := kind.String(); got != want {
			t.Fatalf("Kind(%d).String() = %q, want %q", kind, got, want)
		}
	}
}

func TestPathErrorFormatting(t *testing.T) {
	err := PathError{Op: "readdir", Path: "/tmp/x", Err: os.ErrPermission}
	if !strings.Contains(err.Error(), "readdir") || !strings.Contains(err.Error(), "/tmp/x") {
		t.Fatalf("unexpected error text: %q", err.Error())
	}
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal("PathError does not unwrap")
	}
}

func TestWalkZeroFiles(t *testing.T) {
	root := t.TempDir()
	var last Progress
	result, entries, err := collect(t, Options{
		Root: root,
		Progress: func(progress Progress) {
			last = progress
		},
	})
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if len(entries) != 0 || result.Entries != 0 {
		t.Fatalf("unexpected entries: %v", entries)
	}
	if last.Entries != 0 {
		t.Fatalf("final progress = %+v", last)
	}
}
