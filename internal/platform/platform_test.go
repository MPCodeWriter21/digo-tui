package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExpandPathEmptyUsesWorkingDirectory(t *testing.T) {
	want, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	got, err := ExpandPath("")
	if err != nil {
		t.Fatalf("ExpandPath: %v", err)
	}
	if got != filepath.Clean(want) {
		t.Fatalf("ExpandPath(\"\") = %q, want %q", got, want)
	}
}

func TestExpandPathRelative(t *testing.T) {
	relative := filepath.Join("nested", "path")
	want, err := filepath.Abs(relative)
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	got, err := ExpandPath(relative)
	if err != nil {
		t.Fatalf("ExpandPath: %v", err)
	}
	if got != filepath.Clean(want) {
		t.Fatalf("ExpandPath = %q, want %q", got, want)
	}
}

func TestExpandPathHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}

	tests := []struct {
		input string
		want  string
	}{
		{input: "~", want: home},
		{input: "~/digo", want: filepath.Join(home, "digo")},
		{input: `~\digo`, want: filepath.Join(home, "digo")},
	}
	for _, test := range tests {
		got, err := ExpandPath(test.input)
		if err != nil {
			t.Fatalf("ExpandPath(%q): %v", test.input, err)
		}
		if got != filepath.Clean(test.want) {
			t.Fatalf("ExpandPath(%q) = %q, want %q", test.input, got, filepath.Clean(test.want))
		}
	}
}

func TestUserConfigDir(t *testing.T) {
	got, err := UserConfigDir("digo")
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("UserConfigDir = %q, want absolute", got)
	}
	if filepath.Base(got) != "digo" {
		t.Fatalf("UserConfigDir = %q, want digo suffix", got)
	}
}

func TestExpandPathAbsoluteUnchanged(t *testing.T) {
	absolute := t.TempDir()
	got, err := ExpandPath(absolute)
	if err != nil {
		t.Fatalf("ExpandPath: %v", err)
	}
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(absolute)) {
		t.Fatalf("ExpandPath = %q, want %q", got, absolute)
	}
}
