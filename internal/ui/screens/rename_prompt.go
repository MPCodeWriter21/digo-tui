package screens

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/batch"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

type renameField int

const (
	renameFieldMode renameField = iota
	renameFieldPattern
	renameFieldReplacement
	renameFieldPrefix
	renameFieldSuffix
	renameFieldNumbering
	renameFieldStart
	renameFieldStep
	renameFieldPadding
	renameFieldPosition
	renameFieldPolicy
	renameFieldCount
)

type renameAction int

const (
	renameActionNone renameAction = iota
	renameActionCancel
	renameActionApplied
)

type renameDialog struct {
	root  string
	paths []string

	mode   string
	policy batch.Policy

	numbering batch.Numbering

	pattern     string
	replacement string
	prefix      string
	suffix      string

	cursor  int
	editing bool
	input   string

	plan     batch.Plan
	planErr  error
	result   batch.Result
	applyErr error
	status   string
}

func newRenameDialog(root string, paths []string) *renameDialog {
	dialog := &renameDialog{
		root:      root,
		paths:     append([]string(nil), paths...),
		mode:      "find",
		policy:    batch.PolicyAbort,
		numbering: batch.Numbering{Start: 1, Step: 1, Position: batch.NumberSuffix},
	}
	dialog.rebuild()
	return dialog
}

func (d *renameDialog) options() batch.RenameOptions {
	options := batch.RenameOptions{
		Root:      d.root,
		Prefix:    d.prefix,
		Suffix:    d.suffix,
		Numbering: d.numbering,
		Policy:    d.policy,
	}
	if d.mode == "regex" {
		options.Regex = d.pattern
		options.Replacement = d.replacement
	} else {
		options.Find = d.pattern
		options.Replace = d.replacement
	}
	return options
}

func (d *renameDialog) rebuild() {
	d.plan, d.planErr = batch.PlanRename(d.paths, d.options())
}

func (d *renameDialog) handleKey(key tea.KeyMsg) renameAction {
	if d.editing {
		return d.handleEditKey(key)
	}

	switch key.String() {
	case "esc":
		return renameActionCancel
	case "up", "k":
		d.move(-1)
	case "down", "j":
		d.move(1)
	case "home", "g":
		d.cursor = 0
	case "end", "G":
		d.cursor = int(renameFieldCount) - 1
	case "left":
		d.adjust(-1)
	case "right":
		d.adjust(1)
	case "enter":
		if d.fieldIsChoice() {
			d.adjust(1)
		} else if d.fieldIsToggle() {
			d.numbering.Enabled = !d.numbering.Enabled
			d.rebuild()
		} else {
			d.startEdit()
		}
	case " ":
		if d.fieldIsToggle() {
			d.numbering.Enabled = !d.numbering.Enabled
			d.rebuild()
		}
	case "a":
		return d.apply()
	}
	return renameActionNone
}

func (d *renameDialog) handleEditKey(key tea.KeyMsg) renameAction {
	switch key.String() {
	case "esc":
		d.editing = false
		d.input = ""
		d.status = "Edit cancelled."
		return renameActionNone
	case "enter":
		if err := d.commitEdit(); err != nil {
			d.status = err.Error()
			return renameActionNone
		}
		d.editing = false
		d.input = ""
		d.rebuild()
		d.status = "Preview updated."
		return renameActionNone
	case "backspace":
		if d.input != "" {
			runes := []rune(d.input)
			d.input = string(runes[:len(runes)-1])
		}
	case "ctrl+u":
		d.input = ""
	default:
		switch key.Type {
		case tea.KeyRunes:
			d.input += string(key.Runes)
		case tea.KeySpace:
			d.input += " "
		}
	}
	return renameActionNone
}

func (d *renameDialog) move(delta int) {
	d.cursor += delta
	if d.cursor < 0 {
		d.cursor = 0
	}
	if d.cursor >= int(renameFieldCount) {
		d.cursor = int(renameFieldCount) - 1
	}
}

func (d *renameDialog) fieldIsChoice() bool {
	switch renameField(d.cursor) {
	case renameFieldMode, renameFieldPosition, renameFieldPolicy:
		return true
	}
	return false
}

func (d *renameDialog) fieldIsToggle() bool {
	return renameField(d.cursor) == renameFieldNumbering
}

