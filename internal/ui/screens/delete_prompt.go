package screens

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/dirsize"
	"github.com/MPCodeWriter21/digo-tui/internal/trash"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// deleteTarget is one path in a delete confirmation. Directories carry a size
// only after the dialog finishes its background walk.
type deleteTarget struct {
	Path      string
	IsDir     bool
	Size      int64
	SizeKnown bool
	SizeErr   bool
}

// deleteDialog is the shared confirmation prompt used by screens that delete
// files. Trash is the default; permanent deletion needs the typed word.
type deleteDialog struct {
	mode     trash.Mode
	targets  []deleteTarget
	typed    string
	notice   string
	warnings []string
}

type deleteDoneEvent struct {
	owner       ID
	result      trash.Result
	err         error
	mode        trash.Mode
	sizes       map[string]int64
	sizeUnknown bool
}

// deleteSizeEvent reports one finished directory walk.
type deleteSizeEvent struct {
	owner  ID
	dialog *deleteDialog
	index  int
	bytes  int64
	err    error
}

type deleteAction int

const (
	deleteActionNone deleteAction = iota
	deleteActionCancel
	deleteActionConfirm
)

func newDeleteDialog(targets []deleteTarget) *deleteDialog {
	return &deleteDialog{
		mode:    trash.ModeTrash,
		targets: append([]deleteTarget(nil), targets...),
	}
}

func (d *deleteDialog) paths() []string {
	paths := make([]string, 0, len(d.targets))
	for _, target := range d.targets {
		paths = append(paths, target.Path)
	}
	return paths
}

// sizeMap reports the known sizes and whether any target size is unknown.
func (d *deleteDialog) sizeMap() (map[string]int64, bool) {
	sizes := make(map[string]int64, len(d.targets))
	unknown := false
	for _, target := range d.targets {
		if target.SizeKnown && !target.SizeErr {
			sizes[target.Path] = target.Size
			continue
		}
		unknown = true
	}
	return sizes, unknown
}

// sizeCommand starts the background walks for directories without a known
// size. Results arrive as deleteSizeEvent messages.
func (d *deleteDialog) sizeCommand(owner ID) tea.Cmd {
	commands := make([]tea.Cmd, 0, len(d.targets))
	for index, target := range d.targets {
		if !target.IsDir || target.SizeKnown || target.SizeErr {
			continue
		}
		index := index
		path := target.Path
		commands = append(commands, func() tea.Msg {
			size, err := dirsize.Size(context.Background(), path)
			return deleteSizeEvent{owner: owner, dialog: d, index: index, bytes: size, err: err}
		})
	}
	if len(commands) == 0 {
		return nil
	}
	return tea.Batch(commands...)
}

func (d *deleteDialog) applySize(event deleteSizeEvent) {
	if event.index < 0 || event.index >= len(d.targets) {
		return
	}
	target := &d.targets[event.index]
	target.SizeKnown = true
	if event.err != nil {
		target.SizeErr = true
		target.Size = 0
		return
	}
	target.Size = event.bytes
}

func (d *deleteDialog) counts() (files, directories int) {
	for _, target := range d.targets {
		if target.IsDir {
			directories++
			continue
		}
		files++
	}
	return files, directories
}

func (d *deleteDialog) knownBytes() int64 {
	var total int64
	for _, target := range d.targets {
		if target.SizeKnown && !target.SizeErr {
			total += target.Size
		}
	}
	return total
}

func (d *deleteDialog) pendingSizes() int {
	pending := 0
	for _, target := range d.targets {
		if target.IsDir && !target.SizeKnown && !target.SizeErr {
			pending++
		}
	}
	return pending
}

