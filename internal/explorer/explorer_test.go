package explorer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestReadDirFiltersHidden(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "visible.txt"), "hello")
	write(t, filepath.Join(root, ".hidden.txt"), "secret")
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	entries, err := ReadDir(root, false)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	for _, entry := range entries {
		if entry.Name == ".hidden.txt" {
			t.Fatal("hidden file leaked into the listing")
		}
	}

	entries, err = ReadDir(root, true)
	if err != nil {
		t.Fatalf("ReadDir with hidden: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("entries with hidden = %d, want 3", len(entries))
	}
}

func TestReadDirReportsBrokenSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	entries, err := ReadDir(root, true)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	if !entries[0].IsSymlink || !entries[0].Broken {
		t.Fatalf("entry = %+v", entries[0])
	}
	if got := TypeLabel(entries[0]); got != "link!" {
		t.Fatalf("label = %q", got)
	}
}

func TestReadDirDetectsSpecialKind(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "repo", ".git", "HEAD"), "ref: refs/heads/main\n")
	if err := os.MkdirAll(filepath.Join(root, "repo", ".git", "objects"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	write(t, filepath.Join(root, "venv", "pyvenv.cfg"), "home = /usr/bin\n")
	write(t, filepath.Join(root, "app", "package.json"), `{"name":"app"}`)

	entries, err := ReadDir(root, true)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	kinds := make(map[string]special.Kind, len(entries))
	for _, entry := range entries {
		kinds[entry.Name] = entry.Kind
	}
	if kinds["repo"] != special.Git {
		t.Fatalf("repo kind = %q", kinds["repo"])
	}
	if kinds["venv"] != special.PythonVenv {
		t.Fatalf("venv kind = %q", kinds["venv"])
	}
	if kinds["app"] != special.NodeProject {
		t.Fatalf("app kind = %q", kinds["app"])
	}
}

func TestSortKeepsDirectoriesFirst(t *testing.T) {
	now := time.Now()
	entries := []Entry{
		{Name: "b.txt", Size: 20, ModTime: now},
		{Name: "a.txt", Size: 10, ModTime: now.Add(-time.Hour)},
		{Name: "z-dir", IsDir: true},
		{Name: "a-dir", IsDir: true},
	}

	Sort(entries, SortName, false)
	want := []string{"a-dir", "z-dir", "a.txt", "b.txt"}
	for index, name := range want {
		if entries[index].Name != name {
			t.Fatalf("name order = %+v", entries)
		}
	}

	Sort(entries, SortSize, false)
	want = []string{"a-dir", "z-dir", "a.txt", "b.txt"}
	for index, name := range want {
		if entries[index].Name != name {
			t.Fatalf("size order = %+v", entries)
		}
	}

	Sort(entries, SortSize, true)
	if entries[0].Name != "a-dir" || entries[1].Name != "z-dir" {
		t.Fatalf("directories moved: %+v", entries)
	}
	if entries[2].Name != "b.txt" || entries[3].Name != "a.txt" {
		t.Fatalf("descending size order = %+v", entries)
	}

	Sort(entries, SortModified, false)
	if entries[2].Name != "a.txt" || entries[3].Name != "b.txt" {
		t.Fatalf("modified order = %+v", entries)
	}
}

func TestTypeLabel(t *testing.T) {
	tests := map[string]Entry{
		"dir":  {IsDir: true},
		"link": {IsSymlink: true},
		"TXT":  {Name: "notes.txt"},
		"file": {Name: "README"},
	}
	for want, entry := range tests {
		if got := TypeLabel(entry); got != want {
			t.Fatalf("TypeLabel(%+v) = %q, want %q", entry, got, want)
		}
	}
}

func TestParentAndSortCycle(t *testing.T) {
	parent, ok := Parent(filepath.Join(t.TempDir(), "child"))
	if !ok || filepath.Base(parent) == "child" {
		t.Fatalf("Parent = %q, %v", parent, ok)
	}
	if _, ok := Parent(filepath.VolumeName(parent) + string(filepath.Separator)); ok {
		t.Fatal("filesystem root reported a parent")
	}

	if SortName.Next() != SortSize || SortSize.Next() != SortModified || SortModified.Next() != SortName {
		t.Fatal("sort cycle is wrong")
	}
}

func TestSortByUsesProvidedSizes(t *testing.T) {
	entries := []Entry{
		{Name: "small", IsDir: true, Size: 0},
		{Name: "large", IsDir: true, Size: 0},
	}
	sizes := map[string]int64{"small": 10, "large": 900}
	SortBy(entries, SortSize, false, func(entry Entry) int64 { return sizes[entry.Name] })

	if entries[0].Name != "small" || entries[1].Name != "large" {
		t.Fatalf("order = %s, %s", entries[0].Name, entries[1].Name)
	}
}
