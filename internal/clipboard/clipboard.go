// Package clipboard copies text to the operating system clipboard with the
// platform's command-line tool.
package clipboard

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type command struct {
	name string
	args []string
}

// Copy puts text on the system clipboard.
func Copy(text string) error {
	return copyWith(runtime.GOOS, runCommand, text)
}

func copyWith(goos string, run func(name string, args []string, input string) error, text string) error {
	if text == "" {
		return errors.New("nothing to copy")
	}

	var last error
	for _, candidate := range commands(goos) {
		if err := run(candidate.name, candidate.args, text); err != nil {
			last = err
			continue
		}
		return nil
	}
	if last == nil {
		last = errors.New("no clipboard command available")
	}
	if goos == "windows" || goos == "darwin" {
		return fmt.Errorf("clipboard unavailable: %w", last)
	}
	return fmt.Errorf("clipboard unavailable; install wl-clipboard, xclip, or xsel: %w", last)
}

func commands(goos string) []command {
	switch goos {
	case "windows":
		powershell := []string{
			"-NoProfile",
			"-NonInteractive",
			"-Command",
			"Set-Clipboard -Value ([Console]::In.ReadToEnd())",
		}
		return []command{
			{name: "powershell.exe", args: powershell},
			{name: "pwsh.exe", args: powershell},
			{name: "clip.exe"},
		}
	case "darwin":
		return []command{{name: "pbcopy"}}
	default:
		return []command{
			{name: "wl-copy"},
			{name: "xclip", args: []string{"-selection", "clipboard"}},
			{name: "xsel", args: []string{"--clipboard", "--input"}},
		}
	}
}

func runCommand(name string, args []string, input string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(input)
	return cmd.Run()
}
