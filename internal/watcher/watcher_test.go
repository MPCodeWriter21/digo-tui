package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func waitForSignal(t *testing.T, events <-chan struct{}, timeout time.Duration) {
	t.Helper()
	select {
	case _, ok := <-events:
		if !ok {
			t.Fatal("watcher stopped before reporting a change")
		}
	case <-time.After(timeout):
		t.Fatal("timed out waiting for a change signal")
	}
}

func TestWatcherReportsFileChanges(t *testing.T) {
	dir := t.TempDir()
	watcher, err := New(dir, 30*time.Millisecond)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() {
		if err := watcher.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	waitForSignal(t, watcher.Events(), 3*time.Second)
}

func TestWatcherCoalescesBursts(t *testing.T) {
	dir := t.TempDir()
	watcher, err := New(dir, 150*time.Millisecond)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() {
		if err := watcher.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	for index := 0; index < 20; index++ {
		name := filepath.Join(dir, "file"+string(rune('a'+index))+".txt")
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	waitForSignal(t, watcher.Events(), 3*time.Second)

	select {
	case <-watcher.Events():
		t.Fatal("burst produced a second signal")
	case <-time.After(400 * time.Millisecond):
	}
}

func TestWatcherClosesEvents(t *testing.T) {
	watcher, err := New(t.TempDir(), 30*time.Millisecond)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := watcher.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := watcher.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	deadline := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-watcher.Events():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("event channel stayed open after Close")
		}
	}
}

func TestWatcherRejectsMissingDirectory(t *testing.T) {
	if _, err := New(filepath.Join(t.TempDir(), "missing"), 0); err == nil {
		t.Fatal("missing directory was accepted")
	}
}