func (d *renameDialog) adjust(delta int) {
	switch renameField(d.cursor) {
	case renameFieldMode:
		if d.mode == "find" {
			d.mode = "regex"
		} else {
			d.mode = "find"
		}
	case renameFieldPosition:
		if d.numbering.Position == batch.NumberSuffix {
			d.numbering.Position = batch.NumberPrefix
		} else {
			d.numbering.Position = batch.NumberSuffix
		}
	case renameFieldPolicy:
		switch d.policy {
		case batch.PolicyAbort:
			d.policy = batch.PolicySkip
		case batch.PolicySkip:
			d.policy = batch.PolicySuffix
		default:
			d.policy = batch.PolicyAbort
		}
	case renameFieldStart:
		d.numbering.Start = clampInt(d.numbering.Start+delta, 0, 1<<30)
	case renameFieldStep:
		d.numbering.Step = clampInt(d.numbering.Step+delta, 1, 1<<30)
	case renameFieldPadding:
		d.numbering.Padding = clampInt(d.numbering.Padding+delta, 0, 32)
	default:
		d.status = "This field is edited with enter."
		return
	}
	d.rebuild()
	d.status = ""
}

func (d *renameDialog) startEdit() {
	field := renameField(d.cursor)
	d.editing = true
	switch field {
	case renameFieldPattern:
		d.input = d.pattern
	case renameFieldReplacement:
		d.input = d.replacement
	case renameFieldPrefix:
		d.input = d.prefix
	case renameFieldSuffix:
		d.input = d.suffix
	case renameFieldStart:
		d.input = strconv.Itoa(d.numbering.Start)
	case renameFieldStep:
		d.input = strconv.Itoa(d.numbering.Step)
	case renameFieldPadding:
		d.input = strconv.Itoa(d.numbering.Padding)
	default:
		d.editing = false
		d.status = "This field is changed with left/right."
		return
	}
	d.status = "Enter applies the value, esc cancels."
}

func (d *renameDialog) commitEdit() error {
	value := strings.TrimSpace(d.input)
	switch renameField(d.cursor) {
	case renameFieldPattern:
		d.pattern = d.input
	case renameFieldReplacement:
		d.replacement = d.input
	case renameFieldPrefix:
		d.prefix = d.input
	case renameFieldSuffix:
		d.suffix = d.input
	case renameFieldStart:
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("start must be zero or a positive number")
		}
		d.numbering.Start = parsed
	case renameFieldStep:
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			return fmt.Errorf("step must be one or greater")
		}
		d.numbering.Step = parsed
	case renameFieldPadding:
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 || parsed > 32 {
			return fmt.Errorf("padding must be between 0 and 32")
		}
		d.numbering.Padding = parsed
	default:
		return fmt.Errorf("this field is changed with left/right")
	}
	return nil
}

func (d *renameDialog) apply() renameAction {
	d.rebuild()
	if d.planErr != nil {
		d.status = "Fix the pattern first: " + d.planErr.Error()
		return renameActionNone
	}
	if d.plan.Policy == batch.PolicyAbort && d.plan.Conflicts() > 0 {
		d.status = fmt.Sprintf("Cannot rename: %d conflicts. Change the policy or fix the names.", d.plan.Conflicts())
		return renameActionNone
	}
	if !d.plan.Ready() {
		d.status = "No entries would be renamed."
		return renameActionNone
	}
	result, err := d.plan.Apply()
	d.result = result
	d.applyErr = err
	if err != nil {
		d.status = "Partial rename: " + err.Error()
		return renameActionApplied
	}
	d.status = fmt.Sprintf("Renamed %d %s.", len(result.Done), plural(len(result.Done), "entry", "entries"))
	return renameActionApplied
}

func (d *renameDialog) value(field renameField) string {
	switch field {
	case renameFieldMode:
		return d.mode
	case renameFieldPattern:
		if d.mode == "regex" {
			return d.pattern
		}
		return d.pattern
	case renameFieldReplacement:
		return d.replacement
	case renameFieldPrefix:
		return d.prefix
	case renameFieldSuffix:
		return d.suffix
	case renameFieldNumbering:
		return onOff(d.numbering.Enabled)
	case renameFieldStart:
		return strconv.Itoa(d.numbering.Start)
	case renameFieldStep:
		return strconv.Itoa(d.numbering.Step)
	case renameFieldPadding:
		return strconv.Itoa(d.numbering.Padding)
	case renameFieldPosition:
		return d.numbering.Position.String()
	case renameFieldPolicy:
		return d.policy.String()
	}
	return ""
}

