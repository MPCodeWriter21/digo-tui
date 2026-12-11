package screens

import (
	"context"
	"errors"
	"fmt"
	"sort"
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
	"github.com/MPCodeWriter21/digo-tui/internal/special"
	"github.com/MPCodeWriter21/digo-tui/internal/trash"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// TempOptions configure the temp-file finder screen.
type TempOptions struct {
	Root               string
	MaxDepth           int
	Workers            int
	Filters            filters.Set
	UseBuiltinPatterns bool
	Patterns           []string
	NerdFonts          bool
	Keys               keymap.Map
}

type tempEvent struct {
	run      int
	progress *analyzer.TempProgress
	result   *analyzer.TempResult
	err      error
}

type tempRow struct {
	group int
	item  int // -1 for a category header
}

// tempTickMsg keeps the spinner moving between engine progress snapshots.
type tempTickMsg struct {
	run int
}

type tempState struct {
	options TempOptions
	events  chan tea.Msg

	run      int
	running  bool
	spinner  int
	cancel   context.CancelFunc
	progress analyzer.TempProgress
	result   analyzer.TempResult
	err      error
	status   string

	rows     []tempRow
	cursor   int
	offset   int
	selected map[string]struct{}

	dialog   *deleteDialog
	deleting bool

	rename     *renameDialog
	moveBox    *moveDialog
	lastRename *batch.Result
	lastMove   *batch.MoveResult
	info       *infoPanel
}

// TempFinder is the temp and useless-file finder screen.
type TempFinder struct {
	state *tempState
}

// NewTemp builds the temp-file finder screen.
func NewTemp(options TempOptions) Screen {
	if options.MaxDepth < 0 {
		options.MaxDepth = 0
	}
	return TempFinder{state: &tempState{
		options:  options,
		events:   make(chan tea.Msg, 32),
		selected: make(map[string]struct{}),
	}}
}

// Init implements Screen.
func (t TempFinder) Init() tea.Cmd { return nil }

// Bindings implements HelpProvider.
func (t TempFinder) Bindings() []HelpBinding {
	keys := t.state.options.Keys
	return []HelpBinding{
		{Keys: HelpKeys(keys, "temp", "scan"), Description: "start scan"},
		{Keys: HelpKeys(keys, "temp", "cancel"), Description: "cancel scan"},
		{Keys: HelpKeys(keys, "temp", "move_down", "move_up"), Description: "move down / up"},
		{Keys: HelpKeys(keys, "temp", "first", "last"), Description: "first / last"},
		{Keys: HelpKeys(keys, "temp", "select"), Description: "select item"},
		{Keys: HelpKeys(keys, "temp", "copy_path", "copy_selected"), Description: "copy path(s)"},
		{Keys: HelpKeys(keys, "temp", "select_all", "clear"), Description: "all / clear"},
		{Keys: HelpKeys(keys, "temp", "next_group", "previous_group"), Description: "next / prev"},
		{Keys: HelpKeys(keys, "temp", "reveal", "info"), Description: "reveal / file info"},
		{Keys: HelpKeys(keys, "temp", "rename", "move", "undo"), Description: "batch rename / move / undo last batch"},
		{Keys: HelpKeys(keys, "temp", "delete"), Description: "delete selected"},
	}
}

// Analyze sets the scan root and starts a fresh temp-file scan. It replaces a
// running scan, so the Explorer can redirect the tab at any time.
func (t TempFinder) Analyze(root string) (Screen, tea.Cmd) {
	t.state.options.Root = root
	return t, t.startScan()
}

// CapturesTextInput reports whether the delete dialog is open.
func (t TempFinder) CapturesTextInput() bool {
	return t.state != nil && (t.state.dialog != nil || t.state.rename != nil || t.state.moveBox != nil)
}

// Update implements Screen.
func (t TempFinder) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if event, ok := msg.(copyDoneEvent); ok {
		if event.owner == Temp {
			t.state.applyCopy(event)
		}
		return t, nil
	}
	if event, ok := msg.(tempEvent); ok {
		if event.run != t.state.run {
			if t.state.running {
				return t, waitForTempEvent(t.state.events)
			}
			return t, nil
		}
		t.state.apply(event)
		if t.state.running {
			return t, waitForTempEvent(t.state.events)
		}
		return t, nil
	}
	if event, ok := msg.(deleteDoneEvent); ok {
		if event.owner == Temp {
			t.state.finishDelete(event)
		}
		return t, nil
	}
	if event, ok := msg.(deleteSizeEvent); ok {
		if event.owner == Temp && t.state.dialog == event.dialog {
			event.dialog.applySize(event)
		}
		return t, nil
	}
	if event, ok := msg.(infoProbeEvent); ok {
		if event.owner == Temp && t.state.info != nil {
			t.state.info.applyProbe(event)
		}
		return t, nil
	}
	if event, ok := msg.(infoHashEvent); ok {
		if event.owner == Temp && t.state.info != nil {
			t.state.info.applyHash(event)
		}
		return t, nil
	}
	if tick, ok := msg.(tempTickMsg); ok {
		if tick.run == t.state.run {
			t.state.spinner++
		}
		if t.state.running {
			return t, waitForTempEvent(t.state.events)
		}
		return t, nil
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return t, nil
	}
	return t.handleKey(key)
}

