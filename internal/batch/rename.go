// Package batch plans and applies bulk file renames. Every change is previewed
// before it runs, conflicts are never overwritten silently, and a finished or
// partial run can be undone for the rest of the session.
package batch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Policy selects how conflicts are handled.
type Policy int

const (
	// PolicyAbort refuses to apply a plan with conflicts or invalid names.
	PolicyAbort Policy = iota
	// PolicySkip renames the clean changes and leaves conflicting ones alone.
	PolicySkip
	// PolicySuffix adds a numeric suffix until the target is free.
	PolicySuffix
)

// String returns the policy name used in the UI and configuration.
func (p Policy) String() string {
	switch p {
	case PolicySkip:
		return "skip"
	case PolicySuffix:
		return "auto-suffix"
	default:
		return "abort"
	}
}

// ParsePolicy converts a policy name.
func ParsePolicy(value string) (Policy, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "abort", "":
		return PolicyAbort, nil
	case "skip":
		return PolicySkip, nil
	case "auto-suffix", "suffix":
		return PolicySuffix, nil
	default:
		return PolicyAbort, fmt.Errorf("unknown collision policy %q", value)
	}
}

// NumberPosition says where a sequence number is inserted.
type NumberPosition int

const (
	// NumberSuffix places the number before the extension of a file and after
	// a directory name.
	NumberSuffix NumberPosition = iota
	// NumberPrefix places the number at the start of the name.
	NumberPrefix
)

// String returns the position name used in the UI.
func (p NumberPosition) String() string {
	if p == NumberPrefix {
		return "prefix"
	}
	return "suffix"
}

// ParseNumberPosition converts a position name.
func ParseNumberPosition(value string) (NumberPosition, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "suffix", "":
		return NumberSuffix, nil
	case "prefix":
		return NumberPrefix, nil
	default:
		return NumberSuffix, fmt.Errorf("unknown number position %q", value)
	}
}

// Numbering configures a sequence added to every generated name.
type Numbering struct {
	Enabled  bool
	Start    int
	Step     int
	Padding  int
	Position NumberPosition
}

// RenameOptions describe one batch transform. Regex and Replacement are used
// when Regex is not empty; otherwise Find and Replace run as a literal swap.
// Numbering runs next, then Prefix and Suffix.
type RenameOptions struct {
	Root        string
	Regex       string
	Replacement string
	Find        string
	Replace     string
	Prefix      string
	Suffix      string
	Numbering   Numbering
	Policy      Policy
}

// ChangeStatus is the outcome of planning one path.
type ChangeStatus string

const (
	// StatusOK means the rename can run.
	StatusOK ChangeStatus = "ok"
	// StatusUnchanged means the transform produced the same name.
	StatusUnchanged ChangeStatus = "unchanged"
	// StatusConflict means the target is taken or shared by another change.
	StatusConflict ChangeStatus = "conflict"
	// StatusSkip means a conflict is skipped by the chosen policy.
	StatusSkip ChangeStatus = "skip"
	// StatusInvalid means the generated name or destination is not allowed.
	StatusInvalid ChangeStatus = "invalid"
	// StatusUnmatched means no move rule matched the entry.
	StatusUnmatched ChangeStatus = "unmatched"
	// StatusOverwrite means the destination is replaced after confirmation.
	StatusOverwrite ChangeStatus = "overwrite"
)

// Change is one planned rename.
type Change struct {
	Old    string
	New    string
	Status ChangeStatus
	Reason string
}

// Plan is a preview of a batch rename.
type Plan struct {
	Root    string
	Changes []Change
	Policy  Policy
}

// Conflicts counts conflicts and invalid names that block an abort plan.
func (p Plan) Conflicts() int {
	count := 0
	for _, change := range p.Changes {
		switch change.Status {
		case StatusConflict, StatusInvalid:
			count++
		}
	}
	return count
}

// Ready reports whether at least one change will run.
func (p Plan) Ready() bool {
	for _, change := range p.Changes {
		if change.Status == StatusOK {
			return true
		}
	}
	return false
}