var renameFieldLabels = []string{
	"Mode",
	"Find / regex",
	"Replacement",
	"Prefix",
	"Suffix",
	"Numbering",
	"Start",
	"Step",
	"Padding",
	"Position",
	"Collision",
}

func (d *renameDialog) view(styles theme.Styles, width, height int) string {
	boxWidth := width - 8
	if boxWidth > 92 {
		boxWidth = 92
	}
	if boxWidth < 40 {
		boxWidth = maxInt(24, width-2)
	}
	textWidth := maxInt(16, boxWidth-4)

	lines := []string{
		styles.Title.Render("Batch rename"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("%d selected  ·  %s", len(d.paths), d.root), textWidth)),
		"",
	}

	fieldBudget := 11
	if height < 26 {
		fieldBudget = 8
	}
	start := 0
	if d.cursor >= fieldBudget {
		start = d.cursor - fieldBudget + 1
	}
	end := start + fieldBudget
	if end > int(renameFieldCount) {
		end = int(renameFieldCount)
	}
	for index := start; index < end; index++ {
		field := renameField(index)
		prefix := "  "
		style := styles.Body
		if index == d.cursor {
			prefix = styles.Accent.Render("› ")
			style = styles.Accent
		}
		value := d.value(field)
		if index == d.cursor && d.editing {
			value = d.input + "_"
		}
		if value == "" {
			value = "(empty)"
		}
		line := fmt.Sprintf("%-14s  %s", renameFieldLabels[index], value)
		lines = append(lines, prefix+style.Render(truncatePlain(line, maxInt(8, width-4))))
	}

	lines = append(lines, "")
	switch {
	case d.planErr != nil:
		lines = append(lines, styles.Error.Render(truncatePlain(d.planErr.Error(), textWidth)))
	case d.plan.Conflicts() > 0:
		lines = append(lines, styles.Warning.Render(truncatePlain(
			fmt.Sprintf("%d conflicts or invalid names", d.plan.Conflicts()), textWidth)))
	default:
		lines = append(lines, styles.Muted.Render(truncatePlain(
			fmt.Sprintf("%d changes ready", len(d.plan.Changes)), textWidth)))
	}

	lines = append(lines, styles.Muted.Bold(true).Render("Preview"))
	previewBudget := height - len(lines) - 5
	if previewBudget < 1 {
		previewBudget = 1
	}
	shown := 0
	for _, change := range d.plan.Changes {
		if shown >= previewBudget {
			break
		}
		marker := "  "
		style := styles.Muted
		reason := ""
		switch change.Status {
		case batch.StatusOK:
			marker = styles.Success.Render("✓ ")
		case batch.StatusUnchanged:
			marker = "· "
		case batch.StatusSkip:
			marker = styles.Warning.Render("skip ")
			reason = " · " + change.Reason
		case batch.StatusConflict:
			marker = styles.Error.Render("! ")
			reason = " · " + change.Reason
		case batch.StatusInvalid:
			marker = styles.Error.Render("! ")
			reason = " · " + change.Reason
		default:
			style = styles.Body
		}
		old := filepath.Base(change.Old)
		next := filepath.Base(change.New)
		if change.Status == batch.StatusUnchanged {
			next = "(unchanged)"
		}
		line := "  " + old + "  →  " + next + reason
		lines = append(lines, marker+style.Render(truncatePlain(line, maxInt(12, width-6))))
		shown++
	}
	if shown < len(d.plan.Changes) {
		lines = append(lines, styles.Muted.Render(truncatePlain(
			fmt.Sprintf("  … and %d more", len(d.plan.Changes)-shown), textWidth)))
	}

	if d.status != "" {
		lines = append(lines, "", styles.Warning.Render(truncatePlain(d.status, textWidth)))
	}
	hints := "enter edit/cycle  space toggle  left/right adjust  a apply  esc cancel"
	lines = append(lines, "", styles.Muted.Render(truncatePlain(hints, textWidth)))
	if len(lines) > maxInt(1, height-2) {
		lines = lines[:maxInt(1, height-2)]
	}
	return styles.Popup.Width(boxWidth).Render(strings.Join(lines, "\n"))
}