func (t TempFinder) handleKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := t.state
	if state.deleting {
		state.status = "Deletion is in progress..."
		return t, nil
	}
	if state.info != nil {
		switch key.String() {
		case "esc", "i":
			state.info = nil
		case "h":
			command, ok := state.info.startHash()
			if !ok {
				return t, nil
			}
			return t, command
		case "j", "down":
			state.move(1)
			return t.openInfo()
		case "k", "up":
			state.move(-1)
			return t.openInfo()
		}
		return t, nil
	}
	if state.dialog != nil {
		switch state.dialog.handleKey(key) {
		case deleteActionCancel:
			state.dialog = nil
			state.status = "Deletion cancelled."
		case deleteActionConfirm:
			return t.confirmDelete()
		}
		return t, nil
	}
	if state.rename != nil {
		switch state.rename.handleKey(key) {
		case renameActionCancel:
			state.rename = nil
			state.status = "Batch rename cancelled."
		case renameActionApplied:
			return t.finishRename()
		}
		return t, nil
	}
	if state.moveBox != nil {
		switch state.moveBox.handleKey(key) {
		case renameActionCancel:
			state.moveBox = nil
			state.status = "Batch move cancelled."
		case renameActionApplied:
			return t.finishMove()
		}
		return t, nil
	}

	switch state.options.Keys.Resolve("temp", key.String()) {
	case "enter", "s":
		return t.runAction("scan")
	case "c":
		return t.runAction("cancel")
	case "up", "k":
		state.move(-1)
	case "down", "j":
		state.move(1)
	case "home", "g":
		state.cursor = 0
	case "end", "G":
		if len(state.rows) > 0 {
			state.cursor = len(state.rows) - 1
		}
	case " ":
		state.toggleSelection()
	case "A":
		state.selectAll()
	case "esc":
		state.clearSelection()
	case "y":
		return t.copyFocused()
	case "Y":
		return t.copySelected()
	case "o":
		return t.revealFocused()
	case "i":
		return t.openInfo()
	case "J":
		state.jumpCategory(1)
	case "K":
		state.jumpCategory(-1)
	case "d", "delete":
		return t.openDeleteDialog()
	case "n":
		return t.openRenameDialog()
	case "v":
		return t.openMoveDialog()
	case "u":
		return t.undoRename()
	}
	return t, nil
}

// tempActions are the clickable chips above the temp-item list.
var tempActions = []Action{
	{ID: "scan", Label: "[scan]"},
	{ID: "cancel", Label: "[cancel]"},
}

