package trash

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestModeString(t *testing.T) {
	if got := ModeTrash.String(); got != "trash" {
		t.Fatalf("ModeTrash = %q", got)
	}
	if got := ModePermanent.String(); got != "permanent" {
		t.Fatalf("ModePermanent = %q", got)
	}
}

func TestDeletePermanent(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	writeFile(t, file, "content")
	directory := filepath.Join(root, "nested")
	writeFile(t, filepath.Join(directory, "inner.txt"), "inner")

	result, err := Delete(context.Background(), []string{file, directory}, ModePermanent)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !result.AllSucceeded() {
		t.Fatalf("failures = %+v", result.Failed)
	}
	if len(result.Succeeded) != 2 {
		t.Fatalf("succeeded = %d, want 2", len(result.Succeeded))
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still exists: %v", err)
	}
	if _, err := os.Lstat(directory); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("directory still exists: %v", err)
	}
}

func TestDeleteMissingAndEmpty(t *testing.T) {
	root := t.TempDir()
	result, err := Delete(context.Background(), []string{"", filepath.Join(root, "missing")}, ModePermanent)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(result.Failed) != 2 {
		t.Fatalf("failures = %d, want 2: %+v", len(result.Failed), result.Failed)
	}
	if !errors.Is(result.Failed[0], ErrInvalidPath) {
		t.Fatalf("empty path error = %v", result.Failed[0])
	}
}

func TestDeleteRejectsFilesystemRoot(t *testing.T) {
	root := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	result, err := Delete(context.Background(), []string{root}, ModePermanent)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(result.Failed) != 1 || !errors.Is(result.Failed[0], ErrInvalidPath) {
		t.Fatalf("root deletion failure = %+v", result.Failed)
	}
	if len(result.Succeeded) != 0 {
		t.Fatalf("root was deleted: %+v", result.Succeeded)
	}
}

func TestDeleteDeDuplicatesPaths(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file.txt")
	writeFile(t, file, "content")

	result, err := Delete(context.Background(), []string{file, file, filepath.Join(root, ".", "file.txt")}, ModePermanent)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(result.Succeeded) != 1 {
		t.Fatalf("succeeded = %d, want 1", len(result.Succeeded))
	}
}

func TestDeleteCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := Delete(ctx, []string{filepath.Join(t.TempDir(), "file.txt")}, ModePermanent)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(result.Succeeded) != 0 || len(result.Failed) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestDeleteInvalidMode(t *testing.T) {
	if _, err := Delete(context.Background(), nil, Mode(99)); err == nil {
		t.Fatal("invalid mode was accepted")
	}
}

func TestEscapeTrashPath(t *testing.T) {
	tests := map[string]string{
		"/home/user/file.txt":      "/home/user/file.txt",
		"/home/user/My File.txt":   "/home/user/My%20File.txt",
		"/home/user/100% done.txt": "/home/user/100%25%20done.txt",
		"/home/user/naïve.txt":     "/home/user/na%C3%AFve.txt",
	}
	for input, want := range tests {
		if got := escapeTrashPath(input); got != want {
			t.Fatalf("escapeTrashPath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTrashInfoContent(t *testing.T) {
	deletedAt := time.Date(2026, 12, 10, 13, 45, 1, 0, time.UTC)
	content := string(trashInfoContent("/tmp/a b.txt", deletedAt))
	if !strings.HasPrefix(content, "[Trash Info]\n") {
		t.Fatalf("missing header: %q", content)
	}
	if !strings.Contains(content, "Path=/tmp/a%20b.txt\n") {
		t.Fatalf("missing escaped path: %q", content)
	}
	if !strings.Contains(content, "DeletionDate=2026-12-10T13:45:01\n") {
		t.Fatalf("missing date: %q", content)
	}
}

func TestUniqueTarget(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	target, err := uniqueTarget(directory, "a.txt", nil)
	if err != nil {
		t.Fatalf("uniqueTarget: %v", err)
	}
	if filepath.Base(target) != "a.txt.1" {
		t.Fatalf("target = %q", target)
	}

	target, err = uniqueTarget(directory, "a.txt", func(name string) bool { return name == "a.txt.1" })
	if err != nil {
		t.Fatalf("uniqueTarget with taken name: %v", err)
	}
	if filepath.Base(target) != "a.txt.2" {
		t.Fatalf("target = %q", target)
	}
}

func TestCopyTreeAndVerify(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	writeFile(t, filepath.Join(source, "a.txt"), "alpha")
	writeFile(t, filepath.Join(source, "nested", "b.txt"), "beta")

	destination := filepath.Join(root, "copy")
	if err := copyTree(source, destination); err != nil {
		t.Fatalf("copyTree: %v", err)
	}
	if err := verifyTree(source, destination); err != nil {
		t.Fatalf("verifyTree: %v", err)
	}

	if err := os.WriteFile(filepath.Join(destination, "a.txt"), []byte("wrong"), 0o644); err != nil {
		t.Fatalf("corrupt copy: %v", err)
	}
	if err := verifyTree(source, destination); err == nil {
		t.Fatal("verifyTree accepted a corrupted copy")
	}
}

func TestMoveAcrossSameDevice(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source.txt")
	writeFile(t, source, "content")
	destination := filepath.Join(root, "destination.txt")

	if err := moveAcross(source, destination); err != nil {
		t.Fatalf("moveAcross: %v", err)
	}
	if _, err := os.Lstat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still exists: %v", err)
	}
	content, err := os.ReadFile(destination)
	if err != nil || string(content) != "content" {
		t.Fatalf("destination content = %q, err = %v", content, err)
	}
}

func TestDeleteToTrashSmoke(t *testing.T) {
	if os.Getenv("DIGO_TRASH_SMOKE") == "" {
		t.Skip("set DIGO_TRASH_SMOKE=1 to exercise the platform trash")
	}
	root := t.TempDir()
	file := filepath.Join(root, "digo-trash-smoke.txt")
	writeFile(t, file, "trash me")

	result, err := Delete(context.Background(), []string{file}, ModeTrash)
	if err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !result.AllSucceeded() {
		t.Fatalf("failures = %+v", result.Failed)
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still exists: %v", err)
	}
}
