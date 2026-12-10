package screens

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/trash"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// deleteDialog is the shared confirmation prompt used by screens that delete
// files. Trash is the default; permanent deletion needs the typed word.
type deleteDialog struct {
	mode   trash.Mode
	paths  []string
	bytes  int64
	typed  string
	notice string
}

type deleteDoneEvent struct {
	owner  ID
	result trash.Result
	err    error
	mode   trash.Mode
}

type deleteAction int

const (
	deleteActionNone deleteAction = iota
	deleteActionCancel
	deleteActionConfirm
)

func newDeleteDialog(paths []string, bytes int64) *deleteDialog {
	return &deleteDialog{
		mode:  trash.ModeTrash,
		paths: paths,
		bytes: bytes,
	}
}

// handleKey updates the prompt and reports whether the caller should confirm or
// cancel it.
func (d *deleteDialog) handleKey(key tea.KeyMsg) deleteAction {
	switch key.String() {
	case "esc", "n":
		return deleteActionCancel
	case "p":
		if d.mode == trash.ModeTrash {
			d.mode = trash.ModePermanent
			d.typed = ""
			d.notice = "Permanent deletion cannot be undone."
		}
		return deleteActionNone
	case "enter":
		if d.mode == trash.ModeTrash || d.typed == "delete" {
			return deleteActionConfirm
		}
		d.notice = `Type "delete" exactly to confirm.`
		return deleteActionNone
	case "y":
		if d.mode == trash.ModeTrash {
			return deleteActionConfirm
		}
		return deleteActionNone
	case "backspace":
		if d.mode == trash.ModePermanent && d.typed != "" {
			runes := []rune(d.typed)
			d.typed = string(runes[:len(runes)-1])
			d.notice = ""
		}
		return deleteActionNone
	}

	if d.mode == trash.ModePermanent && key.Type == tea.KeyRunes {
		d.typed += string(key.Runes)
		if len(d.typed) > 32 {
			d.typed = d.typed[:32]
		}
		d.notice = ""
	}
	return deleteActionNone
}

func (d *deleteDialog) view(styles theme.Styles, width, height int, root string) string {
	count := len(d.paths)
	noun := "files"
	if count == 1 {
		noun = "file"
	}

	lines := []string{
		styles.Title.Render("Delete files"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s", root), width)),
		"",
	}

	if d.mode == trash.ModeTrash {
		lines = append(lines,
			styles.Body.Render(truncatePlain(fmt.Sprintf("Move %d %s (%s) to the trash?", count, noun, humanBytes(d.bytes)), width)),
			styles.Muted.Render("You can restore them from the operating system trash."),
		)
	} else {
		lines = append(lines,
			styles.Warning.Render(truncatePlain(fmt.Sprintf("Permanently delete %d %s (%s)?", count, noun, humanBytes(d.bytes)), width)),
			styles.Error.Render("This cannot be undone."),
			"",
			styles.Body.Render(truncatePlain("Type delete to confirm: "+d.typed+"_", width)),
		)
	}

	if d.notice != "" {
		lines = append(lines, "", styles.Warning.Render(truncatePlain(d.notice, width)))
	}

	maxPaths := height - len(lines) - 3
	if maxPaths > 0 {
		lines = append(lines, "")
		for index, path := range d.paths {
			if index >= maxPaths {
				lines = append(lines, styles.Muted.Render(fmt.Sprintf("... and %d more", len(d.paths)-index)))
				break
			}
			lines = append(lines, styles.Muted.Render(truncatePlain("  "+path, width)))
		}
	}

	hints := "enter/y move to trash  p permanent delete  esc cancel"
	if d.mode == trash.ModePermanent {
		hints = `type "delete", enter confirm  esc cancel`
	}
	lines = append(lines, "", styles.Body.Render(truncatePlain(hints, width)))
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	return strings.Join(lines, "\n")
}
