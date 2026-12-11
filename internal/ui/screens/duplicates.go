package screens

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/batch"
	"github.com/MPCodeWriter21/digo-tui/internal/filters"
	"github.com/MPCodeWriter21/digo-tui/internal/icons"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/reveal"
	"github.com/MPCodeWriter21/digo-tui/internal/trash"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// DuplicateOptions configure the Duplicates screen.
type DuplicateOptions struct {
	Root string
	// Rules overrides Strategy when it holds at least one group.
	Rules    analyzer.DuplicateRules
	Strategy analyzer.DuplicateStrategy
	// Scope selects files, directories, or both. Empty means files.
	Scope      analyzer.DuplicateScope
	SampleSize int64
	MinSize    int64
	MaxDepth   int
	Workers    int
	NerdFonts  bool
	Keys       keymap.Map
	// FuzzyThreshold is the minimum similarity for media-name-fuzzy matching.
	FuzzyThreshold float64
	// MediaTokens extends the built-in media release-tag dictionary.
	MediaTokens []string
	// MediaRequireSameExtension limits media matching to one container
	// extension.
	MediaRequireSameExtension bool
	// Filters restricts the walked candidates. Zero value keeps every file.
	Filters filters.Set
	// SaveMinSize persists a new minimum size. Nil keeps the change for the
	// current session only.
	SaveMinSize func(int64) error
	// SaveRules persists an edited rule set. Nil keeps the change for the
	// current session only.
	SaveRules func(analyzer.DuplicateRules) error
}

type duplicateEvent struct {
	run      int
	progress *analyzer.DuplicateProgress
	result   *analyzer.DuplicateResult
	err      error
}

type duplicateRow struct {
	group int
	file  int // -1 for a group header
	// fuzzy marks a row that belongs to result.FuzzyGroups.
	fuzzy bool
	// section renders a non-selectable divider before the fuzzy groups.
	section string
	// dirGroup is the directory group index, or -1 for a file row.
	dirGroup int
	// dirCopy is -1 for the directory group header and the copy index
	// otherwise.
	dirCopy int
	// dirEntry is -1 for a copy root and a nested file index otherwise.
	dirEntry int
}

// groupAt resolves the group behind a row.
func (s *duplicateState) groupAt(row duplicateRow) analyzer.DuplicateGroup {
	if row.dirGroup >= 0 {
		return analyzer.DuplicateGroup{}
	}
	if row.fuzzy {
		return s.result.FuzzyGroups[row.group]
	}
	return s.result.Groups[row.group]
}

type minSizeDialog struct {
	input  string
	notice string
}

// duplicateTickMsg keeps the spinner and indeterminate bar moving between
// engine progress snapshots.
type duplicateTickMsg struct {
	run int
}

type duplicateState struct {
	options DuplicateOptions
	events  chan tea.Msg

	run      int
	running  bool
	spinner  int
	cancel   context.CancelFunc
	progress analyzer.DuplicateProgress
	result   analyzer.DuplicateResult
	err      error
	status   string

	rows     []duplicateRow
	cursor   int
	offset   int
	selected map[string]struct{}

	dialog    *deleteDialog
	minDialog *minSizeDialog
	rules     *ruleEditor
	deleting  bool

	rename     *renameDialog
	moveBox    *moveDialog
	lastRename *batch.Result
	lastMove   *batch.MoveResult
	info       *infoPanel
}

// DuplicateFinder is the duplicate-finder screen.
type DuplicateFinder struct {
	state *duplicateState
}

// NewDuplicates builds the duplicate-finder screen.
func NewDuplicates(options DuplicateOptions) Screen {
	if options.SampleSize < 0 {
		options.SampleSize = 0
	}
	if options.MinSize < 0 {
		options.MinSize = 0
	}
	if options.Scope == "" {
		options.Scope = analyzer.DuplicateScopeFiles
	}
	return DuplicateFinder{state: &duplicateState{
		options:  options,
		events:   make(chan tea.Msg, 32),
		selected: make(map[string]struct{}),
	}}
}

// Init implements Screen.
func (d DuplicateFinder) Init() tea.Cmd { return nil }

// Bindings implements HelpProvider.
func (d DuplicateFinder) Bindings() []HelpBinding {
	keys := d.state.options.Keys
	return []HelpBinding{
		{Keys: HelpKeys(keys, "duplicates", "scan"), Description: "start scan"},
		{Keys: HelpKeys(keys, "duplicates", "cancel"), Description: "cancel scan"},
		{Keys: HelpKeys(keys, "duplicates", "min_size"), Description: "minimum size"},
		{Keys: HelpKeys(keys, "duplicates", "move_down", "move_up"), Description: "move down / up"},
		{Keys: HelpKeys(keys, "duplicates", "first", "last"), Description: "first / last"},
		{Keys: HelpKeys(keys, "duplicates", "select"), Description: "select item"},
		{Keys: HelpKeys(keys, "duplicates", "copy_path", "copy_selected"), Description: "copy path(s)"},
		{Keys: HelpKeys(keys, "duplicates", "select_all", "clear"), Description: "all / clear"},
		{Keys: HelpKeys(keys, "duplicates", "next_group", "previous_group"), Description: "next / prev"},
		{Keys: HelpKeys(keys, "duplicates", "reveal", "info"), Description: "reveal / file info"},
		{Keys: HelpKeys(keys, "duplicates", "rename", "move", "undo"), Description: "batch rename / move / undo last batch"},
		{Keys: HelpKeys(keys, "duplicates", "delete"), Description: "delete selected"},
		{Keys: HelpKeys(keys, "duplicates", "rules"), Description: "edit duplicate rules"},
		{Keys: HelpKeys(keys, "duplicates", "scope"), Description: "files / directories / both"},
		{Keys: HelpKeys(keys, "duplicates", "select_one_copy"), Description: "select one copy per group"},
		{Keys: HelpKeys(keys, "duplicates", "select_all_but_newest"), Description: "select all but newest"},
	}
}

// Analyze sets the scan root and starts a fresh duplicate scan. It replaces a
// running scan, so the Explorer can redirect the tab at any time.
func (d DuplicateFinder) Analyze(root string) (Screen, tea.Cmd) {
	d.state.options.Root = root
	return d, d.startScan()
}

