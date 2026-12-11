package batch

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
)

// MovePolicy selects how destination collisions are handled.
type MovePolicy int

const (
	// MoveAbort refuses the plan when any destination is blocked.
	MoveAbort MovePolicy = iota
	// MoveSkip moves the clean entries and leaves blocked ones alone.
	MoveSkip
	// MoveSuffix adds a numeric suffix until the destination is free.
	MoveSuffix
	// MoveOverwrite replaces the destination after explicit confirmation.
	MoveOverwrite
)

// String returns the policy name used in the UI.
func (p MovePolicy) String() string {
	switch p {
	case MoveSkip:
		return "skip"
	case MoveSuffix:
		return "auto-suffix"
	case MoveOverwrite:
		return "overwrite"
	default:
		return "abort"
	}
}

// ParseMovePolicy converts a move collision policy name.
func ParseMovePolicy(value string) (MovePolicy, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "abort", "":
		return MoveAbort, nil
	case "skip":
		return MoveSkip, nil
	case "auto-suffix", "suffix":
		return MoveSuffix, nil
	case "overwrite":
		return MoveOverwrite, nil
	default:
		return MoveAbort, fmt.Errorf("unknown move policy %q", value)
	}
}

// RuleKind selects how a move rule matches.
type RuleKind int

const (
	// RuleGlob matches with doublestar globs.
	RuleGlob RuleKind = iota
	// RuleRegex matches with a Go regular expression.
	RuleRegex
)

// String returns the rule kind name.
func (k RuleKind) String() string {
	if k == RuleRegex {
		return "regex"
	}
	return "glob"
}

// ParseRuleKind converts a rule kind name.
func ParseRuleKind(value string) (RuleKind, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "glob", "":
		return RuleGlob, nil
	case "regex":
		return RuleRegex, nil
	default:
		return RuleGlob, fmt.Errorf("unknown rule kind %q", value)
	}
}

// MoveRule is one ordered move rule. The first matching rule wins.
type MoveRule struct {
	Name        string
	Kind        RuleKind
	Pattern     string
	Destination string
	CreateDirs  bool
}

// MoveOptions describe a batch move.
type MoveOptions struct {
	Root   string
	Rules  []MoveRule
	Policy MovePolicy
}

// MoveChange is one planned move.
type MoveChange struct {
	Old      string
	New      string
	Rule     int
	RuleName string
	Status   ChangeStatus
	Reason   string
}

// MovePlan is a preview of matched moves. Changes outside a rule keep
// StatusUnmatched and are never moved.
type MovePlan struct {
	Root    string
	Changes []MoveChange
	Policy  MovePolicy
	Rules   int
}

// Conflicts counts invalid destinations and blocked collisions.
func (p MovePlan) Conflicts() int {
	count := 0
	for _, change := range p.Changes {
		switch change.Status {
		case StatusConflict, StatusInvalid:
			count++
		}
	}
	return count
}

// Overwrites counts destinations that would be replaced.
func (p MovePlan) Overwrites() int {
	count := 0
	for _, change := range p.Changes {
		if change.Status == StatusOverwrite {
			count++
		}
	}
	return count
}

// Ready reports whether at least one entry will move.
func (p MovePlan) Ready() bool {
	for _, change := range p.Changes {
		if change.Status == StatusOK || change.Status == StatusOverwrite {
			return true
		}
	}
	return false
}

// Unmatched returns the entries that no rule matched.
func (p MovePlan) Unmatched() []MoveChange {
	unmatched := make([]MoveChange, 0)
	for _, change := range p.Changes {
		if change.Status == StatusUnmatched {
			unmatched = append(unmatched, change)
		}
	}
	return unmatched
}