// runAction runs one clickable chip.
func (t TempFinder) runAction(id string) (Screen, tea.Cmd) {
	state := t.state
	switch id {
	case "scan":
		if state.running {
			state.status = "A scan is already running. Press c to cancel it."
			return t, nil
		}
		return t, t.startScan()
	case "cancel":
		if !state.running || state.cancel == nil {
			state.status = "No scan is running."
			return t, nil
		}
		state.cancel()
		state.status = "Cancelling the scan..."
	}
	return t, nil
}

func (t TempFinder) copyFocused() (Screen, tea.Cmd) {
	paths := t.state.focusedPaths()
	if len(paths) == 0 {
		t.state.status = "Nothing to copy."
		return t, nil
	}
	t.state.status = "Copying path..."
	return t, copyPathsCommand(Temp, paths)
}

func (t TempFinder) copySelected() (Screen, tea.Cmd) {
	paths := t.state.selectedPaths()
	if len(paths) == 0 {
		return t.copyFocused()
	}
	t.state.status = fmt.Sprintf("Copying %d paths...", len(paths))
	return t, copyPathsCommand(Temp, paths)
}

func (t TempFinder) revealFocused() (Screen, tea.Cmd) {
	path, ok := t.state.focusedPath()
	if !ok {
		t.state.status = "Focus an item to reveal."
		return t, nil
	}
	if err := reveal.Show(path); err != nil {
		t.state.err = err
		t.state.status = "Could not open the file manager: " + err.Error()
		return t, nil
	}
	t.state.err = nil
	t.state.status = "Revealed " + path + " in the file manager."
	return t, nil
}

func (t TempFinder) startScan() tea.Cmd {
	state := t.state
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
	state.spinner = 0
	state.err = nil
	state.result = analyzer.TempResult{}
	state.rows = nil
	state.cursor = 0
	state.offset = 0
	state.selected = make(map[string]struct{})
	state.progress = analyzer.TempProgress{Phase: analyzer.TempScanning}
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
				case events <- tempTickMsg{run: run}:
				default:
				}
			}
		}
	}()

	go func() {
		defer close(done)
		result, err := analyzer.FindTempFiles(ctx, analyzer.TempOptions{
			Root:               options.Root,
			MaxDepth:           options.MaxDepth,
			Workers:            options.Workers,
			Filters:            options.Filters,
			UseBuiltinPatterns: options.UseBuiltinPatterns,
			Patterns:           options.Patterns,
			Progress: func(progress analyzer.TempProgress) {
				snapshot := progress
				select {
				case events <- tempEvent{run: run, progress: &snapshot}:
				default:
				}
			},
		})
		events <- tempEvent{run: run, result: &result, err: err}
	}()

	return waitForTempEvent(events)
}

func waitForTempEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-events
	}
}

func (s *tempState) apply(event tempEvent) {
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
	s.progress = analyzer.TempProgress{
		Phase:   analyzer.TempDone,
		Scanned: s.result.Items,
		Matched: s.result.Items,
		Bytes:   s.result.Bytes,
		Errors:  len(s.result.Errors),
	}
	s.rows = flattenTempGroups(s.result.Groups)
	if s.cursor >= len(s.rows) {
		s.cursor = maxInt(0, len(s.rows)-1)
	}
	s.status = formatTempResult(s.result, s.err)
}

func (s *tempState) move(delta int) {
	if len(s.rows) == 0 {
		return
	}
	s.cursor += delta
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= len(s.rows) {
		s.cursor = len(s.rows) - 1
	}
}

func (s *tempState) toggleSelection() {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return
	}
	row := s.rows[s.cursor]
	group := s.result.Groups[row.group]

	if row.item >= 0 {
		path := group.Items[row.item].Path
		togglePath(s.selected, path)
		return
	}

	selectAll := false
	for _, item := range group.Items {
		if _, ok := s.selected[item.Path]; !ok {
			selectAll = true
			break
		}
	}
	for _, item := range group.Items {
		if selectAll {
			s.selected[item.Path] = struct{}{}
		} else {
			delete(s.selected, item.Path)
		}
	}
}

