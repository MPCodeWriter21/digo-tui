package dirsize

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestSizeSumsNestedFiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), 10)
	writeFile(t, filepath.Join(root, "nested", "b.bin"), 25)
	writeFile(t, filepath.Join(root, "nested", "deep", "c.log"), 5)

	size, err := Size(context.Background(), root)
	if err != nil {
		t.Fatalf("Size: %v", err)
	}
	if size != 40 {
		t.Fatalf("size = %d, want 40", size)
	}
}

func TestSizeEmptyDirectory(t *testing.T) {
	size, err := Size(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("Size: %v", err)
	}
	if size != 0 {
		t.Fatalf("size = %d, want 0", size)
	}
}

func TestSizeSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target.bin")
	writeFile(t, target, 30)
	link := filepath.Join(root, "link.bin")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}

	size, err := Size(context.Background(), root)
	if err != nil {
		t.Fatalf("Size: %v", err)
	}
	if size != 30 {
		t.Fatalf("size = %d, want 30", size)
	}
}

func TestSizeRejectsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	writeFile(t, path, 1)
	if _, err := Size(context.Background(), path); !errors.Is(err, ErrNotDirectory) {
		t.Fatalf("error = %v, want ErrNotDirectory", err)
	}
}

func TestSizeReportsMissingRoot(t *testing.T) {
	if _, err := Size(context.Background(), filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing root was accepted")
	}
}

func TestSizeHonorsCancelledContext(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Size(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