// CapturesTextInput reports whether a modal is reading text. The router then
// sends digits and other printable keys here instead of switching tabs.
func (d DuplicateFinder) CapturesTextInput() bool {
	if d.state == nil {
		return false
	}
	if d.state.rules != nil && d.state.rules.edit != nil {
		return true
	}
	return d.state.minDialog != nil || d.state.dialog != nil || d.state.rename != nil || d.state.moveBox != nil
}

// Update implements Screen.
func (d DuplicateFinder) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if event, ok := msg.(copyDoneEvent); ok {
		if event.owner == Duplicates {
			d.state.applyCopy(event)
		}
		return d, nil
	}
	if event, ok := msg.(duplicateEvent); ok {
		if event.run != d.state.run {
			if d.state.running {
				return d, waitForDuplicateEvent(d.state.events)
			}
			return d, nil
		}
		d.state.apply(event)
		if d.state.running {
			return d, waitForDuplicateEvent(d.state.events)
		}
		return d, nil
	}
	if event, ok := msg.(deleteDoneEvent); ok {
		if event.owner == Duplicates {
			d.state.finishDelete(event)
		}
		return d, nil
	}
	if event, ok := msg.(deleteSizeEvent); ok {
		if event.owner == Duplicates && d.state.dialog == event.dialog {
			event.dialog.applySize(event)
		}
		return d, nil
	}
	if event, ok := msg.(infoProbeEvent); ok {
		if event.owner == Duplicates && d.state.info != nil {
			d.state.info.applyProbe(event)
		}
		return d, nil
	}
	if event, ok := msg.(infoHashEvent); ok {
		if event.owner == Duplicates && d.state.info != nil {
			d.state.info.applyHash(event)
		}
		return d, nil
	}
	if tick, ok := msg.(duplicateTickMsg); ok {
		if tick.run == d.state.run {
			d.state.spinner++
		}
		if d.state.running {
			return d, waitForDuplicateEvent(d.state.events)
		}
		return d, nil
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return d, nil
	}
	return d.handleKey(key)
}

func (d DuplicateFinder) handleKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := d.state
	if state.deleting {
		state.status = "Deletion is in progress..."
		return d, nil
	}
	if state.rules != nil {
		screen, command, _ := d.handleRulesKey(key)
		return screen, command
	}
	if state.info != nil {
		switch key.String() {
		case "esc", "i":
			state.info = nil
		case "h":
			command, ok := state.info.startHash()
			if !ok {
				return d, nil
			}
			return d, command
		case "j", "down":
			state.move(1)
			return d.openInfo()
		case "k", "up":
			state.move(-1)
			return d.openInfo()
		}
		return d, nil
	}
	if state.dialog != nil {
		return d.handleDialogKey(key)
	}
	if state.minDialog != nil {
		return d.handleMinSizeKey(key)
	}
	if state.rename != nil {
		switch state.rename.handleKey(key) {
		case renameActionCancel:
			state.rename = nil
			state.status = "Batch rename cancelled."
		case renameActionApplied:
			return d.finishRename()
		}
		return d, nil
	}
	if state.moveBox != nil {
		switch state.moveBox.handleKey(key) {
		case renameActionCancel:
			state.moveBox = nil
			state.status = "Batch move cancelled."
		case renameActionApplied:
			return d.finishMove()
		}
		return d, nil
	}

	switch state.options.Keys.Resolve("duplicates", key.String()) {
	case "enter", "s":
		if state.running {
			state.status = "A scan is already running. Press c to cancel it."
			return d, nil
		}
		return d, d.startScan()
	case "c":
		if !state.running || state.cancel == nil {
			state.status = "No scan is running."
			return d, nil
		}
		state.cancel()
		state.status = "Cancelling the scan..."
		return d, nil
	case "up", "k":
		state.move(-1)
		return d, nil
	case "down", "j":
		state.move(1)
		return d, nil
	case "home", "g":
		state.cursor = 0
		return d, nil
	case "end", "G":
		if len(state.rows) > 0 {
			state.cursor = len(state.rows) - 1
		}
		return d, nil
	case " ":
		state.toggleSelection()
		return d, nil
	case "A":
		state.selectAll()
		return d, nil
	case "esc":
		state.clearSelection()
		return d, nil
	case "y":
		return d.copyFocused()
	case "Y":
		return d.copySelected()
	case "o":
		return d.revealFocused()
	case "i":
		return d.openInfo()
	case "J":
		state.jumpGroup(1)
		return d, nil
	case "K":
		state.jumpGroup(-1)
		return d, nil
	case "d", "delete":
		return d.openDeleteDialog()
	case "n":
		return d.openRenameDialog()
	case "v":
		return d.openMoveDialog()
	case "u":
		return d.undoRename()
	case "m", "min":
		return d.openMinSizeDialog()
	case "R", "rules":
		state.rules = newRuleEditor(state.options)
		return d, nil
	case "T", "scope":
		return d.toggleScope()
	case "D":
		count, bytes := state.selectOneCopy()
		state.status = fmt.Sprintf("Selected %d directory cop%s (%s) to delete; one copy of every group stays.",
			count, plural(count, "y", "ies"), humanBytes(bytes))
		return d, nil
	case "N":
		count, bytes := state.selectAllButNewest()
		state.status = fmt.Sprintf("Selected %d directory cop%s (%s); the newest copy of every group stays.",
			count, plural(count, "y", "ies"), humanBytes(bytes))
		return d, nil
	}
	return d, nil
}

// duplicateActions are the clickable chips above the result list.
var duplicateActions = []Action{
	{ID: "scan", Label: "[scan]"},
	{ID: "cancel", Label: "[cancel]"},
	{ID: "scope", Label: "[scope]"},
	{ID: "rules", Label: "[rules]"},
	{ID: "min", Label: "[min size]"},
}

func (d DuplicateFinder) openMinSizeDialog() (Screen, tea.Cmd) {
	state := d.state
	if state.running {
		state.status = "Wait for the scan to finish or press c to cancel it."
		return d, nil
	}
	state.minDialog = &minSizeDialog{input: strconv.FormatInt(state.options.MinSize, 10)}
	return d, nil
}

func (d DuplicateFinder) toggleScope() (Screen, tea.Cmd) {
	state := d.state
	if state.running {
		state.status = "Wait for the scan to finish or press c to cancel it."
		return d, nil
	}
	state.options.Scope = nextScope(state.options.Scope)
	state.result = analyzer.DuplicateResult{}
	state.rows = nil
	state.cursor = 0
	state.offset = 0
	state.selected = make(map[string]struct{})
	state.status = fmt.Sprintf("Duplicate scope set to %s. Press enter or s to scan.", state.options.Scope)
	return d, nil
}