func togglePath(selected map[string]struct{}, path string) {
	if _, ok := selected[path]; ok {
		delete(selected, path)
		return
	}
	selected[path] = struct{}{}
}

func (t TempFinder) openDeleteDialog() (Screen, tea.Cmd) {
	state := t.state
	targets := state.deleteTargets()
	if len(targets) == 0 {
		state.status = "Select items with space before deleting."
		return t, nil
	}
	state.dialog = newDeleteDialog(targets)
	return t, state.dialog.sizeCommand(Temp)
}

func (t TempFinder) openRenameDialog() (Screen, tea.Cmd) {
	state := t.state
	paths := state.selectedPaths()
	if len(paths) == 0 {
		paths = state.focusedPaths()
	}
	if len(paths) == 0 {
		state.status = "Select items with space before renaming."
		return t, nil
	}
	state.rename = newRenameDialog(state.options.Root, paths)
	return t, nil
}

func (t TempFinder) finishRename() (Screen, tea.Cmd) {
	state := t.state
	dialog := state.rename
	state.rename = nil
	if dialog == nil {
		return t, nil
	}
	if len(dialog.result.Done) > 0 {
		result := dialog.result
		state.lastRename = &result
		state.selected = make(map[string]struct{})
	}
	state.err = dialog.applyErr
	if len(dialog.result.Done) == 0 {
		state.status = dialog.status
		return t, nil
	}
	return t, t.startScan()
}

func (t TempFinder) openMoveDialog() (Screen, tea.Cmd) {
	state := t.state
	paths := state.selectedPaths()
	if len(paths) == 0 {
		paths = state.focusedPaths()
	}
	if len(paths) == 0 {
		state.status = "Select items with space before moving."
		return t, nil
	}
	state.moveBox = newMoveDialog(state.options.Root, paths)
	return t, nil
}

func (t TempFinder) finishMove() (Screen, tea.Cmd) {
	state := t.state
	dialog := state.moveBox
	state.moveBox = nil
	if dialog == nil {
		return t, nil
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
		return t, nil
	}
	return t, t.startScan()
}

func (t TempFinder) undoRename() (Screen, tea.Cmd) {
	state := t.state
	if state.lastMove != nil && len(state.lastMove.Done) > 0 {
		if err := state.lastMove.Undo(); err != nil {
			state.err = err
			return t, t.startScan()
		}
		state.lastMove = nil
		state.err = nil
		state.selected = make(map[string]struct{})
		return t, t.startScan()
	}
	if state.lastRename == nil || len(state.lastRename.Done) == 0 {
		state.status = "No batch operation to undo."
		return t, nil
	}
	if err := state.lastRename.Undo(); err != nil {
		state.err = err
		return t, t.startScan()
	}
	state.lastRename = nil
	state.err = nil
	state.selected = make(map[string]struct{})
	return t, t.startScan()
}

func (t TempFinder) confirmDelete() (Screen, tea.Cmd) {
	state := t.state
	dialog := state.dialog
	state.dialog = nil
	state.deleting = true

	paths := dialog.paths()
	mode := dialog.mode
	sizes, sizeUnknown := dialog.sizeMap()
	state.status = fmt.Sprintf("Removing %d items...", len(paths))

	return t, func() tea.Msg {
		result, err := trash.Delete(context.Background(), paths, mode)
		return deleteDoneEvent{owner: Temp, result: result, err: err, mode: mode, sizes: sizes, sizeUnknown: sizeUnknown}
	}
}

func (s *tempState) focusedPath() (string, bool) {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return "", false
	}
	row := s.rows[s.cursor]
	if row.item < 0 {
		return "", false
	}
	return s.result.Groups[row.group].Items[row.item].Path, true
}