// PlanMove builds a preview for paths under opts.Root.
func PlanMove(paths []string, opts MoveOptions, now time.Time) (MovePlan, error) {
	plan := MovePlan{Policy: opts.Policy, Rules: len(opts.Rules)}
	if len(paths) == 0 {
		return plan, errors.New("select at least one entry")
	}
	if opts.Policy < MoveAbort || opts.Policy > MoveOverwrite {
		return plan, fmt.Errorf("unknown move policy %d", opts.Policy)
	}
	if len(opts.Rules) == 0 {
		return plan, errors.New("add at least one move rule")
	}
	if now.IsZero() {
		now = time.Now()
	}

	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return plan, err
	}
	plan.Root = root

	type compiledRule struct {
		rule  MoveRule
		regex *regexp.Regexp
	}
	compiled := make([]compiledRule, 0, len(opts.Rules))
	for index, rule := range opts.Rules {
		if strings.TrimSpace(rule.Pattern) == "" {
			return plan, fmt.Errorf("rule %d has an empty pattern", index+1)
		}
		if strings.TrimSpace(rule.Destination) == "" {
			return plan, fmt.Errorf("rule %d has an empty destination", index+1)
		}
		entry := compiledRule{rule: rule}
		if rule.Kind == RuleRegex {
			pattern, err := regexp.Compile(rule.Pattern)
			if err != nil {
				return plan, fmt.Errorf("rule %d: invalid regular expression: %w", index+1, err)
			}
			entry.regex = pattern
		} else if !doublestar.ValidatePattern(rule.Pattern) {
			return plan, fmt.Errorf("rule %d: invalid glob %q", index+1, rule.Pattern)
		}
		compiled = append(compiled, entry)
	}

	cleaned := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, input := range paths {
		absolute, err := filepath.Abs(input)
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
	for _, item := range cleaned {
		oldSet[item] = struct{}{}
	}

	changes := make([]MoveChange, 0, len(cleaned))
	for _, item := range cleaned {
		change := MoveChange{Old: item, Rule: -1}
		info, statErr := os.Lstat(item)
		if statErr != nil {
			change.Status = StatusInvalid
			change.Reason = statErr.Error()
			changes = append(changes, change)
			continue
		}
		relative, err := filepath.Rel(root, item)
		if err != nil {
			change.Status = StatusInvalid
			change.Reason = err.Error()
			changes = append(changes, change)
			continue
		}
		name := filepath.Base(item)
		matched := false
		for index, entry := range compiled {
			groups, ok := matchMoveRule(entry.rule, entry.regex, name, filepath.ToSlash(relative))
			if !ok {
				continue
			}
			change.Rule = index
			change.RuleName = entry.rule.Name
			if change.RuleName == "" {
				change.RuleName = "Rule " + strconv.Itoa(index+1)
			}
			destination, err := expandMoveTemplate(entry.rule.Destination, item, root, name, info, groups, now)
			if err != nil {
				change.Status = StatusInvalid
				change.Reason = err.Error()
				matched = true
				break
			}
			change.New = destination
			matched = true
			break
		}
		if !matched {
			change.Status = StatusUnmatched
			change.Reason = "no rule matched"
			changes = append(changes, change)
			continue
		}
		if change.Status == StatusInvalid {
			changes = append(changes, change)
			continue
		}
		if change.New == change.Old {
			change.Status = StatusUnchanged
			changes = append(changes, change)
			continue
		}
		if !within(root, change.New) {
			change.Status = StatusInvalid
			change.Reason = "destination is outside the selected root"
			changes = append(changes, change)
			continue
		}
		if info.IsDir() && within(change.Old, change.New) {
			change.Status = StatusInvalid
			change.Reason = "destination is inside the source directory"
			changes = append(changes, change)
			continue
		}
		if reason := invalidName(filepath.Base(change.New)); reason != "" {
			change.Status = StatusInvalid
			change.Reason = reason
			changes = append(changes, change)
			continue
		}
		if !opts.Rules[change.Rule].CreateDirs {
			parent := filepath.Dir(change.New)
			if info, err := os.Stat(parent); err != nil || !info.IsDir() {
				change.Status = StatusInvalid
				change.Reason = "destination directory does not exist"
				changes = append(changes, change)
				continue
			}
		}
		change.Status = StatusOK
		changes = append(changes, change)
	}

	resolveMoveConflicts(changes, oldSet, opts.Policy)
	plan.Changes = changes
	return plan, nil
}

func matchMoveRule(rule MoveRule, pattern *regexp.Regexp, name, relative string) ([]string, bool) {
	if rule.Kind == RuleRegex {
		if groups := pattern.FindStringSubmatch(relative); groups != nil {
			return groups, true
		}
		if groups := pattern.FindStringSubmatch(name); groups != nil {
			return groups, true
		}
		return nil, false
	}
	target := name
	if strings.Contains(rule.Pattern, "/") {
		target = relative
	}
	matched, err := doublestar.Match(rule.Pattern, target)
	if err != nil || !matched {
		return nil, false
	}
	return nil, true
}