// runAction runs one clickable chip.
func (d DuplicateFinder) runAction(id string) (Screen, tea.Cmd) {
	state := d.state
	switch id {
	case "scan":
		if state.running {
			state.status = "A scan is already running. Press c to cancel it."
			return d, nil
		}
		return d, d.startScan()
	case "cancel":
		if !state.running || state.cancel == nil {
			state.status = "No scan is running."
			return d, nil
		}
		state.cancel()
		state.status = "Cancelling the scan..."
	case "scope":
		return d.toggleScope()
	case "rules":
		state.rules = newRuleEditor(state.options)
	case "min":
		return d.openMinSizeDialog()
	}
	return d, nil
}

func (d DuplicateFinder) copyFocused() (Screen, tea.Cmd) {
	paths := d.state.focusedPaths()
	if len(paths) == 0 {
		d.state.status = "Nothing to copy."
		return d, nil
	}
	d.state.status = "Copying path..."
	return d, copyPathsCommand(Duplicates, paths)
}

func (d DuplicateFinder) copySelected() (Screen, tea.Cmd) {
	paths := d.state.selectedPaths()
	if len(paths) == 0 {
		return d.copyFocused()
	}
	d.state.status = fmt.Sprintf("Copying %d paths...", len(paths))
	return d, copyPathsCommand(Duplicates, paths)
}

func (d DuplicateFinder) revealFocused() (Screen, tea.Cmd) {
	path, ok := d.state.focusedPath()
	if !ok {
		d.state.status = "Focus a file to reveal."
		return d, nil
	}
	if err := reveal.Show(path); err != nil {
		d.state.err = err
		d.state.status = "Could not open the file manager: " + err.Error()
		return d, nil
	}
	d.state.err = nil
	d.state.status = "Revealed " + path + " in the file manager."
	return d, nil
}

func (d DuplicateFinder) openDeleteDialog() (Screen, tea.Cmd) {
	state := d.state
	targets := state.deleteTargets()
	if len(targets) == 0 {
		state.status = "Select files with space before deleting."
		return d, nil
	}
	dialog := newDeleteDialog(targets)
	dialog.warnings = state.directoryWarnings(targets)
	state.dialog = dialog
	return d, nil
}

func (d DuplicateFinder) openRenameDialog() (Screen, tea.Cmd) {
	state := d.state
	paths := state.selectedPaths()
	if len(paths) == 0 {
		paths = state.focusedPaths()
	}
	if len(paths) == 0 {
		state.status = "Select files with space before renaming."
		return d, nil
	}
	state.rename = newRenameDialog(state.options.Root, paths)
	return d, nil
}

func (d DuplicateFinder) finishRename() (Screen, tea.Cmd) {
	state := d.state
	dialog := state.rename
	state.rename = nil
	if dialog == nil {
		return d, nil
	}
	if len(dialog.result.Done) > 0 {
		result := dialog.result
		state.lastRename = &result
		state.selected = make(map[string]struct{})
	}
	state.err = dialog.applyErr
	if len(dialog.result.Done) == 0 {
		state.status = dialog.status
		return d, nil
	}
	return d, d.startScan()
}

func (d DuplicateFinder) openMoveDialog() (Screen, tea.Cmd) {
	state := d.state
	paths := state.selectedPaths()
	if len(paths) == 0 {
		paths = state.focusedPaths()
	}
	if len(paths) == 0 {
		state.status = "Select items with space before moving."
		return d, nil
	}
	state.moveBox = newMoveDialog(state.options.Root, paths)
	return d, nil
}

func (d DuplicateFinder) finishMove() (Screen, tea.Cmd) {
	state := d.state
	dialog := state.moveBox
	state.moveBox = nil
	if dialog == nil {
		return d, nil
	}
	if len(dialog.result.Done) > 0 {
		result := dialog.result
		state.lastMove = &result
		state.lastRename = nil
		state.selected = make(map[string]struct{})
	}
	state.err = dialog.applyErr
	if len(dialog.result.Done) == 0 {
		state.status = dialog.status
		return d, nil
	}
	return d, d.startScan()
}

func (d DuplicateFinder) undoRename() (Screen, tea.Cmd) {
	state := d.state
	if state.lastMove != nil && len(state.lastMove.Done) > 0 {
		if err := state.lastMove.Undo(); err != nil {
			state.err = err
			return d, d.startScan()
		}
		state.lastMove = nil
		state.err = nil
		state.selected = make(map[string]struct{})
		return d, d.startScan()
	}
	if state.lastRename == nil || len(state.lastRename.Done) == 0 {
		state.status = "No batch operation to undo."
		return d, nil
	}
	if err := state.lastRename.Undo(); err != nil {
		state.err = err
		return d, d.startScan()
	}
	state.lastRename = nil
	state.err = nil
	state.selected = make(map[string]struct{})
	return d, d.startScan()
}

func (d DuplicateFinder) handleDialogKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := d.state
	switch state.dialog.handleKey(key) {
	case deleteActionCancel:
		state.dialog = nil
		state.status = "Deletion cancelled."
	case deleteActionConfirm:
		return d.confirmDelete()
	}
	return d, nil
}

func (d DuplicateFinder) handleMinSizeKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := d.state
	dialog := state.minDialog

	switch key.String() {
	case "esc":
		state.minDialog = nil
		state.status = "Minimum size unchanged."
		return d, nil
	case "enter":
		return d.applyMinSize()
	case "backspace":
		if dialog.input != "" {
			runes := []rune(dialog.input)
			dialog.input = string(runes[:len(runes)-1])
			dialog.notice = ""
		}
		return d, nil
	}

	if key.Type == tea.KeyRunes {
		dialog.input += string(key.Runes)
		if len(dialog.input) > 32 {
			dialog.input = dialog.input[:32]
		}
		dialog.notice = ""
	}
	return d, nil
}