func (s *tempState) focusedPaths() []string {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return nil
	}
	row := s.rows[s.cursor]
	group := s.result.Groups[row.group]
	if row.item >= 0 {
		return []string{group.Items[row.item].Path}
	}
	paths := make([]string, 0, len(group.Items))
	for _, item := range group.Items {
		paths = append(paths, item.Path)
	}
	return paths
}

func (s *tempState) selectedPaths() []string {
	paths := make([]string, 0, len(s.selected))
	for _, group := range s.result.Groups {
		for _, item := range group.Items {
			if _, ok := s.selected[item.Path]; ok {
				paths = append(paths, item.Path)
			}
		}
	}
	return paths
}

func (s *tempState) selectAll() {
	total := 0
	for _, group := range s.result.Groups {
		for _, item := range group.Items {
			s.selected[item.Path] = struct{}{}
			total++
		}
	}
	if total == 0 {
		s.status = "Nothing to select."
		return
	}
	s.status = fmt.Sprintf("Selected %d items.", total)
}

func (s *tempState) clearSelection() {
	if len(s.selected) == 0 {
		s.status = "No selection to clear."
		return
	}
	count := len(s.selected)
	s.selected = make(map[string]struct{})
	s.status = fmt.Sprintf("Cleared %d selected items.", count)
}

func (s *tempState) applyCopy(event copyDoneEvent) {
	s.status = copyStatus(event)
	if event.err != nil {
		s.err = event.err
		return
	}
	s.err = nil
}

func (s *tempState) jumpCategory(delta int) {
	for index := s.cursor + delta; index >= 0 && index < len(s.rows); index += delta {
		if s.rows[index].item < 0 {
			s.cursor = index
			return
		}
	}
	s.status = "No more categories."
}

func (s *tempState) deleteTargets() []deleteTarget {
	targets := make([]deleteTarget, 0, len(s.selected))
	for _, group := range s.result.Groups {
		for _, item := range group.Items {
			if _, ok := s.selected[item.Path]; !ok {
				continue
			}
			target := deleteTarget{Path: item.Path, IsDir: item.IsDir}
			if !item.IsDir {
				target.Size = item.Size
				target.SizeKnown = true
			}
			targets = append(targets, target)
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Path < targets[j].Path })
	return targets
}

func (s *tempState) finishDelete(event deleteDoneEvent) {
	s.deleting = false

	removed := make(map[string]struct{}, len(event.result.Succeeded))
	var removedBytes int64
	sizeUnknown := event.sizeUnknown
	for _, path := range event.result.Succeeded {
		removed[path] = struct{}{}
		delete(s.selected, path)
		if size, ok := event.sizes[path]; ok {
			removedBytes += size
		} else {
			sizeUnknown = true
		}
	}

	var removedItems int64
	var resultBytes int64
	groups := make([]analyzer.TempGroup, 0, len(s.result.Groups))
	for _, group := range s.result.Groups {
		items := make([]analyzer.TempItem, 0, len(group.Items))
		var bytes int64
		for _, item := range group.Items {
			if _, ok := removed[item.Path]; ok {
				removedItems++
				if !item.IsDir {
					resultBytes += item.Size
				}
				continue
			}
			items = append(items, item)
			if !item.IsDir {
				bytes += item.Size
			}
		}
		if len(items) == 0 {
			continue
		}
		groups = append(groups, analyzer.TempGroup{Category: group.Category, Items: items, Bytes: bytes})
	}
	s.result.Groups = groups
	s.result.Items -= removedItems
	if s.result.Items < 0 {
		s.result.Items = 0
	}
	s.result.Bytes -= resultBytes
	if s.result.Bytes < 0 {
		s.result.Bytes = 0
	}
	s.rows = flattenTempGroups(s.result.Groups)
	s.offset = 0
	if s.cursor >= len(s.rows) {
		s.cursor = maxInt(0, len(s.rows)-1)
	}

	action := "Moved"
	if event.mode == trash.ModePermanent {
		action = "Permanently deleted"
	}
	noun := "items"
	if removedItems == 1 {
		noun = "item"
	}
	status := fmt.Sprintf("%s %d %s (%s).", action, removedItems, noun, deletedSizeLabel(removedBytes, sizeUnknown))
	if len(event.result.Failed) > 0 {
		status += fmt.Sprintf(" %d failed: %s", len(event.result.Failed), summarizeFailure(event.result.Failed[0]))
	}
	s.err = nil
	if event.err != nil {
		status = "Deletion stopped: " + event.err.Error()
		if removedItems > 0 {
			status += fmt.Sprintf(" %d items were removed.", removedItems)
		}
		s.err = event.err
	} else if removedItems == 0 && len(event.result.Failed) > 0 {
		s.err = event.result.Failed[0]
	}
	s.status = status
}

