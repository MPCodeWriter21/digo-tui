package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validTheme = `
name = "my-theme"
description = "My custom palette"
background = "#101010"
foreground = "#eeeeee"
accent = "#5cc8ff"
muted = "#888888"
border = "#333333"
selection = "#223344"
selected = "#1a2a3a"
error = "#ff5555"
success = "#55ff88"
warning = "#ffcc55"
`

func writeTheme(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestLoadDirReadsPalettes(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "mine.toml", validTheme)

	palettes, problems := LoadDir(dir)
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	if len(palettes) != 1 {
		t.Fatalf("palettes = %d, want 1", len(palettes))
	}
	if palettes[0].Name != "my-theme" || string(palettes[0].Accent) != "#5cc8ff" {
		t.Fatalf("unexpected palette: %+v", palettes[0])
	}
}

func TestLoadDirMissingDirectory(t *testing.T) {
	palettes, problems := LoadDir(filepath.Join(t.TempDir(), "missing"))
	if len(palettes) != 0 || len(problems) != 0 {
		t.Fatalf("missing directory returned %d palettes, %v", len(palettes), problems)
	}
}

func TestLoadDirSkipsBadFiles(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "good.toml", validTheme)
	writeTheme(t, dir, "bad-color.toml", strings.Replace(validTheme, "#101010", "blue", 1))
	writeTheme(t, dir, "bad-name.toml", strings.Replace(validTheme, "my-theme", "bad theme", 1))
	writeTheme(t, dir, "unknown.toml", validTheme+"\nextra = true\n")

	palettes, problems := LoadDir(dir)
	if len(palettes) != 1 || palettes[0].Name != "my-theme" {
		t.Fatalf("palettes = %+v", palettes)
	}
	if len(problems) != 3 {
		t.Fatalf("problems = %d, want 3: %v", len(problems), problems)
	}
}

func TestLoadDirRejectsDuplicateNames(t *testing.T) {
	dir := t.TempDir()
	writeTheme(t, dir, "a.toml", validTheme)
	writeTheme(t, dir, "b.toml", validTheme)

	palettes, problems := LoadDir(dir)
	if len(palettes) != 1 {
		t.Fatalf("palettes = %d, want 1", len(palettes))
	}
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "also used by") {
		t.Fatalf("problems = %v", problems)
	}
}