func (d DuplicateFinder) applyMinSize() (Screen, tea.Cmd) {
	state := d.state
	dialog := state.minDialog

	size, err := parseSizeInput(dialog.input)
	if err != nil {
		dialog.notice = err.Error()
		return d, nil
	}

	state.minDialog = nil
	state.options.MinSize = size
	groups, files, bytes := state.filterBelowMinSize(size)

	status := fmt.Sprintf("Minimum size set to %s.", humanBytes(size))
	if groups > 0 {
		fileWord := "files"
		if files == 1 {
			fileWord = "file"
		}
		groupWord := "groups"
		if groups == 1 {
			groupWord = "group"
		}
		status += fmt.Sprintf(" Hid %d %s with %d %s (%s) below it.", groups, groupWord, files, fileWord, humanBytes(bytes))
	} else {
		status += " The next scan skips smaller files."
	}

	if state.options.SaveMinSize != nil {
		if err := state.options.SaveMinSize(size); err != nil {
			status += " Could not save the config: " + err.Error()
		} else {
			status += " Saved to the config."
		}
	}
	state.status = status
	return d, nil
}

// filterBelowMinSize drops groups below the new minimum and returns the number
// of dropped groups, files, and bytes.
func (s *duplicateState) filterBelowMinSize(minSize int64) (int, int, int64) {
	groups := make([]analyzer.DuplicateGroup, 0, len(s.result.Groups))
	var files int
	var bytes int64
	for _, group := range s.result.Groups {
		if group.Size < minSize {
			for _, file := range group.Files {
				delete(s.selected, file.Path)
				files++
				bytes += file.Size
			}
			continue
		}
		groups = append(groups, group)
	}

	droppedGroups := len(s.result.Groups) - len(groups)
	s.result.Groups = groups

	fuzzy := make([]analyzer.DuplicateGroup, 0, len(s.result.FuzzyGroups))
	for _, group := range s.result.FuzzyGroups {
		if group.Size < minSize {
			for _, file := range group.Files {
				delete(s.selected, file.Path)
				files++
				bytes += file.Size
			}
			continue
		}
		fuzzy = append(fuzzy, group)
	}
	droppedGroups += len(s.result.FuzzyGroups) - len(fuzzy)
	s.result.FuzzyGroups = fuzzy
	s.result.Candidates -= int64(files)
	if s.result.Candidates < 0 {
		s.result.Candidates = 0
	}
	s.result.Bytes -= bytes
	if s.result.Bytes < 0 {
		s.result.Bytes = 0
	}
	s.progress.Groups = len(s.result.Groups) + len(s.result.FuzzyGroups) + len(s.result.DirectoryGroups)
	s.rows = flattenGroups(s.result)
	s.offset = 0
	s.normalizeCursor()
	return droppedGroups, files, bytes
}

// parseSizeInput converts a human size such as 4k, 1.5 MiB, or 4096 into bytes.
func parseSizeInput(value string) (int64, error) {
	text := strings.ToLower(strings.TrimSpace(value))
	text = strings.ReplaceAll(text, " ", "")
	if text == "" {
		return 0, errors.New(`enter a size, for example "4 MiB"`)
	}

	units := []struct {
		suffix string
		factor float64
	}{
		{"kib", 1024},
		{"mib", 1024 * 1024},
		{"gib", 1024 * 1024 * 1024},
		{"tib", 1024 * 1024 * 1024 * 1024},
		{"kb", 1024},
		{"mb", 1024 * 1024},
		{"gb", 1024 * 1024 * 1024},
		{"tb", 1024 * 1024 * 1024 * 1024},
		{"k", 1024},
		{"m", 1024 * 1024},
		{"g", 1024 * 1024 * 1024},
		{"t", 1024 * 1024 * 1024 * 1024},
		{"b", 1},
	}

	factor := 1.0
	for _, unit := range units {
		if strings.HasSuffix(text, unit.suffix) {
			factor = unit.factor
			text = strings.TrimSuffix(text, unit.suffix)
			break
		}
	}

	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || number < 0 {
		return 0, fmt.Errorf("invalid size %q; use bytes or a suffix such as k, MiB, or GB", value)
	}
	bytes := number * factor
	if bytes > float64(math.MaxInt64) {
		return 0, fmt.Errorf("size %q is too large", value)
	}
	return int64(math.Round(bytes)), nil
}

func (d DuplicateFinder) confirmDelete() (Screen, tea.Cmd) {
	state := d.state
	dialog := state.dialog
	state.dialog = nil
	state.deleting = true

	paths := dialog.paths()
	mode := dialog.mode
	sizes, sizeUnknown := dialog.sizeMap()
	state.status = fmt.Sprintf("Removing %d files...", len(paths))

	return d, func() tea.Msg {
		result, err := trash.Delete(context.Background(), paths, mode)
		return deleteDoneEvent{owner: Duplicates, result: result, err: err, mode: mode, sizes: sizes, sizeUnknown: sizeUnknown}
	}
}

func (d DuplicateFinder) startScan() tea.Cmd {
	state := d.state
	if strings.TrimSpace(state.options.Root) == "" {
		state.status = "No start path. Restart digo inside a directory."
		return nil
	}

	if state.cancel != nil {
		state.cancel()
	}
	state.run++
	run := state.run

	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	state.running = true
	state.err = nil
	state.result = analyzer.DuplicateResult{}
	state.rows = nil
	state.cursor = 0
	state.offset = 0
	state.selected = make(map[string]struct{})
	state.progress = analyzer.DuplicateProgress{Phase: analyzer.DuplicateScanning}
	state.spinner = 0
	state.status = ""

	options := state.options
	events := state.events
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(120 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				select {
				case events <- duplicateTickMsg{run: run}:
				default:
				}
			}
		}
	}()

	go func() {
		defer close(done)
		result, err := analyzer.FindDuplicates(ctx, analyzer.DuplicateOptions{
			Root:                      options.Root,
			Rules:                     options.Rules,
			Strategy:                  options.Strategy,
			Scope:                     options.Scope,
			SampleSize:                options.SampleSize,
			MinSize:                   options.MinSize,
			FuzzyThreshold:            options.FuzzyThreshold,
			MediaTokens:               options.MediaTokens,
			MediaRequireSameExtension: options.MediaRequireSameExtension,
			Filters:                   options.Filters,
			MaxDepth:                  options.MaxDepth,
			Workers:                   options.Workers,
			Progress: func(progress analyzer.DuplicateProgress) {
				snapshot := progress
				select {
				case events <- duplicateEvent{run: run, progress: &snapshot}:
				default:
				}
			},
		})
		events <- duplicateEvent{run: run, result: &result, err: err}
	}()

	return waitForDuplicateEvent(events)
}

func waitForDuplicateEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-events
	}
}