// PlanRename builds a preview for paths under opts.Root.
func PlanRename(paths []string, opts RenameOptions) (Plan, error) {
	plan := Plan{Root: opts.Root, Policy: opts.Policy}
	if len(paths) == 0 {
		return plan, errors.New("select at least one entry")
	}
	if opts.Policy < PolicyAbort || opts.Policy > PolicySuffix {
		return plan, fmt.Errorf("unknown collision policy %d", opts.Policy)
	}
	if opts.Numbering.Enabled {
		if opts.Numbering.Start < 0 {
			return plan, errors.New("numbering start must be zero or greater")
		}
		if opts.Numbering.Step < 1 {
			return plan, errors.New("numbering step must be one or greater")
		}
		if opts.Numbering.Padding < 0 || opts.Numbering.Padding > 32 {
			return plan, errors.New("numbering padding must be between 0 and 32")
		}
	}

	var pattern *regexp.Regexp
	if opts.Regex != "" {
		compiled, err := regexp.Compile(opts.Regex)
		if err != nil {
			return plan, fmt.Errorf("invalid regular expression: %w", err)
		}
		pattern = compiled
	}

	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return plan, err
	}
	plan.Root = root

	cleaned := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return plan, err
		}
		absolute = filepath.Clean(absolute)
		if !within(root, absolute) {
			return plan, fmt.Errorf("%s is outside the selected root %s", absolute, root)
		}
		if _, exists := seen[absolute]; exists {
			continue
		}
		seen[absolute] = struct{}{}
		cleaned = append(cleaned, absolute)
	}
	sort.Strings(cleaned)

	oldSet := make(map[string]struct{}, len(cleaned))
	for _, path := range cleaned {
		oldSet[path] = struct{}{}
	}

	changes := make([]Change, 0, len(cleaned))
	for index, path := range cleaned {
		change := Change{Old: path}
		info, statErr := os.Lstat(path)
		if statErr != nil {
			change.Status = StatusInvalid
			change.Reason = statErr.Error()
			changes = append(changes, change)
			continue
		}
		name := filepath.Base(path)
		next, transformErr := TransformName(name, info.IsDir(), index, pattern, opts)
		if transformErr != nil {
			change.Status = StatusInvalid
			change.Reason = transformErr.Error()
			changes = append(changes, change)
			continue
		}
		change.New = filepath.Join(filepath.Dir(path), next)
		if next == name || change.New == path {
			change.New = path
			change.Status = StatusUnchanged
			changes = append(changes, change)
			continue
		}
		if reason := invalidName(next); reason != "" {
			change.Status = StatusInvalid
			change.Reason = reason
			changes = append(changes, change)
			continue
		}
		change.Status = StatusOK
		changes = append(changes, change)
	}

	resolveConflicts(changes, oldSet, opts.Policy)
	plan.Changes = changes
	return plan, nil
}

// TransformName applies the configured transform to one base name.
func TransformName(name string, isDir bool, index int, pattern *regexp.Regexp, opts RenameOptions) (string, error) {
	next := name
	switch {
	case pattern != nil:
		next = pattern.ReplaceAllString(next, opts.Replacement)
	case opts.Find != "":
		next = strings.ReplaceAll(next, opts.Find, opts.Replace)
	}

	if opts.Numbering.Enabled {
		width := opts.Numbering.Padding
		number := opts.Numbering.Start + index*opts.Numbering.Step
		label := strconv.Itoa(number)
		if width > 0 && len(label) < width {
			label = strings.Repeat("0", width-len(label)) + label
		}
		if opts.Numbering.Position == NumberPrefix {
			next = label + " " + next
		} else if isDir {
			next += " " + label
		} else {
			next = insertBeforeExtension(next, " "+label)
		}
	}

	if opts.Prefix != "" {
		next = opts.Prefix + next
	}
	if opts.Suffix != "" {
		if isDir {
			next += opts.Suffix
		} else {
			next = insertBeforeExtension(next, opts.Suffix)
		}
	}
	return next, nil
}

func insertBeforeExtension(name, insert string) string {
	if strings.TrimSpace(name) == "" {
		return name + insert
	}
	if strings.HasPrefix(name, ".") && strings.Count(name, ".") == 1 {
		return name + insert
	}
	extension := filepath.Ext(name)
	if extension == "" || extension == "." {
		return name + insert
	}
	return strings.TrimSuffix(name, extension) + insert + extension
}

