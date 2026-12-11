package screens

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/fileops"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

type pastePolicy int

const (
	pasteAbort pastePolicy = iota
	pasteSkip
	pasteSuffix
	pasteOverwrite
)

func (p pastePolicy) String() string {
	switch p {
	case pasteSkip:
		return "skip"
	case pasteSuffix:
		return "auto-suffix"
	case pasteOverwrite:
		return "overwrite"
	default:
		return "abort"
	}
}

type pasteStatus int

const (
	pasteReady pasteStatus = iota
	pasteSkipped
	pasteOverwritten
	pasteConflict
)

type pasteItem struct {
	Source      string
	Destination string
	Reason      string
	Status      pasteStatus
}

type pasteAction int

const (
	pasteActionNone pasteAction = iota
	pasteActionCancel
	pasteActionApplied
)

type pasteDialog struct {
	target    string
	clipboard clipboardState
	policy    pastePolicy
	items     []pasteItem

	confirmOverwrite bool
	status           string
}

func newPasteDialog(target string, clipboard clipboardState) *pasteDialog {
	dialog := &pasteDialog{
		target:    target,
		clipboard: clipboardState{paths: append([]string(nil), clipboard.paths...), cut: clipboard.cut},
		policy:    pasteAbort,
	}
	dialog.rebuild()
	return dialog
}

func (d *pasteDialog) rebuild() {
	d.items = nil
	seen := make(map[string]struct{}, len(d.clipboard.paths))
	for _, source := range d.clipboard.paths {
		item := pasteItem{Source: source, Destination: filepath.Join(d.target, filepath.Base(source))}
		key := destinationKey(item.Destination)
		if _, duplicate := seen[key]; duplicate {
			item.Status = pasteConflict
			item.Reason = "two sources share this destination"
			d.items = append(d.items, item)
			continue
		}
		seen[key] = struct{}{}

		if samePath(source, item.Destination) {
			item.Status = pasteConflict
			item.Reason = "already in this folder"
			d.items = append(d.items, item)
			continue
		}
		if conflictsWithSource(source, d.target) {
			item.Status = pasteConflict
			item.Reason = "cannot paste a folder into itself"
			d.items = append(d.items, item)
			continue
		}
		if _, err := os.Lstat(item.Destination); err != nil {
			d.items = append(d.items, item)
			continue
		}
		switch d.policy {
		case pasteSkip:
			item.Status = pasteSkipped
			item.Reason = "destination exists"
		case pasteSuffix:
			item.Destination = fileops.Unique(item.Destination)
		case pasteOverwrite:
			item.Status = pasteOverwritten
			item.Reason = "replaces an existing entry"
		default:
			item.Status = pasteConflict
			item.Reason = "destination exists"
		}
		d.items = append(d.items, item)
	}
}

