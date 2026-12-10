package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeSearchFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func paths(matches []Match) []string {
	found := make([]string, 0, len(matches))
	for _, match := range matches {
		found = append(found, match.Path)
	}
	return found
}

func hasPath(matches []Match, path string) bool {
	for _, match := range matches {
		if match.Path == path {
			return true
		}
	}
	return false
}

func TestRunMatchesNamesCaseInsensitively(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "nested", "Report.TXT")
	writeSearchFile(t, target, "unrelated")

	matches, err := Run(context.Background(), Options{Root: root, Query: "report"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !hasPath(matches, target) {
		t.Fatalf("matches = %v", paths(matches))
	}
}

func TestRunSkipsHiddenAndNodeModules(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, filepath.Join(root, ".git", "hidden.txt"), "x")
	writeSearchFile(t, filepath.Join(root, "node_modules", "dep.txt"), "x")
	writeSearchFile(t, filepath.Join(root, "keep.txt"), "x")

	matches, err := Run(context.Background(), Options{Root: root, Query: "txt"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(matches) != 1 || matches[0].Path != filepath.Join(root, "keep.txt") {
		t.Fatalf("matches = %v", paths(matches))
	}
}

func TestRunContentMatchesLineAndText(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "notes.md")
	writeSearchFile(t, target, "first line\nA secret Token here\nlast line\n")

	matches, err := Run(context.Background(), Options{Root: root, Query: "token", Mode: ByContent})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("matches = %v", paths(matches))
	}
	if matches[0].Line != 2 || matches[0].Text != "A secret Token here" {
		t.Fatalf("match = %+v", matches[0])
	}
}

func TestRunContentSkipsBinary(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, filepath.Join(root, "binary.bin"), "needle\x00tail")

	matches, err := Run(context.Background(), Options{Root: root, Query: "needle", Mode: ByContent})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("binary file matched: %v", paths(matches))
	}
}

func TestRunStopsAtResultLimit(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"match-a.txt", "match-b.txt", "match-c.txt"} {
		writeSearchFile(t, filepath.Join(root, name), "x")
	}

	matches, err := Run(context.Background(), Options{Root: root, Query: "match", MaxResults: 2})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
}

func TestRunHonorsCancelledContext(t *testing.T) {
	root := t.TempDir()
	writeSearchFile(t, filepath.Join(root, "a.txt"), "x")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := Run(ctx, Options{Root: root, Query: "a"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestRunRejectsMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := Run(context.Background(), Options{Root: missing, Query: "x"}); err == nil {
		t.Fatal("missing root was accepted")
	}
}