func invalidName(name string) string {
	if name == "" || name == "." || name == ".." {
		return "name is empty or reserved"
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return "name contains a path separator"
	}
	if len(name) > 255 {
		return "name is longer than 255 bytes"
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return "name ends with a space or dot"
	}
	stem := name
	if extension := filepath.Ext(stem); extension != "" {
		stem = strings.TrimSuffix(stem, extension)
	}
	upper := strings.ToUpper(stem)
	reserved := map[string]struct{}{
		"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	}
	if _, ok := reserved[upper]; ok {
		return "name is reserved on Windows"
	}
	for prefix := range map[string]struct{}{"COM": {}, "LPT": {}} {
		if strings.HasPrefix(upper, prefix) && len(upper) == len(prefix)+1 {
			if upper[len(prefix)] >= '1' && upper[len(prefix)] <= '9' {
				return "name is reserved on Windows"
			}
		}
	}
	return ""
}

func resolveConflicts(changes []Change, oldSet map[string]struct{}, policy Policy) {
	counts := make(map[string]int, len(changes))
	for _, change := range changes {
		if change.Status == StatusOK {
			counts[change.New]++
		}
	}

	reserved := make(map[string]struct{}, len(changes))
	for path := range oldSet {
		reserved[path] = struct{}{}
	}

	for index := range changes {
		change := &changes[index]
		if change.Status != StatusOK {
			continue
		}
		reason := ""
		if counts[change.New] > 1 {
			reason = "another selected entry uses this name"
		} else if _, targetSelected := oldSet[change.New]; targetSelected {
			reason = "target is another selected entry"
		} else if _, err := os.Lstat(change.New); err == nil {
			reason = "target already exists"
		}
		if reason == "" {
			delete(reserved, change.Old)
			reserved[change.New] = struct{}{}
			continue
		}

		switch policy {
		case PolicySkip:
			change.Status = StatusSkip
			change.Reason = reason
		case PolicySuffix:
			change.New = uniqueName(change.New, reserved)
			change.Reason = ""
			delete(reserved, change.Old)
			reserved[change.New] = struct{}{}
		default:
			change.Status = StatusConflict
			change.Reason = reason
		}
	}
}

// uniqueName returns path with a numeric suffix that is not in reserved. The
// number goes before the extension of a file and after a directory name.
func uniqueName(path string, reserved map[string]struct{}) string {
	directory := filepath.Dir(path)
	base := filepath.Base(path)
	isDir := false
	if info, err := os.Lstat(path); err == nil {
		isDir = info.IsDir()
	}
	for counter := 2; ; counter++ {
		label := " (" + strconv.Itoa(counter) + ")"
		candidate := base
		if isDir {
			candidate += label
		} else {
			candidate = insertBeforeExtension(base, label)
		}
		next := filepath.Join(directory, candidate)
		if _, used := reserved[next]; used {
			continue
		}
		if _, err := os.Lstat(next); err == nil {
			continue
		}
		return next
	}
}

// Result is the set of renames that ran. Undo reverses them.
type Result struct {
	Done []Change
}

// Apply runs the plan. With PolicyAbort any conflict or invalid name stops the
// batch before the first rename. Otherwise clean changes run and skipped entries
// are reported in the plan.
func (p Plan) Apply() (Result, error) {
	var result Result
	if p.Policy == PolicyAbort && p.Conflicts() > 0 {
		return result, fmt.Errorf("cannot apply: %d conflicts or invalid names", p.Conflicts())
	}
	for _, change := range p.Changes {
		if change.Status != StatusOK {
			continue
		}
		if info, err := os.Lstat(change.New); err == nil {
			oldInfo, oldErr := os.Lstat(change.Old)
			if oldErr != nil || !os.SameFile(info, oldInfo) {
				return result, fmt.Errorf("refusing to overwrite %s", filepath.Base(change.New))
			}
		}
		if err := os.Rename(change.Old, change.New); err != nil {
			return result, fmt.Errorf("rename %s: %w", filepath.Base(change.Old), err)
		}
		result.Done = append(result.Done, change)
	}
	return result, nil
}

// Undo reverses the applied renames in reverse order. It keeps going after a
// failure and returns every error joined.
func (r Result) Undo() error {
	problems := make([]error, 0)
	for index := len(r.Done) - 1; index >= 0; index-- {
		change := r.Done[index]
		if err := os.Rename(change.New, change.Old); err != nil {
			problems = append(problems, fmt.Errorf("restore %s: %w", filepath.Base(change.Old), err))
		}
	}
	return errors.Join(problems...)
}

// within reports whether path is root or below it.
func within(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}