func resolveMoveConflicts(changes []MoveChange, oldSet map[string]struct{}, policy MovePolicy) {
	counts := make(map[string]int, len(changes))
	for _, change := range changes {
		if change.Status == StatusOK {
			counts[change.New]++
		}
	}
	reserved := make(map[string]struct{}, len(changes))
	for item := range oldSet {
		reserved[item] = struct{}{}
	}

	for index := range changes {
		change := &changes[index]
		if change.Status != StatusOK {
			continue
		}
		reason := ""
		if counts[change.New] > 1 {
			reason = "another selected entry uses this destination"
		} else if _, selected := oldSet[change.New]; selected {
			reason = "destination is another selected entry"
		} else if _, err := os.Lstat(change.New); err == nil {
			reason = "destination already exists"
		}
		if reason == "" {
			delete(reserved, change.Old)
			reserved[change.New] = struct{}{}
			continue
		}

		switch policy {
		case MoveSkip:
			change.Status = StatusSkip
			change.Reason = reason
		case MoveSuffix:
			change.New = uniqueName(change.New, reserved)
			delete(reserved, change.Old)
			reserved[change.New] = struct{}{}
		case MoveOverwrite:
			if strings.Contains(reason, "selected entry") {
				change.Status = StatusConflict
				change.Reason = reason
				continue
			}
			change.Status = StatusOverwrite
			change.Reason = reason
		default:
			change.Status = StatusConflict
			change.Reason = reason
		}
	}
}