func (s *duplicateState) apply(event duplicateEvent) {
	if event.progress != nil {
		s.progress = *event.progress
		s.status = ""
		return
	}
	if event.result == nil {
		return
	}

	s.running = false
	s.cancel = nil
	s.result = *event.result
	s.err = event.err
	s.progress = analyzer.DuplicateProgress{
		Phase:      analyzer.DuplicateDone,
		Scanned:    s.result.Candidates,
		Candidates: s.result.Candidates,
		Processed:  s.result.Candidates,
		Groups:     len(s.result.Groups) + len(s.result.FuzzyGroups) + len(s.result.DirectoryGroups),
		Bytes:      s.result.Bytes,
		Errors:     len(s.result.Errors),
	}
	s.rows = flattenGroups(s.result)
	s.normalizeCursor()
	s.status = formatDuplicateResult(s.result, s.err)
}

func (s *duplicateState) focusedPath() (string, bool) {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return "", false
	}
	row := s.rows[s.cursor]
	if row.file < 0 || row.section != "" || row.dirGroup >= 0 {
		return "", false
	}
	return s.groupAt(row).Files[row.file].Path, true
}

func (s *duplicateState) focusedPaths() []string {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return nil
	}
	row := s.rows[s.cursor]
	if row.section != "" || row.dirGroup >= 0 {
		return nil
	}
	group := s.groupAt(row)
	if row.file >= 0 {
		return []string{group.Files[row.file].Path}
	}
	paths := make([]string, 0, len(group.Files))
	for _, file := range group.Files {
		paths = append(paths, file.Path)
	}
	return paths
}

func (s *duplicateState) selectedPaths() []string {
	paths := make([]string, 0, len(s.selected))
	for _, group := range s.allGroups() {
		for _, file := range group.Files {
			if _, ok := s.selected[file.Path]; ok {
				paths = append(paths, file.Path)
			}
		}
	}
	return paths
}

// allGroups returns exact and fuzzy groups for read-only scans.
func (s *duplicateState) allGroups() []analyzer.DuplicateGroup {
	groups := make([]analyzer.DuplicateGroup, 0, len(s.result.Groups)+len(s.result.FuzzyGroups))
	groups = append(groups, s.result.Groups...)
	groups = append(groups, s.result.FuzzyGroups...)
	return groups
}

func (s *duplicateState) selectAll() {
	total := 0
	for _, group := range s.result.Groups {
		for _, file := range group.Files {
			s.selected[file.Path] = struct{}{}
			total++
		}
	}
	if total == 0 {
		if len(s.result.FuzzyGroups) > 0 {
			s.status = "Similar-title groups are not selected automatically."
			return
		}
		s.status = "Nothing to select."
		return
	}
	s.status = fmt.Sprintf("Selected %d files.", total)
}

func (s *duplicateState) clearSelection() {
	if len(s.selected) == 0 {
		s.status = "No selection to clear."
		return
	}
	count := len(s.selected)
	s.selected = make(map[string]struct{})
	s.status = fmt.Sprintf("Cleared %d selected files.", count)
}

func (s *duplicateState) applyCopy(event copyDoneEvent) {
	s.status = copyStatus(event)
	if event.err != nil {
		s.err = event.err
		return
	}
	s.err = nil
}

func (s *duplicateState) jumpGroup(delta int) {
	for index := s.cursor + delta; index >= 0 && index < len(s.rows); index += delta {
		if s.rows[index].file < 0 && s.rows[index].section == "" {
			s.cursor = index
			return
		}
	}
	s.status = "No more groups."
}

func (s *duplicateState) deleteTargets() []deleteTarget {
	targets := make([]deleteTarget, 0, len(s.selected))
	for _, group := range s.allGroups() {
		for _, file := range group.Files {
			if _, ok := s.selected[file.Path]; ok {
				targets = append(targets, deleteTarget{
					Path:      file.Path,
					Size:      file.Size,
					SizeKnown: true,
				})
			}
		}
	}
	for _, group := range s.result.DirectoryGroups {
		for _, copyEntry := range group.Copies {
			if _, ok := s.selected[copyEntry.Path]; !ok {
				continue
			}
			targets = append(targets, deleteTarget{
				Path:      copyEntry.Path,
				IsDir:     true,
				Size:      copyEntry.Size,
				SizeKnown: true,
			})
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Path < targets[j].Path })
	return targets
}

func (s *duplicateState) finishDelete(event deleteDoneEvent) {
	s.deleting = false

	removed := make(map[string]struct{}, len(event.result.Succeeded))
	dirPaths := make(map[string]struct{}, len(s.result.DirectoryGroups))
	for _, group := range s.result.DirectoryGroups {
		for _, copyEntry := range group.Copies {
			dirPaths[copyEntry.Path] = struct{}{}
		}
	}
	var removedBytes int64
	var removedFiles int
	sizeUnknown := event.sizeUnknown
	for _, path := range event.result.Succeeded {
		removed[path] = struct{}{}
		delete(s.selected, path)
		if _, isDir := dirPaths[path]; isDir {
			continue
		}
		removedFiles++
		if size, ok := event.sizes[path]; ok {
			removedBytes += size
		} else {
			sizeUnknown = true
		}
	}

	s.result = removeDeletedFiles(s.result, removed)
	s.result.DirectoryGroups = removeDeletedDirectories(s.result.DirectoryGroups, removed)
	s.result.Candidates -= int64(removedFiles)
	if s.result.Candidates < 0 {
		s.result.Candidates = 0
	}
	s.result.Bytes -= removedBytes
	if s.result.Bytes < 0 {
		s.result.Bytes = 0
	}
	s.progress.Groups = len(s.result.Groups) + len(s.result.FuzzyGroups) + len(s.result.DirectoryGroups)
	s.rows = flattenGroups(s.result)
	s.offset = 0
	s.normalizeCursor()

	action := "Moved"
	if event.mode == trash.ModePermanent {
		action = "Permanently deleted"
	}
	noun := "files"
	if len(removed) == 1 {
		noun = "file"
	}
	status := fmt.Sprintf("%s %d %s (%s).", action, len(removed), noun, deletedSizeLabel(removedBytes, sizeUnknown))
	if len(event.result.Failed) > 0 {
		status += fmt.Sprintf(" %d failed: %s", len(event.result.Failed), summarizeFailure(event.result.Failed[0]))
	}
	s.err = nil
	if event.err != nil {
		status = "Deletion stopped: " + event.err.Error()
		if len(removed) > 0 {
			status += fmt.Sprintf(" %d files were removed.", len(removed))
		}
		s.err = event.err
	} else if len(removed) == 0 && len(event.result.Failed) > 0 {
		s.err = event.result.Failed[0]
	}
	s.status = status
}