func conflictsWithSource(source, target string) bool {
	info, err := os.Lstat(source)
	if err != nil || !info.IsDir() {
		return false
	}
	sourceAbs, err := filepath.Abs(source)
	if err != nil {
		return true
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return true
	}
	relative, err := filepath.Rel(sourceAbs, targetAbs)
	if err != nil {
		return true
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func destinationKey(path string) string {
	cleaned := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func (d *pasteDialog) conflicts() int {
	count := 0
	for _, item := range d.items {
		if item.Status == pasteConflict {
			count++
		}
	}
	return count
}

func (d *pasteDialog) overwrites() int {
	count := 0
	for _, item := range d.items {
		if item.Status == pasteOverwritten {
			count++
		}
	}
	return count
}

func (d *pasteDialog) ready() int {
	count := 0
	for _, item := range d.items {
		if item.Status == pasteReady || item.Status == pasteOverwritten {
			count++
		}
	}
	return count
}

func (d *pasteDialog) cyclePolicy() {
	switch d.policy {
	case pasteAbort:
		d.policy = pasteSkip
	case pasteSkip:
		d.policy = pasteSuffix
	case pasteSuffix:
		d.policy = pasteOverwrite
	default:
		d.policy = pasteAbort
	}
	d.confirmOverwrite = false
	d.rebuild()
	d.status = "Collision policy: " + d.policy.String() + "."
}

func (d *pasteDialog) handleKey(key tea.KeyMsg) pasteAction {
	switch key.String() {
	case "esc":
		return pasteActionCancel
	case "p":
		d.cyclePolicy()
	case "m", "enter":
		return d.apply()
	}
	return pasteActionNone
}

func (d *pasteDialog) apply() pasteAction {
	confirmed := d.confirmOverwrite
	d.rebuild()
	d.confirmOverwrite = confirmed
	if d.ready() == 0 {
		d.status = "No entries would be pasted."
		return pasteActionNone
	}
	if d.policy == pasteAbort && d.conflicts() > 0 {
		d.status = fmt.Sprintf("Cannot paste: %d conflicts. Press p to change the policy.", d.conflicts())
		return pasteActionNone
	}
	if d.overwrites() > 0 && !d.confirmOverwrite {
		d.confirmOverwrite = true
		d.status = fmt.Sprintf("Press m again to overwrite %d existing entries.", d.overwrites())
		return pasteActionNone
	}
	return pasteActionApplied
}

func (d *pasteDialog) view(styles theme.Styles, width, height int) string {
	boxWidth := width - 8
	if boxWidth > 96 {
		boxWidth = 96
	}
	if boxWidth < 40 {
		boxWidth = maxInt(28, width-2)
	}
	textWidth := maxInt(16, boxWidth-4)
	verb := "Copy"
	if d.clipboard.cut {
		verb = "Move"
	}
	lines := []string{
		styles.Title.Render(verb + " " + plural(len(d.items), "entry", "entries")),
		styles.Muted.Render(truncatePlain(
			fmt.Sprintf("Into %s  ·  policy %s", filepath.ToSlash(d.target), d.policy), textWidth)),
		"",
	}

	budget := height - 8
	if budget < 1 {
		budget = 1
	}
	shown := 0
	for _, item := range d.items {
		if shown >= budget {
			break
		}
		marker := styles.Success.Render("✓ ")
		style := styles.Body
		reason := ""
		switch item.Status {
		case pasteSkipped:
			marker = styles.Warning.Render("skip ")
			reason = " · " + item.Reason
		case pasteOverwritten:
			marker = styles.Warning.Render("overwrite ")
			reason = " · " + item.Reason
		case pasteConflict:
			marker = styles.Error.Render("! ")
			style = styles.Error
			reason = " · " + item.Reason
		}
		line := "  " + filepath.ToSlash(item.Source) + "  →  " + filepath.ToSlash(item.Destination) + reason
		lines = append(lines, marker+style.Render(truncatePlain(line, maxInt(12, width-6))))
		shown++
	}
	if shown < len(d.items) {
		lines = append(lines, styles.Muted.Render(truncatePlain(
			fmt.Sprintf("  … and %d more", len(d.items)-shown), textWidth)))
	}

	summary := fmt.Sprintf("%d ready, %d conflicts", d.ready(), d.conflicts())
	style := styles.Muted
	if d.conflicts() > 0 {
		style = styles.Warning
	}
	lines = append(lines, "", style.Render(truncatePlain(summary, textWidth)))
	if d.status != "" {
		lines = append(lines, styles.Warning.Render(truncatePlain(d.status, textWidth)))
	}
	lines = append(lines, "", styles.Muted.Render(truncatePlain(
		"enter/m paste  p policy  esc cancel", textWidth)))
	if len(lines) > maxInt(1, height-2) {
		lines = lines[:maxInt(1, height-2)]
	}
	return styles.Popup.Width(boxWidth).Render(strings.Join(lines, "\n"))
}

// pasteDoneEvent reports the result of one paste command.
type pasteDoneEvent struct {
	owner  ID
	cut    bool
	done   []string
	failed []string
	errs   []error
}

func (e FileExplorer) startPaste() (Screen, tea.Cmd) {
	state := e.state
	dialog := state.pasteBox
	state.pasteBox = nil
	if dialog == nil {
		return e, nil
	}
	actions := make([]pasteItem, 0, len(dialog.items))
	for _, item := range dialog.items {
		if item.Status == pasteReady || item.Status == pasteOverwritten {
			actions = append(actions, item)
		}
	}
	if len(actions) == 0 {
		state.status = "No entries would be pasted."
		return e, nil
	}
	state.pasting = true
	verb := "Copying"
	if dialog.clipboard.cut {
		verb = "Moving"
	}
	state.status = fmt.Sprintf("%s %d %s...", verb, len(actions), plural(len(actions), "entry", "entries"))
	cut := dialog.clipboard.cut

	return e, func() tea.Msg {
		event := pasteDoneEvent{owner: Explorer, cut: cut}
		for _, item := range actions {
			var err error
			if item.Status == pasteOverwritten {
				err = replacePath(item.Source, item.Destination, cut)
			} else if cut {
				err = fileops.Move(item.Source, item.Destination)
			} else {
				err = fileops.Copy(item.Source, item.Destination)
			}
			if err != nil {
				event.failed = append(event.failed, item.Source)
				event.errs = append(event.errs, err)
				continue
			}
			event.done = append(event.done, item.Destination)
		}
		return event
	}
}

// replacePath stages the new entry beside the destination, removes the old
// entry only after the staged copy is complete, and then renames the staged
// entry into place. A failed copy leaves the old entry untouched.
func replacePath(source, destination string, cut bool) error {
	staged := fileops.Unique(destination + ".digo-tmp")
	var err error
	if cut {
		err = fileops.Move(source, staged)
	} else {
		err = fileops.Copy(source, staged)
	}
	if err != nil {
		return err
	}
	restore := func() {
		if cut {
			_ = fileops.Move(staged, source)
			return
		}
		_ = os.RemoveAll(staged)
	}
	if err := os.RemoveAll(destination); err != nil {
		restore()
		return err
	}
	if err := os.Rename(staged, destination); err != nil {
		restore()
		return err
	}
	return nil
}
