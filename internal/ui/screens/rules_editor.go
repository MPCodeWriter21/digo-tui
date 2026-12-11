package screens

import (
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// ruleClauseTypes is the order the editor cycles clause types in.
var ruleClauseTypes = []analyzer.ClauseType{
	analyzer.ClauseSize,
	analyzer.ClauseSizeSamples,
	analyzer.ClauseFullHash,
	analyzer.ClauseFullBytes,
	analyzer.ClauseName,
	analyzer.ClauseMediaName,
	analyzer.ClauseMediaNameFuzzy,
}

// ruleParamEdit holds the text input for one clause parameter.
type ruleParamEdit struct {
	group  int
	clause int
	kind   analyzer.ClauseType
	input  string
	notice string
}

// ruleEditor is the Duplicates screen rule editor. Clauses inside a group are
// AND-ed and the groups are OR-ed.
type ruleEditor struct {
	groups [][]analyzer.DuplicateClause
	// cursor is the flat clause index across every group.
	cursor int
	edit   *ruleParamEdit
	notice string
	// sampleSize and fuzzyThreshold are the configured defaults, shown when a
	// clause leaves its parameter at zero.
	sampleSize     int64
	fuzzyThreshold float64
}

func newRuleEditor(options DuplicateOptions) *ruleEditor {
	rules := options.Rules
	if rules.Empty() {
		rules = analyzer.LegacyDuplicateRules(options.Strategy, options.SampleSize, options.FuzzyThreshold)
	}
	editor := &ruleEditor{sampleSize: options.SampleSize, fuzzyThreshold: options.FuzzyThreshold}
	for _, group := range rules.Groups {
		clauses := append([]analyzer.DuplicateClause(nil), group.Clauses...)
		if len(clauses) == 0 {
			continue
		}
		editor.groups = append(editor.groups, clauses)
	}
	if len(editor.groups) == 0 {
		editor.groups = [][]analyzer.DuplicateClause{{{Type: analyzer.ClauseSize}}}
	}
	return editor
}

// positions is one (group, clause) pair per editable clause.
type rulePosition struct {
	group  int
	clause int
}

func (e *ruleEditor) positions() []rulePosition {
	out := make([]rulePosition, 0)
	for groupIndex, group := range e.groups {
		for clauseIndex := range group {
			out = append(out, rulePosition{group: groupIndex, clause: clauseIndex})
		}
	}
	return out
}

func (e *ruleEditor) current() (rulePosition, bool) {
	positions := e.positions()
	if e.cursor < 0 || e.cursor >= len(positions) {
		return rulePosition{}, false
	}
	return positions[e.cursor], true
}

func (e *ruleEditor) move(delta int) {
	positions := e.positions()
	next := e.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(positions) {
		next = len(positions) - 1
	}
	if next < 0 {
		next = 0
	}
	e.cursor = next
}

// rules converts the draft back to the analyzer model.
func (e *ruleEditor) rules() analyzer.DuplicateRules {
	rules := analyzer.DuplicateRules{Groups: make([]analyzer.DuplicateRuleGroup, 0, len(e.groups))}
	for _, group := range e.groups {
		rules.Groups = append(rules.Groups, analyzer.DuplicateRuleGroup{
			Clauses: append([]analyzer.DuplicateClause(nil), group...),
		})
	}
	return rules
}

func (e *ruleEditor) addClause() {
	position, ok := e.current()
	if !ok {
		e.groups = append(e.groups, []analyzer.DuplicateClause{{Type: analyzer.ClauseSize}})
		e.cursor = 0
		return
	}
	group := e.groups[position.group]
	if len(group) >= len(ruleClauseTypes) {
		e.notice = "This group already uses every clause type."
		return
	}
	kind := e.freeType(group)
	group = append(group, analyzer.DuplicateClause{Type: kind})
	e.groups[position.group] = group
	e.cursor = e.flatIndex(position.group, len(group)-1)
	e.notice = ""
}

func (e *ruleEditor) addGroup() {
	kind := analyzer.ClauseSize
	e.groups = append(e.groups, []analyzer.DuplicateClause{{Type: kind}})
	e.cursor = e.flatIndex(len(e.groups)-1, 0)
	e.notice = ""
}

func (e *ruleEditor) removeClause() {
	position, ok := e.current()
	if !ok {
		return
	}
	group := e.groups[position.group]
	if len(group) <= 1 {
		if len(e.groups) <= 1 {
			e.notice = "Keep at least one rule group."
			return
		}
		e.groups = append(e.groups[:position.group], e.groups[position.group+1:]...)
	} else {
		group = append(group[:position.clause], group[position.clause+1:]...)
		e.groups[position.group] = group
	}
	if e.cursor >= len(e.positions()) {
		e.cursor = len(e.positions()) - 1
	}
	if e.cursor < 0 {
		e.cursor = 0
	}
	e.notice = ""
}

// cycleType moves the selected clause to the next type that its group does not
// already use.
func (e *ruleEditor) cycleType(delta int) {
	position, ok := e.current()
	if !ok {
		return
	}
	group := e.groups[position.group]
	start := 0
	for index, kind := range ruleClauseTypes {
		if kind == group[position.clause].Type {
			start = index
			break
		}
	}
	for step := 1; step <= len(ruleClauseTypes); step++ {
		index := ((start+delta*step)%len(ruleClauseTypes) + len(ruleClauseTypes)) % len(ruleClauseTypes)
		kind := ruleClauseTypes[index]
		if groupUsesType(group, kind, position.clause) {
			continue
		}
		previous := group[position.clause]
		group[position.clause] = analyzer.DuplicateClause{
			Type:           kind,
			SampleSize:     previous.SampleSize,
			FuzzyThreshold: previous.FuzzyThreshold,
		}
		if kind != analyzer.ClauseSizeSamples {
			group[position.clause].SampleSize = 0
		}
		if kind != analyzer.ClauseMediaNameFuzzy {
			group[position.clause].FuzzyThreshold = 0
		}
		if kind == analyzer.ClauseSizeSamples && group[position.clause].SampleSize == 0 {
			group[position.clause].SampleSize = e.defaultSampleSize()
		}
		if kind == analyzer.ClauseMediaNameFuzzy && group[position.clause].FuzzyThreshold == 0 {
			group[position.clause].FuzzyThreshold = e.defaultFuzzyThreshold()
		}
		e.notice = ""
		return
	}
	e.notice = "Every clause type is already used in this group."
}

// toggleOperator moves the selected clause between its group (AND) and a new
// group (OR).
func (e *ruleEditor) toggleOperator() {
	position, ok := e.current()
	if !ok {
		return
	}
	group := e.groups[position.group]
	switch {
	case position.clause > 0:
		// Split: this clause and the ones after it start a new group.
		split := position.group
		head := append([]analyzer.DuplicateClause(nil), group[:position.clause]...)
		tail := append([]analyzer.DuplicateClause(nil), group[position.clause:]...)
		e.groups[split] = head
		e.groups = append(e.groups, nil)
		copy(e.groups[split+2:], e.groups[split+1:])
		e.groups[split+1] = tail
		e.cursor = e.flatIndex(split+1, 0)
		e.notice = ""
	case position.group > 0:
		// Merge into the previous group: the clause becomes AND.
		previous := e.groups[position.group-1]
		for _, clause := range group {
			if groupUsesType(previous, clause.Type, -1) {
				e.notice = fmt.Sprintf("%q already appears in the previous group.", clause.Type)
				return
			}
		}
		e.groups[position.group-1] = append(previous, group...)
		e.groups = append(e.groups[:position.group], e.groups[position.group+1:]...)
		e.cursor = e.flatIndex(position.group-1, len(previous))
		e.notice = ""
	default:
		e.notice = "The first clause has no earlier rule to combine with."
	}
}

func (e *ruleEditor) freeType(group []analyzer.DuplicateClause) analyzer.ClauseType {
	for _, kind := range ruleClauseTypes {
		if !groupUsesType(group, kind, -1) {
			return kind
		}
	}
	return analyzer.ClauseSize
}

func groupUsesType(group []analyzer.DuplicateClause, kind analyzer.ClauseType, skip int) bool {
	for index, clause := range group {
		if index == skip {
			continue
		}
		if clause.Type == kind {
			return true
		}
	}
	return false
}

func (e *ruleEditor) flatIndex(group, clause int) int {
	total := 0
	for index := 0; index < group && index < len(e.groups); index++ {
		total += len(e.groups[index])
	}
	return total + clause
}

func (e *ruleEditor) defaultValue(kind analyzer.ClauseType) string {
	switch kind {
	case analyzer.ClauseSizeSamples:
		if e.defaultSampleSize() > 0 {
			return humanBytes(e.defaultSampleSize())
		}
		return "analyzer default"
	case analyzer.ClauseMediaNameFuzzy:
		if e.defaultFuzzyThreshold() > 0 {
			return fmt.Sprintf("%.2f", e.defaultFuzzyThreshold())
		}
		return "analyzer default"
	default:
		return ""
	}
}

func (e *ruleEditor) defaultSampleSize() int64 { return e.sampleSize }

func (e *ruleEditor) defaultFuzzyThreshold() float64 { return e.fuzzyThreshold }

// handleRulesKey routes a key to the editor. It returns the edited rules and
// whether the editor asked to save and scan.
func (d DuplicateFinder) handleRulesKey(key tea.KeyMsg) (Screen, tea.Cmd, bool) {
	state := d.state
	editor := state.rules
	if editor == nil {
		return d, nil, false
	}
	if editor.edit != nil {
		d.handleRuleParamKey(key)
		return d, nil, false
	}

	switch key.String() {
	case "esc":
		state.rules = nil
		state.status = "Duplicate rules unchanged."
		return d, nil, false
	case "s":
		rules := editor.rules()
		if err := rules.Validate(); err != nil {
			editor.notice = err.Error()
			return d, nil, false
		}
		if state.options.SaveRules != nil {
			if err := state.options.SaveRules(rules); err != nil {
				editor.notice = "Could not save the configuration: " + err.Error()
				return d, nil, false
			}
		}
		state.options.Rules = rules
		state.rules = nil
		state.status = "Rules: " + rules.String() + ". Starting the scan."
		return d, d.startScan(), true
	case "j", "down":
		editor.move(1)
	case "k", "up":
		editor.move(-1)
	case "g", "home":
		editor.cursor = 0
	case "G", "end":
		editor.cursor = len(editor.positions()) - 1
	case "a", "+":
		editor.addClause()
	case "A":
		editor.addGroup()
	case "x", "delete":
		editor.removeClause()
	case "right", "l", "t":
		editor.cycleType(1)
	case "left", "h":
		editor.cycleType(-1)
	case "o", "toggle":
		editor.toggleOperator()
	case "enter":
		d.startRuleParamEdit()
	case "r":
		state.rules = newRuleEditor(state.options)
	}
	return d, nil, false
}

func (d DuplicateFinder) startRuleParamEdit() {
	editor := d.state.rules
	position, ok := editor.current()
	if !ok {
		return
	}
	clause := editor.groups[position.group][position.clause]
	if clause.Type != analyzer.ClauseSizeSamples && clause.Type != analyzer.ClauseMediaNameFuzzy {
		editor.notice = fmt.Sprintf("%q has no parameter; size is implicit when it applies.", clause.Type)
		return
	}
	input := ""
	if clause.Type == analyzer.ClauseSizeSamples {
		input = strconv.FormatInt(clause.SampleSize, 10)
	} else {
		input = strconv.FormatFloat(clause.FuzzyThreshold, 'f', -1, 64)
	}
	editor.edit = &ruleParamEdit{
		group:  position.group,
		clause: position.clause,
		kind:   clause.Type,
		input:  input,
	}
	editor.notice = ""
}

func (d DuplicateFinder) handleRuleParamKey(key tea.KeyMsg) {
	editor := d.state.rules
	edit := editor.edit
	switch key.String() {
	case "esc":
		editor.edit = nil
		return
	case "enter":
		if err := applyRuleParam(editor, edit); err != nil {
			edit.notice = err.Error()
			return
		}
		editor.edit = nil
		return
	case "backspace":
		if edit.input != "" {
			runes := []rune(edit.input)
			edit.input = string(runes[:len(runes)-1])
			edit.notice = ""
		}
		return
	}
	if key.Type == tea.KeyRunes {
		edit.input += string(key.Runes)
		if len(edit.input) > 32 {
			edit.input = edit.input[:32]
		}
		edit.notice = ""
	}
}

func applyRuleParam(editor *ruleEditor, edit *ruleParamEdit) error {
	if edit.group >= len(editor.groups) || edit.clause >= len(editor.groups[edit.group]) {
		return fmt.Errorf("the edited clause is gone")
	}
	clause := &editor.groups[edit.group][edit.clause]
	value := strings.TrimSpace(edit.input)
	if value == "" || strings.EqualFold(value, "default") {
		clause.SampleSize = 0
		clause.FuzzyThreshold = 0
		return nil
	}
	if edit.kind == analyzer.ClauseSizeSamples {
		size, err := parseSizeInput(value)
		if err != nil {
			return err
		}
		clause.SampleSize = size
		return nil
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || number < 0 || number > 1 {
		return fmt.Errorf("the fuzzy threshold must be between 0 and 1")
	}
	clause.FuzzyThreshold = number
	return nil
}

func (d DuplicateFinder) renderRulesEditor(styles theme.Styles, width, height int) string {
	editor := d.state.rules
	lines := []string{
		styles.Title.Render("Duplicate rules"),
		styles.Muted.Render(truncatePlain("Clauses in a group are AND-ed; groups are OR-ed.", width)),
		styles.Muted.Render(truncatePlain("Preview: "+editor.rules().String(), width)),
		"",
	}

	listHeight := height - len(lines) - 3
	if listHeight < 1 {
		listHeight = 1
	}
	rows := editor.rows()
	start := 0
	if editor.cursor >= listHeight {
		start = editor.cursor - listHeight + 1
	}
	if start > len(rows)-listHeight {
		start = len(rows) - listHeight
	}
	if start < 0 {
		start = 0
	}
	end := start + listHeight
	if end > len(rows) {
		end = len(rows)
	}
	for index := start; index < end; index++ {
		lines = append(lines, rows[index])
	}

	if editor.edit != nil {
		lines = append(lines,
			"",
			styles.Body.Render(truncatePlain(fmt.Sprintf("Edit %s (%s):", editor.edit.kind, editor.defaultValue(editor.edit.kind)), width)),
			styles.Accent.Render(truncatePlain(editor.edit.input+"_", width)),
		)
		if editor.edit.notice != "" {
			lines = append(lines, styles.Error.Render(truncatePlain(editor.edit.notice, width)))
		}
		lines = append(lines, styles.Muted.Render(truncatePlain("enter apply  esc cancel  empty uses the default", width)))
	} else {
		if editor.notice != "" {
			lines = append(lines, styles.Error.Render(truncatePlain(editor.notice, width)))
		}
		lines = append(lines, styles.Muted.Render(truncatePlain(
			"j/k move  a add clause  A add group  x remove  h/l type  o AND/OR  enter parameter  s save and scan  r reset  esc cancel", width)))
	}

	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	return strings.Join(lines, "\n")
}

// rows renders one editable line per clause, with the operator that joins it to
// the previous clause.
func (e *ruleEditor) rows() []string {
	positions := e.positions()
	rows := make([]string, 0, len(positions))
	for index, position := range positions {
		clause := e.groups[position.group][position.clause]
		operator := "     "
		if position.clause == 0 && position.group > 0 {
			operator = " OR  "
		} else if position.clause > 0 {
			operator = " AND "
		}
		cursor := "  "
		if index == e.cursor {
			cursor = "› "
		}
		rows = append(rows, fmt.Sprintf("%s%-5s%-20s %s", cursor, operator, string(clause.Type), clauseParams(clause)))
	}
	return rows
}

func clauseParams(clause analyzer.DuplicateClause) string {
	switch clause.Type {
	case analyzer.ClauseSizeSamples:
		if clause.SampleSize > 0 {
			return fmt.Sprintf("%s per end", humanBytes(clause.SampleSize))
		}
		return "default sample"
	case analyzer.ClauseMediaNameFuzzy:
		if clause.FuzzyThreshold > 0 {
			return fmt.Sprintf("%d%% similarity", int(clause.FuzzyThreshold*100+0.5))
		}
		return "default similarity"
	default:
		return ""
	}
}