func removeDeletedFiles(result analyzer.DuplicateResult, removed map[string]struct{}) analyzer.DuplicateResult {
	result.Groups = pruneGroups(result.Groups, removed)
	result.FuzzyGroups = pruneGroups(result.FuzzyGroups, removed)
	return result
}

func pruneGroups(groups []analyzer.DuplicateGroup, removed map[string]struct{}) []analyzer.DuplicateGroup {
	pruned := make([]analyzer.DuplicateGroup, 0, len(groups))
	for _, group := range groups {
		files := make([]analyzer.DuplicateFile, 0, len(group.Files))
		var (
			total int64
			max   int64
		)
		for _, file := range group.Files {
			if _, ok := removed[file.Path]; ok {
				continue
			}
			total += file.Size
			if file.Size > max {
				max = file.Size
			}
			files = append(files, file)
		}
		if len(files) < 2 {
			continue
		}
		pruned = append(pruned, analyzer.DuplicateGroup{
			Size:       max,
			Files:      files,
			Wasted:     total - max,
			Similarity: group.Similarity,
		})
	}
	return pruned
}

func summarizeFailure(failure trash.Failure) string {
	return filepath.Base(failure.Path) + ": " + failure.Err.Error()
}

// move steps the cursor and skips section dividers in the direction of travel,
// so the first row of a section is reached in one key press.
func (s *duplicateState) move(delta int) {
	if len(s.rows) == 0 {
		return
	}
	s.stepCursor(delta, s.cursor)
	s.normalizeCursor()
}

// stepCursor walks from start by delta until it lands on a selectable row.
// A divider is never a stop: moving down skips it forward, moving up skips it
// backward. Without this the cursor bounced between a divider and the row
// below it and the user could not leave a section.
func (s *duplicateState) stepCursor(delta, start int) {
	if delta == 0 || len(s.rows) == 0 {
		return
	}
	direction := 1
	if delta < 0 {
		direction = -1
	}
	steps := delta
	if steps < 0 {
		steps = -steps
	}
	position := start
	for step := 0; step < steps; step++ {
		next := position + direction
		if next < 0 || next >= len(s.rows) {
			break
		}
		position = next
		for position < len(s.rows) && s.rows[position].section != "" {
			next = position + direction
			if next < 0 || next >= len(s.rows) {
				break
			}
			position = next
		}
	}
	s.cursor = position
}

// normalizeCursor keeps the cursor on a selectable row instead of a section
// divider.
func (s *duplicateState) normalizeCursor() {
	if len(s.rows) == 0 {
		s.cursor = 0
		return
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= len(s.rows) {
		s.cursor = len(s.rows) - 1
	}
	if s.rows[s.cursor].section == "" {
		return
	}
	for index := s.cursor + 1; index < len(s.rows); index++ {
		if s.rows[index].section == "" {
			s.cursor = index
			return
		}
	}
	for index := s.cursor - 1; index >= 0; index-- {
		if s.rows[index].section == "" {
			s.cursor = index
			return
		}
	}
}

func (s *duplicateState) toggleSelection() {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return
	}
	row := s.rows[s.cursor]
	if row.section != "" {
		return
	}
	if row.dirGroup >= 0 {
		s.toggleDirectorySelection(row)
		return
	}
	group := s.groupAt(row)

	if row.file >= 0 {
		path := group.Files[row.file].Path
		if _, ok := s.selected[path]; ok {
			delete(s.selected, path)
		} else {
			s.selected[path] = struct{}{}
		}
		return
	}

	selectAll := false
	for _, file := range group.Files {
		if _, ok := s.selected[file.Path]; !ok {
			selectAll = true
			break
		}
	}
	for _, file := range group.Files {
		if selectAll {
			s.selected[file.Path] = struct{}{}
		} else {
			delete(s.selected, file.Path)
		}
	}
}

func flattenGroups(result analyzer.DuplicateResult) []duplicateRow {
	rows := make([]duplicateRow, 0)
	// Directory groups come first: deleting one stale tree copy removes more
	// data than any single file group, and it is the safer place to start.
	if len(result.DirectoryGroups) > 0 {
		groups := len(result.DirectoryGroups)
		rows = append(rows, duplicateRow{
			group:    -1,
			file:     -1,
			dirGroup: -1,
			section: fmt.Sprintf("▣ Duplicate directories · %d %s · %s wasted",
				groups, plural(groups, "group", "groups"), humanBytes(result.DirectoryWasted())),
		})
		for groupIndex, group := range result.DirectoryGroups {
			rows = append(rows, duplicateRow{group: -1, file: -1, dirGroup: groupIndex, dirCopy: -1, dirEntry: -1})
			for copyIndex := range group.Copies {
				rows = append(rows, duplicateRow{
					group: -1, file: -1,
					dirGroup: groupIndex, dirCopy: copyIndex, dirEntry: -1,
				})
			}
			for entryIndex := range group.Nested {
				rows = append(rows, duplicateRow{
					group: -1, file: -1,
					dirGroup: groupIndex, dirCopy: 0, dirEntry: entryIndex,
				})
			}
		}
	}
	if len(result.Groups) > 0 {
		var wasted int64
		for _, group := range result.Groups {
			wasted += group.Wasted
		}
		groups := len(result.Groups)
		rows = append(rows, duplicateRow{
			group:    -1,
			file:     -1,
			dirGroup: -1,
			section: fmt.Sprintf("● Duplicate files · %d %s · %s wasted",
				groups, plural(groups, "group", "groups"), humanBytes(wasted)),
		})
		for groupIndex := range result.Groups {
			rows = append(rows, duplicateRow{group: groupIndex, file: -1, dirGroup: -1})
			for fileIndex := range result.Groups[groupIndex].Files {
				rows = append(rows, duplicateRow{group: groupIndex, file: fileIndex, dirGroup: -1})
			}
		}
	}
	if len(result.FuzzyGroups) > 0 {
		fuzzy := len(result.FuzzyGroups)
		rows = append(rows, duplicateRow{
			group:    -1,
			file:     -1,
			dirGroup: -1,
			section: fmt.Sprintf("≈ Similar titles · %d %s · review before deleting",
				fuzzy, plural(fuzzy, "group", "groups")),
		})
		for groupIndex := range result.FuzzyGroups {
			rows = append(rows, duplicateRow{group: groupIndex, file: -1, fuzzy: true, dirGroup: -1})
			for fileIndex := range result.FuzzyGroups[groupIndex].Files {
				rows = append(rows, duplicateRow{group: groupIndex, file: fileIndex, fuzzy: true, dirGroup: -1})
			}
		}
	}
	return rows
}

