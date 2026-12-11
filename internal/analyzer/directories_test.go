package analyzer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, root string, files map[string]string, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	for name, body := range files {
		writeTestFile(t, filepath.Join(root, name), body)
	}
}

func directoryGroupPaths(result DuplicateResult) [][]string {
	out := make([][]string, 0, len(result.DirectoryGroups))
	for _, group := range result.DirectoryGroups {
		paths := make([]string, 0, len(group.Copies))
		for _, copyEntry := range group.Copies {
			paths = append(paths, copyEntry.RelPath)
		}
		out = append(out, paths)
	}
	return out
}

func hasDirectoryGroup(result DuplicateResult, want ...string) bool {
	for _, paths := range directoryGroupPaths(result) {
		if len(paths) != len(want) {
			continue
		}
		matched := 0
		for _, path := range paths {
			for _, expected := range want {
				if path == expected {
					matched++
					break
				}
			}
		}
		if matched == len(want) {
			return true
		}
	}
	return false
}

func directoryOptions(scope DuplicateScope) DuplicateOptions {
	return DuplicateOptions{
		Strategy:   DuplicateBySizeSamples,
		SampleSize: 4,
		Scope:      scope,
	}
}

func TestFindDuplicateDirectoriesIdenticalTrees(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"album-a/photo.jpg":     "photo-bytes",
		"album-a/sub/notes.txt": "notes",
		"album-b/photo.jpg":     "photo-bytes",
		"album-b/sub/notes.txt": "notes",
	})

	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if !hasDirectoryGroup(result, "album-a", "album-b") {
		t.Fatalf("identical trees not grouped: %v", directoryGroupPaths(result))
	}
	group := result.DirectoryGroups[0]
	if group.Files != 2 || group.Directories != 1 || group.Size != int64(len("photo-bytes")+len("notes")) {
		t.Fatalf("group stats = %+v", group)
	}
	if group.Wasted != group.Size {
		t.Fatalf("wasted = %d, want %d", group.Wasted, group.Size)
	}
	if len(group.Nested) != 2 {
		t.Fatalf("nested = %+v", group.Nested)
	}
	if len(result.Groups) != 0 {
		t.Fatalf("directory scope reported file groups: %+v", groupPaths(result.Groups))
	}
}

func TestFindDuplicateDirectoriesChangedByte(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/file.bin": "0123456789abcdefghij",
		"b/file.bin": "0123456789abcdefghXX",
	})
	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if len(result.DirectoryGroups) != 0 {
		t.Fatalf("differing trees grouped: %v", directoryGroupPaths(result))
	}
}

func TestFindDuplicateDirectoriesRenamedFile(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/file.bin":  "same",
		"b/other.bin": "same",
	})
	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if len(result.DirectoryGroups) != 0 {
		t.Fatalf("renamed file still matched: %v", directoryGroupPaths(result))
	}
}

func TestFindDuplicateDirectoriesExtraFile(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/file.bin":  "same",
		"b/file.bin":  "same",
		"b/extra.bin": "extra",
	})
	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if len(result.DirectoryGroups) != 0 {
		t.Fatalf("extra file still matched: %v", directoryGroupPaths(result))
	}
}

func TestFindDuplicateDirectoriesEmptyTrees(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, nil, "empty-a", "empty-b")
	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if !hasDirectoryGroup(result, "empty-a", "empty-b") {
		t.Fatalf("empty directories not grouped: %v", directoryGroupPaths(result))
	}
	group := result.DirectoryGroups[0]
	if group.Entries() != 0 || group.Wasted != 0 {
		t.Fatalf("empty group = %+v", group)
	}
}