func flattenTempGroups(groups []analyzer.TempGroup) []tempRow {
	rows := make([]tempRow, 0)
	for groupIndex, group := range groups {
		rows = append(rows, tempRow{group: groupIndex, item: -1})
		for itemIndex := range group.Items {
			rows = append(rows, tempRow{group: groupIndex, item: itemIndex})
		}
	}
	return rows
}

// View implements Screen.
func (t TempFinder) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := t.state

	lines := []string{
		styles.Title.Render("Temp files"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s  Patterns: %s",
			state.options.Root, state.patternLabel()), width)),
	}
	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	bar, _ := renderActionBar(styles, tempActions, width)
	lines = append(lines, statusStyle.Render(truncatePlain(state.statusText(width), width)), bar)

	if len(state.rows) == 0 {
		lines = append(lines, t.emptyLines(styles, width)...)
	} else {
		listHeight := height - len(lines) - 1
		if listHeight < 1 {
			listHeight = 1
		}
		state.ensureVisible(listHeight)
		lines = append(lines, t.renderRows(styles, width, listHeight)...)
	}

	lines = append(lines, styles.Muted.Render(truncatePlain(state.footerText(), width)))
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

func (s *tempState) patternLabel() string {
	custom := len(s.options.Patterns)
	switch {
	case s.options.UseBuiltinPatterns && custom > 0:
		return fmt.Sprintf("built-in + %d custom", custom)
	case s.options.UseBuiltinPatterns:
		return "built-in"
	case custom > 0:
		return fmt.Sprintf("%d custom", custom)
	default:
		return "none"
	}
}

func (s *tempState) statusText(width int) string {
	if s.running {
		frame := duplicateSpinner[s.spinner%len(duplicateSpinner)]
		barWidth := 20
		if width < 64 {
			barWidth = 10
		}
		switch s.progress.Phase {
		case analyzer.TempScanning:
			return fmt.Sprintf("%s Scanning %s entries · %s matches · %s",
				frame, formatCount(s.progress.Scanned), formatCount(s.progress.Matched), indeterminateBar(s.spinner, barWidth))
		case analyzer.TempChecking:
			return fmt.Sprintf("%s Checking empty directories · %s matches", frame, formatCount(s.progress.Matched))
		default:
			return frame + " Scanning..."
		}
	}
	if s.status != "" {
		return s.status
	}
	return "Ready."
}

func (t TempFinder) emptyLines(styles theme.Styles, width int) []string {
	if t.state.running {
		return nil
	}
	if t.state.err != nil {
		return []string{styles.Error.Render(truncatePlain("Scan failed: "+t.state.err.Error(), width))}
	}
	return []string{
		styles.Body.Render("Press enter or s to scan for temp and useless files."),
		styles.Muted.Render(truncatePlain("Patterns, empty files, empty directories, and broken symlinks are grouped by category.", width)),
	}
}