func (d *deleteDialog) sizeErrors() int {
	errors := 0
	for _, target := range d.targets {
		if target.SizeErr {
			errors++
		}
	}
	return errors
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

func (d *deleteDialog) view(styles theme.Styles, width, height int) string {
	boxWidth := width - 8
	if boxWidth > 78 {
		boxWidth = 78
	}
	if boxWidth < 24 {
		boxWidth = maxInt(16, width-2)
	}
	textWidth := maxInt(12, boxWidth-4)

	title := "Move to trash?"
	titleStyle := styles.Warning.Bold(true)
	popup := styles.Popup.BorderForeground(styles.Palette.Warning)
	reassurance := styles.Muted.Render(truncatePlain("You can restore the items from the operating system trash.", textWidth))
	if d.mode == trash.ModePermanent {
		title = "Permanently delete?"
		titleStyle = styles.Error.Bold(true)
		popup = styles.Popup.BorderForeground(styles.Palette.Error)
		reassurance = styles.Error.Render(truncatePlain("This cannot be undone.", textWidth))
	}

	files, directories := d.counts()
	lines := []string{
		titleStyle.Render(truncatePlain(title, textWidth)),
		styles.Body.Render(truncatePlain(deleteCountLine(files, directories), textWidth)),
		styles.Muted.Render(truncatePlain(d.sizeLine(), textWidth)),
		"",
		reassurance,
	}

	if d.mode == trash.ModePermanent {
		lines = append(lines,
			"",
			styles.Body.Render(truncatePlain("Type delete to confirm: ", textWidth)),
			styles.Accent.Render(truncatePlain(d.typed+"_", textWidth)),
		)
	}

	for _, warning := range d.warnings {
		lines = append(lines, styles.Warning.Render(truncatePlain(warning, textWidth)))
	}
	if d.notice != "" {
		lines = append(lines, "", styles.Warning.Render(truncatePlain(d.notice, textWidth)))
	}

	lines = append(lines, "", styles.Muted.Bold(true).Render("Selected items"))

	// Show paths relative to their common parent, so a selection in one
	// directory stays readable instead of repeating a truncated prefix.
	base := commonBase(d.paths())
	// Reserve two rows for the blank line and the key hint.
	budget := height - len(lines) - 2
	if budget < 1 {
		budget = 1
	}
	shown := len(d.targets)
	if shown > budget {
		shown = maxInt(0, budget-1)
	}
	for _, target := range d.targets[:shown] {
		path := target.Path
		if base != "" {
			if relative, err := filepath.Rel(base, path); err == nil {
				path = relative
			}
		}
		if target.IsDir {
			path += "/"
		}
		lines = append(lines, styles.Muted.Render(truncatePlain("  "+path, textWidth)))
	}
	if shown < len(d.targets) {
		lines = append(lines, styles.Muted.Render(truncatePlain(
			fmt.Sprintf("  … and %d more", len(d.targets)-shown), textWidth)))
	}

	hints := "enter / y move to trash   p permanent delete   esc cancel"
	if d.mode == trash.ModePermanent {
		hints = `type "delete", enter confirm   esc cancel`
	}
	lines = append(lines, "", styles.Body.Render(truncatePlain(hints, textWidth)))
	if len(lines) > maxInt(1, height-2) {
		lines = lines[:maxInt(1, height-2)]
	}
	return popup.Width(boxWidth).Render(strings.Join(lines, "\n"))
}

// commonBase returns the deepest directory that contains every path, or an
// empty string when the paths share no directory (for example on another
// volume).
func commonBase(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	base := filepath.Dir(paths[0])
	for _, path := range paths[1:] {
		for {
			relative, err := filepath.Rel(base, path)
			if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				break
			}
			parent := filepath.Dir(base)
			if parent == base {
				return ""
			}
			base = parent
		}
	}
	return base
}

func (d *deleteDialog) sizeLine() string {
	total := d.knownBytes()
	if pending := d.pendingSizes(); pending > 0 {
		if total == 0 {
			return "Calculating directory sizes…"
		}
		return humanBytes(total) + " so far · calculating directories…"
	}
	if d.sizeErrors() > 0 {
		if total == 0 {
			return "Size unavailable for some items."
		}
		return humanBytes(total) + " · some sizes unavailable"
	}
	if total == 0 {
		return "Empty"
	}
	return humanBytes(total)
}

func deleteCountLine(files, directories int) string {
	parts := make([]string, 0, 2)
	if files > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", files, plural(files, "file", "files")))
	}
	if directories > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", directories, plural(directories, "directory", "directories")))
	}
	if len(parts) == 0 {
		return "Nothing selected"
	}
	return strings.Join(parts, " and ")
}

func plural(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}

// deletedSizeLabel describes the size of a finished deletion. Unknown sizes
// stay unknown and empty trees are called empty instead of 0 B.
func deletedSizeLabel(bytes int64, unknown bool) string {
	if unknown {
		return "size unknown"
	}
	if bytes == 0 {
		return "empty"
	}
	return humanBytes(bytes)
}