// View implements Screen.
func (d DuplicateFinder) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := d.state
	if state.rules != nil {
		return d.renderRulesEditor(styles, width, height)
	}
	if state.minDialog != nil {
		return d.renderMinSizeDialog(styles, width, height)
	}

	lines := []string{
		styles.Title.Render("Duplicate finder"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s  Scope: %s  Rules: %s  Min: %s", state.options.Root, state.options.Scope, state.ruleLabel(), humanBytes(state.options.MinSize)), width)),
	}
	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	bar, _ := renderActionBar(styles, duplicateActions, width)
	lines = append(lines, statusStyle.Render(truncatePlain(state.statusText(width), width)), bar)

	if len(state.rows) == 0 {
		lines = append(lines, d.emptyLines(styles, width)...)
	} else {
		listHeight := height - len(lines) - 1
		if listHeight < 1 {
			listHeight = 1
		}
		state.ensureVisible(listHeight)
		lines = append(lines, d.renderRows(styles, width, listHeight)...)
	}

	lines = append(lines, styles.Muted.Render(truncatePlain(d.state.footerText(), width)))
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	view := strings.Join(lines, "\n")
	if state.dialog != nil {
		view = overlay.Center(view, state.dialog.view(styles, width, height), width, height)
	}
	if state.rename != nil {
		view = overlay.Center(view, state.rename.view(styles, width, height), width, height)
	}
	if state.moveBox != nil {
		view = overlay.Center(view, state.moveBox.view(styles, width, height), width, height)
	}
	if state.info != nil {
		view = overlay.Center(view, state.info.view(styles, width, height), width, height)
	}
	return view
}

func (d DuplicateFinder) renderMinSizeDialog(styles theme.Styles, width, height int) string {
	dialog := d.state.minDialog

	lines := []string{
		styles.Title.Render("Minimum file size"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Current: %s", humanBytes(d.state.options.MinSize)), width)),
		"",
		styles.Body.Render(truncatePlain("Ignore files smaller than:", width)),
		styles.Accent.Render(truncatePlain(dialog.input+"_", width)),
		"",
		styles.Muted.Render(truncatePlain("Use bytes or a suffix such as k, KiB, M, or GiB. Zero includes empty files.", width)),
	}

	if dialog.notice != "" {
		lines = append(lines, "", styles.Error.Render(truncatePlain(dialog.notice, width)))
	}

	lines = append(lines, "", styles.Body.Render(truncatePlain("enter apply  esc cancel", width)))
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	return strings.Join(lines, "\n")
}

func (d DuplicateFinder) emptyLines(styles theme.Styles, width int) []string {
	if d.state.running {
		return nil
	}
	if d.state.err != nil {
		return []string{styles.Error.Render(truncatePlain("Scan failed: "+d.state.err.Error(), width))}
	}
	return []string{
		styles.Body.Render("Press enter or s to scan for duplicates."),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Scope: %s. Symlinks and hard-link aliases are skipped. Files below %s are ignored; press m to change that, T to switch scope.", d.state.options.Scope, humanBytes(d.state.options.MinSize)), width)),
	}
}

func (d DuplicateFinder) renderRows(styles theme.Styles, width, listHeight int) []string {
	state := d.state
	end := state.offset + listHeight
	if end > len(state.rows) {
		end = len(state.rows)
	}

	lines := make([]string, 0, listHeight)
	for index := state.offset; index < end; index++ {
		row := state.rows[index]
		line := state.renderRow(styles, width, row, index == state.cursor)
		lines = append(lines, line)
	}
	return lines
}

func (s *duplicateState) renderRow(styles theme.Styles, width int, row duplicateRow, cursor bool) string {
	if row.section != "" {
		style := styles.Title
		switch {
		case strings.Contains(row.section, "Similar"):
			style = styles.Warning.Bold(true)
		case strings.Contains(row.section, "files"):
			style = styles.Success.Bold(true)
		}
		return " " + style.Render(truncatePlain(row.section, maxInt(4, width-1)))
	}
	if row.dirGroup >= 0 {
		return s.renderDirectoryRow(styles, width, row, cursor)
	}
	group := s.groupAt(row)

	selectedFile := false
	file := analyzer.DuplicateFile{}
	if row.file >= 0 {
		file = group.Files[row.file]
		_, selectedFile = s.selected[file.Path]
	}

	background := lipgloss.Color("")
	if cursor {
		background = styles.Palette.Selection
	} else if selectedFile {
		background = styles.Palette.Selected
	}
	body := styles.Body
	muted := styles.Muted
	accent := styles.Accent
	success := styles.Success
	if background != "" {
		body = body.Background(background)
		muted = muted.Background(background)
		accent = accent.Background(background)
		success = success.Background(background)
	}

	prefix := body.Render("  ")
	if cursor {
		prefix = accent.Render("› ")
	}

	if row.file < 0 {
		total := int64(0)
		for _, file := range group.Files {
			total += file.Size
		}
		header := fmt.Sprintf("● %d files · %s used · %s wasted", len(group.Files), humanBytes(total), humanBytes(group.Wasted))
		if row.fuzzy {
			header = fmt.Sprintf("≈ %d files · %d%% similar · %s used · %s wasted",
				len(group.Files), int(math.Round(group.Similarity*100)), humanBytes(total), humanBytes(group.Wasted))
		}
		available := maxInt(4, width-2)
		header = truncatePlain(header, available)
		header += strings.Repeat(" ", maxInt(0, available-lipgloss.Width(header)))
		headerStyle := success
		if row.fuzzy {
			headerStyle = styles.Warning
			if background != "" {
				headerStyle = headerStyle.Background(background)
			}
		}
		return prefix + headerStyle.Render(header)
	}

	marker := body.Render("  ")
	if selectedFile {
		marker = success.Render("▌ ")
	}
	connector := "├─ "
	if row.file == len(group.Files)-1 {
		connector = "└─ "
	}
	meta := humanBytes(file.Size)
	room := maxInt(4, width-6-lipgloss.Width(meta))
	builder := strings.Builder{}
	builder.WriteString(prefix)
	builder.WriteString(marker)
	builder.WriteString(accent.Render(connector))
	if s.options.NerdFonts {
		builder.WriteString(body.Render(icons.File(file.Name) + " "))
		room -= 2
	}
	room = maxInt(4, room)
	path := truncateWidth(file.RelPath, room)
	builder.WriteString(body.Render(path))
	padding := maxInt(0, width-6-lipgloss.Width(path)-lipgloss.Width(meta))
	if s.options.NerdFonts {
		padding -= 2
	}
	if padding < 0 {
		padding = 0
	}
	builder.WriteString(strings.Repeat(" ", padding))
	builder.WriteString(muted.Render(meta))
	return builder.String()
}

func (s *duplicateState) ensureVisible(listHeight int) {
	if s.cursor < s.offset {
		s.offset = s.cursor
	}
	if s.cursor >= s.offset+listHeight {
		s.offset = s.cursor - listHeight + 1
	}
	maxOffset := len(s.rows) - listHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	if s.offset > maxOffset {
		s.offset = maxOffset
	}
	if s.offset < 0 {
		s.offset = 0
	}
}

var duplicateSpinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (s *duplicateState) statusText(width int) string {
	if s.running {
		frame := duplicateSpinner[s.spinner%len(duplicateSpinner)]
		barWidth := 20
		if width < 64 {
			barWidth = 10
		}

		switch s.progress.Phase {
		case analyzer.DuplicateScanning:
			return fmt.Sprintf("%s Scanning %s entries · %s seen · %s",
				frame, formatCount(s.progress.Scanned), humanBytes(s.progress.Bytes), indeterminateBar(s.spinner, barWidth))
		case analyzer.DuplicatePreparing:
			bar, percent := progressBar(s.progress.Processed, s.progress.Candidates, barWidth)
			return fmt.Sprintf("%s Preparing %s %3d%% · %s/%s files",
				frame, bar, percent, formatCount(s.progress.Processed), formatCount(s.progress.Candidates))
		case analyzer.DuplicateComparing:
			bar, percent := progressBar(s.progress.Processed, s.progress.Candidates, barWidth)
			return fmt.Sprintf("%s Comparing %s %3d%% · %s/%s files · %s processed",
				frame, bar, percent, formatCount(s.progress.Processed), formatCount(s.progress.Candidates), humanBytes(s.progress.ProcessedBytes))
		default:
			return frame + " Scanning..."
		}
	}
	if s.status != "" {
		return s.status
	}
	return "Ready."
}

func formatCount(value int64) string {
	digits := strconv.FormatInt(value, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign = "-"
		digits = digits[1:]
	}
	var builder strings.Builder
	builder.WriteString(sign)
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			builder.WriteByte(',')
		}
		builder.WriteRune(digit)
	}
	return builder.String()
}

