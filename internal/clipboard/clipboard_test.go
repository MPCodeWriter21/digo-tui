package clipboard

import (
	"errors"
	"strings"
	"testing"
)

func TestCopyRejectsEmptyText(t *testing.T) {
	err := copyWith("linux", func(string, []string, string) error {
		t.Fatal("empty text reached a clipboard command")
		return nil
	}, "")
	if err == nil {
		t.Fatal("empty text was accepted")
	}
}

func TestCommandsPerPlatform(t *testing.T) {
	tests := []struct {
		goos string
		want []string
	}{
		{goos: "windows", want: []string{"powershell.exe", "pwsh.exe", "clip.exe"}},
		{goos: "darwin", want: []string{"pbcopy"}},
		{goos: "linux", want: []string{"wl-copy", "xclip", "xsel"}},
	}
	for _, test := range tests {
		got := commands(test.goos)
		if len(got) != len(test.want) {
			t.Fatalf("%s commands = %d, want %d", test.goos, len(got), len(test.want))
		}
		for i, name := range test.want {
			if got[i].name != name {
				t.Fatalf("%s command %d = %q, want %q", test.goos, i, got[i].name, name)
			}
		}
	}
}

func TestCopyWithFallsBackToNextCommand(t *testing.T) {
	var attempts []string
	var copied string
	run := func(name string, _ []string, input string) error {
		attempts = append(attempts, name)
		if name != "xclip" {
			return errors.New("not available")
		}
		copied = input
		return nil
	}

	if err := copyWith("linux", run, "/tmp/a\n/tmp/b"); err != nil {
		t.Fatalf("copyWith: %v", err)
	}
	if strings.Join(attempts, ",") != "wl-copy,xclip" {
		t.Fatalf("attempts = %v", attempts)
	}
	if copied != "/tmp/a\n/tmp/b" {
		t.Fatalf("copied text = %q", copied)
	}
}

func TestCopyReportsMissingBackend(t *testing.T) {
	run := func(string, []string, string) error {
		return errors.New("missing")
	}
	err := copyWith("linux", run, "text")
	if err == nil || !strings.Contains(err.Error(), "install wl-clipboard") {
		t.Fatalf("error = %v", err)
	}
}
