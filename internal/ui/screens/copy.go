package screens

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	pathclipboard "github.com/MPCodeWriter21/digo-tui/internal/clipboard"
)

// copyDoneEvent reports the result of an asynchronous clipboard write.
type copyDoneEvent struct {
	owner ID
	paths []string
	err   error
}

func copyPathsCommand(owner ID, paths []string) tea.Cmd {
	return copyCommand(owner, paths, pathclipboard.Copy)
}

func copyCommand(owner ID, paths []string, copyText func(string) error) tea.Cmd {
	if len(paths) == 0 {
		return nil
	}
	copied := append([]string(nil), paths...)
	return func() tea.Msg {
		return copyDoneEvent{
			owner: owner,
			paths: copied,
			err:   copyText(strings.Join(copied, "\n")),
		}
	}
}

func copyStatus(event copyDoneEvent) string {
	if event.err != nil {
		return "Copy failed: " + event.err.Error()
	}
	switch len(event.paths) {
	case 0:
		return "Nothing to copy."
	case 1:
		return "Copied path: " + event.paths[0]
	default:
		return fmt.Sprintf("Copied %d paths to the clipboard.", len(event.paths))
	}
}
