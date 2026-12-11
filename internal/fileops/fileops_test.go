package fileops

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopyFileAndDirectory(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(source, "a.txt"), "alpha")
	write(t, filepath.Join(source, "nested", "b.txt"), "beta")

	destination := filepath.Join(root, "destination")
	if err := Copy(source, destination); err != nil {
		t.Fatalf("copy: %v", err)
	}
	for _, relative := range []string{"a.txt", "nested/b.txt"} {
		data, err := os.ReadFile(filepath.Join(destination, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatalf("read %s: %v", relative, err)
		}
		if len(data) == 0 {
			t.Fatalf("%s is empty", relative)
		}
	}
	if _, err := os.Stat(filepath.Join(source, "a.txt")); err != nil {
		t.Fatalf("copy removed the source: %v", err)
	}
}

func TestCopyRefusesExistingDestinationAndSelf(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	write(t, source, "x")
	if err := Copy(source, source); err == nil {
		t.Fatal("self copy was accepted")
	}
	write(t, filepath.Join(root, "target"), "y")
	if err := Copy(source, filepath.Join(root, "target")); err == nil {
		t.Fatal("existing destination was overwritten")
	}
}

func TestCopySymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs privileges on Windows")
	}
	root := t.TempDir()
	target := filepath.Join(root, "target.txt")
	write(t, target, "data")
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	destination := filepath.Join(root, "copy.txt")
	if err := Copy(link, destination); err != nil {
		t.Fatalf("copy: %v", err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("mode = %v, want symlink", info.Mode())
	}
}

func TestMoveRemovesSource(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a.txt")
	destination := filepath.Join(root, "b.txt")
	write(t, source, "payload")
	if err := Move(source, destination); err != nil {
		t.Fatalf("move: %v", err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("source still exists: %v", err)
	}
	data, err := os.ReadFile(destination)
	if err != nil || string(data) != "payload" {
		t.Fatalf("destination = %q, %v", data, err)
	}
}

func TestUniqueSuffixesName(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.txt"), "1")
	write(t, filepath.Join(root, "a (1).txt"), "2")
	if got, want := Unique(filepath.Join(root, "a.txt")), filepath.Join(root, "a (2).txt"); got != want {
		t.Fatalf("unique = %q, want %q", got, want)
	}
	if got := Unique(filepath.Join(root, "free.txt")); got != filepath.Join(root, "free.txt") {
		t.Fatalf("free path changed: %q", got)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