func progressBar(done, total int64, width int) (string, int) {
	if width < 5 {
		width = 5
	}
	if total <= 0 {
		return "[" + strings.Repeat("░", width) + "]", 0
	}
	percent := int(float64(done)*100/float64(total) + 0.5)
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := percent * width / 100
	if done > 0 && filled == 0 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]", percent
}

func indeterminateBar(frame, width int) string {
	if width < 5 {
		width = 5
	}
	cells := make([]rune, width)
	for index := range cells {
		cells[index] = '░'
	}
	position := frame % width
	for offset := 0; offset < 3 && offset < width; offset++ {
		cells[(position+offset)%width] = '█'
	}
	return "[" + string(cells) + "]"
}

// ruleLabel names the active matcher for the header and status lines.
func (s *duplicateState) ruleLabel() string {
	if !s.options.Rules.Empty() {
		return s.options.Rules.String()
	}
	return string(s.options.Strategy)
}

func (s *duplicateState) footerText() string {
	if s.deleting {
		return "Deletion in progress..."
	}
	selected, bytes := s.selectionTotals()
	hints := "enter/s scan  j/k move  space select  y copy  o reveal  d delete  T scope  R rules  D/N dir copies"
	if len(s.rows) > 0 {
		hints += fmt.Sprintf("  selected: %d (%s)", selected, humanBytes(bytes))
	}
	return hints
}

func (s *duplicateState) selectionTotals() (int, int64) {
	var (
		count int
		bytes int64
	)
	for _, group := range s.allGroups() {
		for _, file := range group.Files {
			if _, ok := s.selected[file.Path]; ok {
				count++
				bytes += file.Size
			}
		}
	}
	for _, group := range s.result.DirectoryGroups {
		for _, copyEntry := range group.Copies {
			if _, ok := s.selected[copyEntry.Path]; ok {
				count++
				bytes += copyEntry.Size
			}
		}
	}
	return count, bytes
}

func formatDuplicateResult(result analyzer.DuplicateResult, err error) string {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "Scan cancelled. Partial results are shown."
		}
		return "Scan failed: " + err.Error()
	}
	if len(result.Groups) == 0 && len(result.FuzzyGroups) == 0 && len(result.DirectoryGroups) == 0 {
		return fmt.Sprintf("No duplicates found in %d files (%s scanned).", result.Candidates, humanBytes(result.Bytes))
	}
	groupWord := "groups"
	if len(result.Groups) == 1 {
		groupWord = "group"
	}
	status := fmt.Sprintf("%d %s, %d files, %s wasted. Select files with space, then press d to delete.",
		len(result.Groups), groupWord, result.Candidates, humanBytes(result.Wasted()))
	if len(result.FuzzyGroups) > 0 {
		status += fmt.Sprintf(" %d similar-title %s are listed separately and are not selected automatically.",
			len(result.FuzzyGroups), plural(len(result.FuzzyGroups), "group", "groups"))
	}
	if len(result.DirectoryGroups) > 0 {
		dirs := len(result.DirectoryGroups)
		status += fmt.Sprintf(" %d duplicate %s hold %s of directory waste; D selects one copy per group unless you keep a copy with space.",
			dirs, plural(dirs, "directory group", "directory groups"), humanBytes(result.DirectoryWasted()))
	}
	if len(result.Errors) > 0 {
		status += fmt.Sprintf(" %d errors were skipped.", len(result.Errors))
	}
	return status
}

func humanBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	value := float64(bytes)
	suffixes := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	for _, suffix := range suffixes {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1f EiB", value/unit)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func truncatePlain(text string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}