func expandMoveTemplate(template, source, root, name string, info fs.FileInfo, groups []string, now time.Time) (string, error) {
	relative, err := filepath.Rel(root, source)
	if err != nil {
		return "", err
	}
	relative = filepath.ToSlash(relative)
	extension := ""
	stem := name
	if !info.IsDir() {
		extension = filepath.Ext(name)
		if strings.HasPrefix(name, ".") && strings.Count(name, ".") == 1 {
			extension = ""
		}
		stem = strings.TrimSuffix(name, extension)
	}

	stamp := info.ModTime()
	if stamp.IsZero() {
		stamp = now
	}
	tokens := map[string]string{
		"name":  stem,
		"stem":  stem,
		"base":  name,
		"ext":   extension,
		"rel":   relative,
		"dir":   path.Dir(relative),
		"date":  stamp.Format("2006-01-02"),
		"year":  stamp.Format("2006"),
		"month": stamp.Format("01"),
		"day":   stamp.Format("02"),
	}

	expanded, err := replaceTemplateTokens(template, tokens, groups)
	if err != nil {
		return "", err
	}
	expanded = filepath.FromSlash(expanded)
	keepName := strings.HasSuffix(expanded, string(filepath.Separator)) ||
		strings.HasSuffix(template, "/") || strings.HasSuffix(template, `\`)
	if keepName {
		expanded = filepath.Join(expanded, name)
	}
	if filepath.IsAbs(expanded) {
		return filepath.Clean(expanded), nil
	}
	return filepath.Clean(filepath.Join(root, expanded)), nil
}

var templateToken = regexp.MustCompile(`\$\{([^}]+)\}`)

func replaceTemplateTokens(template string, tokens map[string]string, groups []string) (string, error) {
	var buildErr error
	replaced := templateToken.ReplaceAllStringFunc(template, func(match string) string {
		key := strings.TrimSuffix(strings.TrimPrefix(match, "${"), "}")
		if value, ok := tokens[key]; ok {
			return value
		}
		if number, err := strconv.Atoi(key); err == nil {
			if number >= 0 && number < len(groups) {
				return groups[number]
			}
			buildErr = fmt.Errorf("capture group ${%d} is missing", number)
			return ""
		}
		buildErr = fmt.Errorf("unknown template token ${%s}", key)
		return ""
	})
	if buildErr != nil {
		return "", buildErr
	}
	return replaced, nil
}

// MoveResult is the set of moves that ran. Undo moves them back.
type MoveResult struct {
	Done []MoveChange
}

// Apply runs the move plan. Overwrite policies require confirmOverwrite true,
// so a replacement is never silent. A partial run returns the completed moves
// with the error.
func (p MovePlan) Apply(confirmOverwrite bool) (MoveResult, error) {
	var result MoveResult
	if p.Policy == MoveAbort && p.Conflicts() > 0 {
		return result, fmt.Errorf("cannot move: %d conflicts or invalid destinations", p.Conflicts())
	}
	if p.Overwrites() > 0 && (p.Policy != MoveOverwrite || !confirmOverwrite) {
		return result, errors.New("overwriting needs explicit confirmation")
	}
	for _, change := range p.Changes {
		if change.Status != StatusOK && change.Status != StatusOverwrite {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(change.New), 0o755); err != nil {
			return result, fmt.Errorf("create %s: %w", filepath.Dir(change.New), err)
		}
		if change.Status == StatusOverwrite {
			if err := os.RemoveAll(change.New); err != nil {
				return result, fmt.Errorf("replace %s: %w", filepath.Base(change.New), err)
			}
		} else if _, err := os.Lstat(change.New); err == nil {
			return result, fmt.Errorf("refusing to overwrite %s", filepath.Base(change.New))
		}
		if err := movePath(change.Old, change.New); err != nil {
			return result, fmt.Errorf("move %s: %w", filepath.Base(change.Old), err)
		}
		result.Done = append(result.Done, change)
	}
	return result, nil
}

// Undo moves the completed entries back to their original paths.
func (r MoveResult) Undo() error {
	problems := make([]error, 0)
	for index := len(r.Done) - 1; index >= 0; index-- {
		change := r.Done[index]
		if _, err := os.Lstat(change.Old); err == nil {
			problems = append(problems, fmt.Errorf("cannot restore %s: original path exists", filepath.Base(change.Old)))
			continue
		}
		if err := os.MkdirAll(filepath.Dir(change.Old), 0o755); err != nil {
			problems = append(problems, fmt.Errorf("restore %s: %w", filepath.Base(change.Old), err))
			continue
		}
		if err := movePath(change.New, change.Old); err != nil {
			problems = append(problems, fmt.Errorf("restore %s: %w", filepath.Base(change.Old), err))
		}
	}
	return errors.Join(problems...)
}

// movePath renames and falls back to a verified copy and delete when the
// rename crosses filesystems.
func movePath(source, destination string) error {
	if err := os.Rename(source, destination); err == nil {
		return nil
	}
	if err := copyPath(source, destination); err != nil {
		_ = os.RemoveAll(destination)
		return err
	}
	ok, err := sameTree(source, destination)
	if err != nil {
		return err
	}
	if !ok {
		_ = os.RemoveAll(destination)
		return errors.New("copy verification failed")
	}
	return os.RemoveAll(source)
}

func copyPath(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	mode := info.Mode()
	switch {
	case mode&os.ModeSymlink != 0:
		target, err := os.Readlink(source)
		if err != nil {
			return err
		}
		return os.Symlink(target, destination)
	case mode.IsDir():
		if err := os.MkdirAll(destination, mode.Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return os.Chtimes(destination, info.ModTime(), info.ModTime())
	case mode.IsRegular():
		if err := copyFile(source, destination, mode.Perm()); err != nil {
			return err
		}
		return os.Chtimes(destination, info.ModTime(), info.ModTime())
	default:
		return fmt.Errorf("unsupported file type %s", mode.String())
	}
}

func copyFile(source, destination string, perm fs.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return err
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		return err
	}
	return output.Close()
}

func sameTree(left, right string) (bool, error) {
	leftFiles, leftBytes, err := treeSize(left)
	if err != nil {
		return false, err
	}
	rightFiles, rightBytes, err := treeSize(right)
	if err != nil {
		return false, err
	}
	return leftFiles == rightFiles && leftBytes == rightBytes, nil
}

func treeSize(root string) (files int64, bytes int64, err error) {
	info, err := os.Lstat(root)
	if err != nil {
		return 0, 0, err
	}
	if info.Mode().IsRegular() {
		return 1, info.Size(), nil
	}
	if !info.IsDir() {
		return 0, 0, nil
	}
	err = filepath.WalkDir(root, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes, err
}