func TestFindDuplicateDirectoriesSymlinks(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, nil, "a", "b")
	if err := os.Symlink("target-a", filepath.Join(root, "a", "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("target-a", filepath.Join(root, "b", "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if !hasDirectoryGroup(result, "a", "b") {
		t.Fatalf("same symlinks not grouped: %v", directoryGroupPaths(result))
	}

	root = t.TempDir()
	writeTree(t, root, nil, "a", "b")
	if err := os.Symlink("target-a", filepath.Join(root, "a", "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink("target-b", filepath.Join(root, "b", "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	result = runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if len(result.DirectoryGroups) != 0 {
		t.Fatalf("different symlink targets grouped: %v", directoryGroupPaths(result))
	}
}

func TestFindDuplicateDirectoriesSuppressNestedMatches(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"one/inner/file.bin": "content",
		"two/inner/file.bin": "content",
	})
	result := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if !hasDirectoryGroup(result, "one", "two") {
		t.Fatalf("parent trees not grouped: %v", directoryGroupPaths(result))
	}
	if hasDirectoryGroup(result, "one/inner", "two/inner") {
		t.Fatalf("nested match was also reported: %v", directoryGroupPaths(result))
	}

	// Make the parents differ so the nested trees are the only match.
	writeTestFile(t, filepath.Join(root, "one", "unique.bin"), "unique")
	result = runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if hasDirectoryGroup(result, "one", "two") {
		t.Fatalf("differing parents were grouped: %v", directoryGroupPaths(result))
	}
	if !hasDirectoryGroup(result, "one/inner", "two/inner") {
		t.Fatalf("nested trees not grouped after parents differ: %v", directoryGroupPaths(result))
	}
}

func TestFindDuplicateDirectoriesSmallestFileStillCounts(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/big.bin": "big-content",
		"a/tiny":    "one",
		"b/big.bin": "big-content",
		"b/tiny":    "two",
	})
	options := directoryOptions(DuplicateScopeDirectories)
	options.MinSize = 1024
	result := runDuplicates(t, root, options)
	if len(result.DirectoryGroups) != 0 {
		t.Fatalf("small differing file was ignored: %v", directoryGroupPaths(result))
	}
	if result.Candidates != 0 {
		t.Fatalf("candidates = %d, want 0 with a 1 KiB minimum", result.Candidates)
	}
}

func TestFindDuplicateScopes(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a/file.bin":        "content",
		"b/file.bin":        "content",
		"c/other.bin":       "content",
		"outside/file.bin":  "other-content",
		"outside2/file.bin": "other-content",
		"x.bin":             "root-content",
		"y.bin":             "root-content",
	})

	files := runDuplicates(t, root, directoryOptions(DuplicateScopeFiles))
	if len(files.DirectoryGroups) != 0 {
		t.Fatal("file scope reported directory groups")
	}
	if !hasGroup(files.Groups, "a/file.bin", "b/file.bin", "c/other.bin") {
		t.Fatalf("file groups = %v", groupPaths(files.Groups))
	}

	dirs := runDuplicates(t, root, directoryOptions(DuplicateScopeDirectories))
	if len(dirs.Groups) != 0 {
		t.Fatal("directory scope reported file groups")
	}
	if !hasDirectoryGroup(dirs, "a", "b") {
		t.Fatalf("directory groups = %v", directoryGroupPaths(dirs))
	}

	both := runDuplicates(t, root, directoryOptions(DuplicateScopeBoth))
	if len(both.Groups) == 0 || len(both.DirectoryGroups) == 0 {
		t.Fatalf("both scope = %d file groups, %d directory groups", len(both.Groups), len(both.DirectoryGroups))
	}
	for _, group := range both.Groups {
		for _, file := range group.Files {
			if strings.HasPrefix(file.RelPath, "a/") || strings.HasPrefix(file.RelPath, "b/") {
				t.Fatalf("directory member %q repeated in a file group", file.RelPath)
			}
		}
	}
}

func TestDuplicateScopeParsing(t *testing.T) {
	for _, value := range []string{"files", "directories", "both"} {
		if _, err := ParseDuplicateScope(value); err != nil {
			t.Fatalf("%s: %v", value, err)
		}
	}
	if _, err := ParseDuplicateScope("everything"); err == nil {
		t.Fatal("unknown scope accepted")
	}
}
