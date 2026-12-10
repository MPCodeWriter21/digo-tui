//go:build linux

package trash

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxTrashSpec(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	dataHome := filepath.Join(root, "data")
	t.Setenv("XDG_DATA_HOME", dataHome)

	source := filepath.Join(root, "folder with space", "note.txt")
	writeFile(t, source, "hello trash")

	result, err := Delete(context.Background(), []string{source}, ModeTrash)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !result.AllSucceeded() {
		t.Fatalf("failures = %+v", result.Failed)
	}
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still exists: %v", err)
	}

	trashed := filepath.Join(dataHome, "Trash", "files", "note.txt")
	content, err := os.ReadFile(trashed)
	if err != nil {
		t.Fatalf("read trashed file: %v", err)
	}
	if string(content) != "hello trash" {
		t.Fatalf("trashed content = %q", content)
	}

	info, err := os.ReadFile(filepath.Join(dataHome, "Trash", "info", "note.txt.trashinfo"))
	if err != nil {
		t.Fatalf("read trash info: %v", err)
	}
	text := string(info)
	if !strings.Contains(text, "Path="+escapeTrashPath(source)+"\n") {
		t.Fatalf("info missing escaped original path:\n%s", text)
	}
	if !strings.Contains(text, "DeletionDate=") {
		t.Fatalf("info missing deletion date:\n%s", text)
	}
}

func TestLinuxTrashUniqueNames(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))

	first := filepath.Join(root, "a.txt")
	writeFile(t, first, "one")
	if result, err := Delete(context.Background(), []string{first}, ModeTrash); err != nil || !result.AllSucceeded() {
		t.Fatalf("first delete: %+v, %v", result, err)
	}

	second := filepath.Join(root, "b.txt")
	if err := os.Rename(mustWrite(t, root, "a.txt", "two"), second); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if result, err := Delete(context.Background(), []string{second}, ModeTrash); err != nil || !result.AllSucceeded() {
		t.Fatalf("second delete: %+v, %v", result, err)
	}

	files, err := os.ReadDir(filepath.Join(root, "data", "Trash", "files"))
	if err != nil {
		t.Fatalf("read trash files: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("trash files = %d, want 2", len(files))
	}
}

func mustWrite(t *testing.T, directory, name, content string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	writeFile(t, path, content)
	return path
}