func (t TempFinder) renderRows(styles theme.Styles, width, listHeight int) []string {
	state := t.state
	end := state.offset + listHeight
	if end > len(state.rows) {
		end = len(state.rows)
	}

	lines := make([]string, 0, listHeight)
	for index := state.offset; index < end; index++ {
		lines = append(lines, state.renderRow(styles, width, state.rows[index], index == state.cursor))
	}
	return lines
}

func (s *tempState) renderRow(styles theme.Styles, width int, row tempRow, cursor bool) string {
	group := s.result.Groups[row.group]

	selectedEntry := false
	item := analyzer.TempItem{}
	if row.item >= 0 {
		item = group.Items[row.item]
		_, selectedEntry = s.selected[item.Path]
	}

	background := lipgloss.Color("")
	if cursor {
		background = styles.Palette.Selection
	} else if selectedEntry {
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

	if row.item < 0 {
		header := fmt.Sprintf("%s  %d items  %s", group.Category.Label(), len(group.Items), humanBytes(group.Bytes))
		available := maxInt(4, width-2)
		header = truncatePlain(header, available)
		header += strings.Repeat(" ", maxInt(0, available-len([]rune(header))))
		return prefix + accent.Render(header)
	}

	marker := body.Render("  ")
	if selectedEntry {
		marker = success.Render("▌ ")
	}
	name := item.RelPath
	if item.IsDir {
		name += "/"
	}
	if item.Pattern != "" {
		name += "  (" + item.Pattern + ")"
	}

	builder := strings.Builder{}
	builder.WriteString(prefix)
	builder.WriteString(marker)
	available := width - 4
	if s.options.NerdFonts {
		builder.WriteString(body.Render(icons.For(item.Name, item.IsDir, item.Kind) + " "))
		available -= 2
	}
	available = maxInt(4, available)

	tag := ""
	if item.Kind != special.None {
		tag = " " + item.Kind.Label()
	}
	if background != "" {
		text := truncatePlain(name+tag, available)
		text += strings.Repeat(" ", maxInt(0, available-len([]rune(text))))
		builder.WriteString(body.Render(text))
		return builder.String()
	}

	nameWidth := maxInt(4, available-len([]rune(tag)))
	builder.WriteString(body.Render(truncatePlain(name, nameWidth)))
	if tag != "" {
		builder.WriteString(muted.Render(tag))
	}
	return builder.String()
}

func (s *tempState) ensureVisible(listHeight int) {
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

func (s *tempState) footerText() string {
	if s.deleting {
		return "Deletion is in progress..."
	}
	selected, bytes := s.selectionTotals()
	hints := "enter/s scan  j/k move  space select  y copy  J/K cat  o reveal  d delete"
	if len(s.rows) > 0 {
		hints += fmt.Sprintf("  selected: %d (%s)", selected, humanBytes(bytes))
	}
	return hints
}

func (s *tempState) selectionTotals() (int, int64) {
	var (
		count int
		bytes int64
	)
	for _, group := range s.result.Groups {
		for _, item := range group.Items {
			if _, ok := s.selected[item.Path]; ok {
				count++
				if !item.IsDir {
					bytes += item.Size
				}
			}
		}
	}
	return count, bytes
}

func formatTempResult(result analyzer.TempResult, err error) string {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "Scan cancelled. Partial results are shown."
		}
		return "Scan failed: " + err.Error()
	}
	if result.Items == 0 {
		status := "No temp or useless files found."
		if len(result.Errors) > 0 {
			status += fmt.Sprintf(" %d errors were skipped.", len(result.Errors))
		}
		return status
	}
	categoryWord := "categories"
	if len(result.Groups) == 1 {
		categoryWord = "category"
	}
	status := fmt.Sprintf("%d items in %d %s (%s). Select items with space, then press d to delete.",
		result.Items, len(result.Groups), categoryWord, humanBytes(result.Bytes))
	if len(result.Errors) > 0 {
		status += fmt.Sprintf(" %d errors were skipped.", len(result.Errors))
	}
	return status
}
