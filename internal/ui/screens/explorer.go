package screens

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/batch"
	"github.com/MPCodeWriter21/digo-tui/internal/dirsize"
	"github.com/MPCodeWriter21/digo-tui/internal/explorer"
	"github.com/MPCodeWriter21/digo-tui/internal/icons"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/reveal"
	"github.com/MPCodeWriter21/digo-tui/internal/special"
	"github.com/MPCodeWriter21/digo-tui/internal/terminal"
	"github.com/MPCodeWriter21/digo-tui/internal/trash"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
	"github.com/MPCodeWriter21/digo-tui/internal/watcher"
)

// ExplorerOptions configure the Explorer screen.
type ExplorerOptions struct {
	Root           string
	ShowHidden     bool
	NerdFonts      bool
	Keys           keymap.Map
	SaveShowHidden func(bool) error
	// Terminals runs interactive shells for the Explorer. Nil disables the
	// terminal actions with a clear status message.
	Terminals *terminal.Manager
	// TerminalMode is how a new session docks: floating, bottom, or right.
	TerminalMode string
}

type explorerState struct {
	options ExplorerOptions

	cwd        string
	allEntries []explorer.Entry
	entries    []explorer.Entry
	filter     string
	cursor     int
	offset     int
	selected   map[string]struct{}
	sort       explorer.SortField
	reverse    bool

	showHidden bool
	status     string
	err        error

	dialog   *deleteDialog
	deleting bool

	rename     *renameDialog
	moveBox    *moveDialog
	pasteBox   *pasteDialog
	lastRename *batch.Result
	lastMove   *batch.MoveResult

	clipboard clipboardState
	pasting   bool

	info *infoPanel

	anchor     int
	history    []string
	historyPos int

	showSizes  bool
	sizeRun    int
	dirSizes   map[string]dirSize
	sizeActive map[string]struct{}
	sizeCtx    context.Context
	sizeCancel context.CancelFunc
	watch      dirWatcher
	watchDir   string

	analysisMenu   bool
	analysisCursor int

	search searchState
	menu   *explorerMenu
	term   *terminalUI
}

// dirSize is one background directory-size result.
type dirSize struct {
	bytes int64
	done  bool
	err   error
}

// dirWatcher is the subset of watcher.Watcher the Explorer uses. Tests swap in
// a fake through the state.
type dirWatcher interface {
	Events() <-chan struct{}
	Close() error
}

// watchEvent reports that the watched directory changed on disk.
type watchEvent struct {
	owner ID
	dir   string
}

// dirSizeEvent reports one finished directory walk.
type dirSizeEvent struct {
	owner ID
	run   int
	path  string
	bytes int64
	err   error
}

type analysisTarget struct {
	ID          ID
	Title       string
	Description string
}

var analysisTargets = []analysisTarget{
	{
		ID:          Overview,
		Title:       "Full overview",
		Description: "Run every analyzer and show one summary",
	},
	{
		ID:          Duplicates,
		Title:       "Duplicate finder",
		Description: "Find identical files",
	},
	{
		ID:          Temp,
		Title:       "Temp files",
		Description: "Find temp files, empty entries, and broken symlinks",
	},
	{
		ID:          Stats,
		Title:       "File types",
		Description: "See what takes space, grouped by file type",
	},
}

// FileExplorer is the interactive file explorer.
type FileExplorer struct {
	state *explorerState
}

// NewExplorer builds the Explorer screen and lists the start directory.
func NewExplorer(options ExplorerOptions) Screen {
	state := &explorerState{
		options:    options,
		cwd:        options.Root,
		selected:   make(map[string]struct{}),
		sort:       explorer.SortName,
		showHidden: options.ShowHidden,
		dirSizes:   make(map[string]dirSize),
		sizeActive: make(map[string]struct{}),
		historyPos: -1,
	}
	if err := state.load(options.Root); err != nil {
		state.err = err
		state.status = "Cannot read " + options.Root + ": " + err.Error()
	} else {
		state.pushHistory(options.Root)
	}
	return FileExplorer{state: state}
}

// Init implements Screen. It starts watching the current directory so external
// changes refresh the listing, and wakes the UI when a terminal writes.
func (e FileExplorer) Init() tea.Cmd {
	commands := []tea.Cmd{e.state.watchCommand()}
	if command := waitForTerminal(e.state.options.Terminals); command != nil {
		commands = append(commands, command)
	}
	return tea.Batch(commands...)
}

// Bindings implements HelpProvider.
func (e FileExplorer) Bindings() []HelpBinding {
	keys := e.state.options.Keys
	return []HelpBinding{
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "move_down", "move_up"), Description: "move down / up"},
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "first", "last"), Description: "first / last"},
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "open", "enter_dir"), Description: "open entry / enter directory"},
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "parent"), Description: "go to parent"},
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "jump"), Description: "jump to path"},
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "history_back", "history_forward", "home"), Description: "back / forward / home"},
		{Group: "Navigation", Keys: HelpKeys(keys, "explorer", "refresh"), Description: "reload"},
		{Group: "Selection", Keys: HelpKeys(keys, "explorer", "select"), Description: "select entry"},
		{Group: "Selection", Keys: HelpKeys(keys, "explorer", "select_all", "clear", "invert"), Description: "all / clear / invert"},
		{Group: "Selection", Keys: HelpKeys(keys, "explorer", "extend_up", "extend_down"), Description: "extend the selection"},
		{Group: "Selection", Keys: HelpKeys(keys, "explorer", "extend_home", "extend_end"), Description: "extend to first / last"},
		{Group: "Selection", Keys: HelpKeys(keys, "explorer", "copy_path", "copy_selected"), Description: "copy path(s)"},
		{Group: "Files", Keys: HelpKeys(keys, "explorer", "copy_files", "cut_files", "paste"), Description: "copy / cut / paste files"},
		{Group: "Files", Keys: HelpKeys(keys, "explorer", "rename_file", "new_folder", "new_file"), Description: "rename / new folder / new file"},
		{Group: "Files", Keys: HelpKeys(keys, "explorer", "rename", "move", "undo"), Description: "batch rename / move / undo"},
		{Group: "Files", Keys: HelpKeys(keys, "explorer", "delete"), Description: "delete selected"},
		{Group: "Files", Keys: HelpKeys(keys, "explorer", "edit", "info"), Description: "edit / file info"},
		{Group: "Files", Keys: HelpKeys(keys, "explorer", "reveal"), Description: "reveal in the file manager"},
		{Group: "View", Keys: HelpKeys(keys, "explorer", "filter"), Description: "filter by name"},
		{Group: "View", Keys: HelpKeys(keys, "explorer", "find_name", "find_content"), Description: "find names / contents"},
		{Group: "View", Keys: HelpKeys(keys, "explorer", "sizes"), Description: "dir sizes"},
		{Group: "View", Keys: HelpKeys(keys, "explorer", "hidden"), Description: "toggle hidden"},
		{Group: "View", Keys: HelpKeys(keys, "explorer", "sort", "reverse"), Description: "sort / reverse"},
		{Group: "Analysis", Keys: HelpKeys(keys, "explorer", "analysis", "overview"), Description: "analyze / full overview"},
		{Group: "Terminal", Keys: HelpKeys(keys, "explorer", "terminal"), Description: "open a shell here"},
		{Group: "Terminal", Keys: HelpKeys(keys, "explorer", "terminal_focus"), Description: "focus or detach the terminal"},
		{Group: "Terminal", Keys: HelpKeys(keys, "explorer", "terminal_minimize"), Description: "minimize or restore"},
		{Group: "Terminal", Keys: HelpKeys(keys, "explorer", "terminal_split"), Description: "cycle docking"},
		{Group: "Terminal", Keys: HelpKeys(keys, "explorer", "terminal_switch", "terminal_close"), Description: "sessions / close"},
	}
}

// CapturesTextInput reports whether a dialog or prompt is reading raw text.
func (e FileExplorer) CapturesTextInput() bool {
	if e.state == nil {
		return false
	}
	return e.state.menu != nil || e.state.dialog != nil || e.state.rename != nil ||
		e.state.moveBox != nil || e.state.pasteBox != nil || e.state.search.prompt != promptNone
}

// Update implements Screen.
func (e FileExplorer) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if event, ok := msg.(deleteDoneEvent); ok {
		if event.owner == Explorer {
			e.state.finishDelete(event)
		}
		return e, nil
	}
	if event, ok := msg.(copyDoneEvent); ok {
		if event.owner == Explorer {
			e.state.applyCopy(event)
		}
		return e, nil
	}
	if event, ok := msg.(pasteDoneEvent); ok {
		if event.owner == Explorer {
			return e, e.state.finishPaste(event)
		}
		return e, nil
	}
	if event, ok := msg.(editorDoneEvent); ok {
		if event.owner == Explorer {
			e.state.status = editorStatus(event)
			return e, nil
		}
		return e, nil
	}
	if event, ok := msg.(infoProbeEvent); ok {
		if event.owner == Explorer && e.state.info != nil {
			e.state.info.applyProbe(event)
		}
		return e, nil
	}
	if event, ok := msg.(infoHashEvent); ok {
		if event.owner == Explorer && e.state.info != nil {
			e.state.info.applyHash(event)
		}
		return e, nil
	}
	if event, ok := msg.(dirSizeEvent); ok {
		if event.owner == Explorer {
			e.state.applyDirSize(event)
		}
		return e, nil
	}
	if event, ok := msg.(deleteSizeEvent); ok {
		if event.owner == Explorer && e.state.dialog == event.dialog {
			event.dialog.applySize(event)
		}
		return e, nil
	}
	if event, ok := msg.(watchEvent); ok {
		if event.owner == Explorer && event.dir == e.state.cwd {
			return e, e.state.handleDirectoryChange()
		}
		return e, nil
	}
	if event, ok := msg.(searchResultEvent); ok {
		if event.owner == Explorer && event.run == e.state.search.run {
			e.state.applySearchResults(event)
		}
		return e, nil
	}
	if _, ok := msg.(terminalWakeMsg); ok {
		// Coalesced wake-ups: one pending repaint is enough.
		if e.state.options.Terminals == nil {
			return e, nil
		}
		e.reapTerminals()
		return e, waitForTerminal(e.state.options.Terminals)
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return e, nil
	}
	return e.handleKey(key)
}

func (e FileExplorer) handleKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := e.state
	if state.deleting {
		state.status = "Deletion is in progress..."
		return e, nil
	}
	if command, handled := e.handleTerminalKey(key); handled {
		return e, command
	}
	if state.menu != nil {
		return e.handleMenuKey(key)
	}
	if state.info != nil {
		switch key.String() {
		case "esc", "i":
			state.info = nil
		case "h":
			command, ok := state.info.startHash()
			if !ok {
				return e, nil
			}
			return e, command
		case "j", "down":
			state.move(1)
			return e.openInfo()
		case "k", "up":
			state.move(-1)
			return e.openInfo()
		}
		return e, nil
	}
	if state.dialog != nil {
		switch state.dialog.handleKey(key) {
		case deleteActionCancel:
			state.dialog = nil
			state.status = "Deletion cancelled."
		case deleteActionConfirm:
			return e.confirmDelete()
		}
		return e, nil
	}
	if state.rename != nil {
		switch state.rename.handleKey(key) {
		case renameActionCancel:
			state.rename = nil
			state.status = "Batch rename cancelled."
		case renameActionApplied:
			return e.finishRename()
		}
		return e, nil
	}
	if state.moveBox != nil {
		switch state.moveBox.handleKey(key) {
		case renameActionCancel:
			state.moveBox = nil
			state.status = "Batch move cancelled."
		case renameActionApplied:
			return e.finishMove()
		}
		return e, nil
	}
	if state.pasteBox != nil {
		switch state.pasteBox.handleKey(key) {
		case pasteActionCancel:
			state.pasteBox = nil
			state.status = "Paste cancelled."
		case pasteActionApplied:
			return e.startPaste()
		}
		return e, nil
	}
	if state.pasting {
		state.status = "Paste is in progress..."
		return e, nil
	}
	if state.search.prompt != promptNone {
		return e.handlePromptKey(key)
	}
	if state.search.active {
		return e.handleSearchKey(key)
	}
	if state.analysisMenu {
		return e.handleAnalysisKey(key)
	}
	if action := e.terminalActionForKey(key.String()); action != "" {
		return e.runTerminalAction(action)
	}

	switch state.options.Keys.Resolve("explorer", key.String()) {
	case "up", "k":
		state.move(-1)
		state.anchor = state.cursor
	case "down", "j":
		state.move(1)
		state.anchor = state.cursor
	case "shift+up":
		state.extendSelection(-1)
	case "shift+down":
		state.extendSelection(1)
	case "shift+home":
		state.selectTo(0)
	case "shift+end":
		state.selectTo(len(state.entries) - 1)
	case "home", "g":
		state.cursor = 0
		state.anchor = state.cursor
	case "end", "G":
		if len(state.entries) > 0 {
			state.cursor = len(state.entries) - 1
		}
		state.anchor = state.cursor
	case "enter":
		return e.activate()
	case "right", "l":
		if entry, ok := state.current(); ok && entry.IsDir {
			return e, state.navigate(entry.Path, "")
		} else if ok {
			state.status = entry.Name + " is not a directory."
		}
	case "left", "h", "backspace":
		if parent, ok := explorer.Parent(state.cwd); ok {
			return e, state.navigate(parent, state.cwd)
		}
		state.status = "Already at the filesystem root."
	case " ":
		state.toggleSelection()
		state.anchor = state.cursor
	case "A":
		state.selectAll()
	case "I":
		state.invertSelection()
	case "esc":
		if state.filter != "" {
			state.filter = ""
			state.applyFilterKeepFocus()
			state.status = "Filter cleared."
			return e, nil
		}
		state.clearSelection()
	case "y":
		return e.copyFocused()
	case "Y":
		return e.copySelected()
	case "o":
		return e.revealFocused()
	case "a":
		state.analysisMenu = true
		state.analysisCursor = 0
	case "O":
		root := state.analysisTarget()
		state.status = "Starting full overview in " + root + "."
		return e, analysisRequestCommand(Overview, root)
	case "/":
		return e.startPrompt(promptFilter)
	case "f":
		return e.startPrompt(promptSearchName)
	case "c":
		return e.startPrompt(promptSearchContent)
	case "J":
		return e.startPrompt(promptJump)
	case "z":
		state.showSizes = !state.showSizes
		if !state.showSizes {
			// Keep the cache: toggling back on should not walk the
			// directories again. "r" recomputes.
			state.cancelSizes()
			return e, nil
		}
		return e, state.requestSizes()
	case "d", "delete":
		return e.openDeleteDialog()
	case "n":
		return e.openRenameDialog()
	case "v":
		return e.openMoveDialog()
	case "u":
		return e.undoRename()
	case "R", "f2":
		return e.startSingleRename()
	case "N":
		return e.startPrompt(promptNewFolder)
	case "F":
		return e.startPrompt(promptNewFile)
	case "e":
		return e.openEditor()
	case "i":
		return e.openInfo()
	case "t":
		return e.openTerminal()
	case "C":
		return e.storeClipboard(false)
	case "X":
		return e.storeClipboard(true)
	case "P":
		return e.openPasteDialog()
	case "[":
		return e.navigateHistory(-1)
	case "]":
		return e.navigateHistory(1)
	case "~":
		if home, err := os.UserHomeDir(); err == nil {
			return e, state.navigate(home, "")
		}
		state.status = "Cannot find the home directory."
	case ".", "H":
		return e, state.toggleHidden()
	case "s":
		state.sort = state.sort.Next()
		state.sortEntriesKeepFocus()
		state.status = fmt.Sprintf("Sorted by %s (%s).", state.sort.Label(), state.directionLabel())
	case "S":
		state.reverse = !state.reverse
		state.sortEntriesKeepFocus()
		state.status = fmt.Sprintf("Sorted by %s (%s).", state.sort.Label(), state.directionLabel())
	case "r":
		return e, state.refresh()
	}
	return e, nil
}

func (e FileExplorer) activate() (Screen, tea.Cmd) {
	state := e.state
	entry, ok := state.current()
	if !ok {
		return e, nil
	}
	if entry.IsDir {
		return e, state.navigate(entry.Path, "")
	}

	if err := openExternal(entry.Path); err != nil {
		state.err = err
		state.status = "Could not open " + entry.Name + ": " + err.Error()
		return e, nil
	}
	state.err = nil
	state.status = "Opened " + entry.Name + "."
	return e, nil
}

func (e FileExplorer) copyFocused() (Screen, tea.Cmd) {
	path, ok := e.state.focusedPath()
	if !ok {
		e.state.status = "Nothing to copy."
		return e, nil
	}
	e.state.status = "Copying path..."
	return e, copyPathsCommand(Explorer, []string{path})
}

func (e FileExplorer) copySelected() (Screen, tea.Cmd) {
	paths := e.state.selectedPaths()
	if len(paths) == 0 {
		return e.copyFocused()
	}
	e.state.status = fmt.Sprintf("Copying %d paths...", len(paths))
	return e, copyPathsCommand(Explorer, paths)
}

func (e FileExplorer) revealFocused() (Screen, tea.Cmd) {
	path, ok := e.state.focusedPath()
	if !ok {
		e.state.status = "Nothing to reveal."
		return e, nil
	}
	if err := reveal.Show(path); err != nil {
		e.state.err = err
		e.state.status = "Could not open the file manager: " + err.Error()
		return e, nil
	}
	e.state.err = nil
	e.state.status = "Revealed " + path + " in the file manager."
	return e, nil
}

func (e FileExplorer) handleAnalysisKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := e.state
	switch key.String() {
	case "esc", "a":
		state.analysisMenu = false
		state.status = "Analysis cancelled."
	case "up", "k":
		state.analysisCursor = (state.analysisCursor - 1 + len(analysisTargets)) % len(analysisTargets)
	case "down", "j", "tab":
		state.analysisCursor = (state.analysisCursor + 1) % len(analysisTargets)
	case "enter":
		target := analysisTargets[state.analysisCursor]
		root := state.analysisTarget()
		state.analysisMenu = false
		state.status = "Starting " + target.Title + " in " + root + "."
		return e, func() tea.Msg {
			return AnalysisRequest{Target: target.ID, Root: root}
		}
	}
	return e, nil
}

// analysisTarget returns the focused directory, or the current directory when
// the cursor is on a file or the listing is empty.
func (s *explorerState) analysisTarget() string {
	if entry, ok := s.current(); ok && entry.IsDir {
		return entry.Path
	}
	return s.cwd
}

func (e FileExplorer) openDeleteDialog() (Screen, tea.Cmd) {
	state := e.state
	targets := state.deleteTargets()
	if len(targets) == 0 {
		state.status = "Nothing to delete."
		return e, nil
	}
	state.dialog = newDeleteDialog(targets)
	return e, state.dialog.sizeCommand(Explorer)
}

func (e FileExplorer) openRenameDialog() (Screen, tea.Cmd) {
	state := e.state
	paths := state.selectedPaths()
	if len(paths) == 0 {
		if entry, ok := state.current(); ok {
			paths = []string{entry.Path}
		}
	}
	if len(paths) == 0 {
		state.status = "Nothing to rename."
		return e, nil
	}
	state.rename = newRenameDialog(state.cwd, paths)
	return e, nil
}

func (e FileExplorer) finishRename() (Screen, tea.Cmd) {
	state := e.state
	dialog := state.rename
	state.rename = nil
	if dialog == nil {
		return e, nil
	}
	state.lastRename = nil
	if len(dialog.result.Done) > 0 {
		result := dialog.result
		state.lastRename = &result
		state.selected = make(map[string]struct{})
	}
	state.err = dialog.applyErr
	command := state.refresh()
	if len(dialog.result.Done) > 0 {
		state.status = dialog.status + " Press u to undo."
	} else {
		state.status = dialog.status
	}
	return e, command
}

func (e FileExplorer) openMoveDialog() (Screen, tea.Cmd) {
	state := e.state
	paths := state.selectedPaths()
	if len(paths) == 0 {
		if entry, ok := state.current(); ok {
			paths = []string{entry.Path}
		}
	}
	if len(paths) == 0 {
		state.status = "Nothing to move."
		return e, nil
	}
	state.moveBox = newMoveDialog(state.cwd, paths)
	return e, nil
}

func (e FileExplorer) finishMove() (Screen, tea.Cmd) {
	state := e.state
	dialog := state.moveBox
	state.moveBox = nil
	if dialog == nil {
		return e, nil
	}
	if len(dialog.result.Done) > 0 {
		result := dialog.result
		state.lastMove = &result
		state.lastRename = nil
		state.selected = make(map[string]struct{})
	}
	state.err = dialog.applyErr
	command := state.refresh()
	if len(dialog.result.Done) > 0 {
		state.status = dialog.status + " Press u to undo."
	} else {
		state.status = dialog.status
	}
	return e, command
}

func (e FileExplorer) undoRename() (Screen, tea.Cmd) {
	state := e.state
	if state.lastMove != nil && len(state.lastMove.Done) > 0 {
		count := len(state.lastMove.Done)
		if err := state.lastMove.Undo(); err != nil {
			state.err = err
			state.status = "Undo failed: " + err.Error()
			return e, state.refresh()
		}
		state.lastMove = nil
		state.err = nil
		state.selected = make(map[string]struct{})
		command := state.refresh()
		state.status = fmt.Sprintf("Restored %d original %s.", count, plural(count, "path", "paths"))
		return e, command
	}
	if state.lastRename == nil || len(state.lastRename.Done) == 0 {
		state.status = "No batch operation to undo."
		return e, nil
	}
	count := len(state.lastRename.Done)
	if err := state.lastRename.Undo(); err != nil {
		state.err = err
		state.status = "Undo failed: " + err.Error()
		return e, state.refresh()
	}
	state.lastRename = nil
	state.err = nil
	state.selected = make(map[string]struct{})
	command := state.refresh()
	state.status = fmt.Sprintf("Restored %d original %s.", count, plural(count, "name", "names"))
	return e, command
}

func (e FileExplorer) confirmDelete() (Screen, tea.Cmd) {
	state := e.state
	dialog := state.dialog
	state.dialog = nil
	state.deleting = true

	paths := dialog.paths()
	mode := dialog.mode
	sizes, sizeUnknown := dialog.sizeMap()
	state.status = fmt.Sprintf("Removing %d entries...", len(paths))

	return e, func() tea.Msg {
		result, err := trash.Delete(context.Background(), paths, mode)
		return deleteDoneEvent{owner: Explorer, result: result, err: err, mode: mode, sizes: sizes, sizeUnknown: sizeUnknown}
	}
}

func (s *explorerState) load(dir string) error {
	entries, err := explorer.ReadDir(dir, s.showHidden)
	if err != nil {
		return err
	}
	s.cwd = dir
	s.allEntries = entries
	s.entries = entries
	s.cursor = 0
	s.offset = 0
	s.selected = make(map[string]struct{})
	s.err = nil
	s.sortEntries()
	return nil
}

func (s *explorerState) navigate(dir, focus string) tea.Cmd {
	return s.openDirectory(dir, focus, true)
}

func (s *explorerState) openDirectory(dir, focus string, record bool) tea.Cmd {
	changed := !samePath(dir, s.cwd)
	if changed {
		s.cancelSizes()
	}
	if err := s.load(dir); err != nil {
		s.err = err
		s.status = "Cannot open " + dir + ": " + err.Error()
		return nil
	}
	if record {
		s.pushHistory(dir)
	}
	if focus != "" {
		s.focusEntry(focus)
	}
	s.status = fmt.Sprintf("%d entries.", len(s.entries))
	commands := []tea.Cmd{s.requestSizes()}
	if changed || s.watch == nil {
		commands = append(commands, s.watchCommand())
	}
	return tea.Batch(commands...)
}

// focusEntry puts the cursor on path when it is present in the listing.
func (s *explorerState) focusEntry(path string) {
	for index, entry := range s.entries {
		if samePath(entry.Path, path) {
			s.cursor = index
			return
		}
	}
}

func (s *explorerState) refresh() tea.Cmd {
	// An explicit reload is the way to pick up size changes.
	s.cancelSizes()
	s.dirSizes = make(map[string]dirSize)
	if err := s.load(s.cwd); err != nil {
		s.err = err
		s.status = "Cannot refresh " + s.cwd + ": " + err.Error()
		return nil
	}
	s.status = fmt.Sprintf("%d entries.", len(s.entries))
	return s.requestSizes()
}

// cancelSizes stops any directory walk started for the current listing.
func (s *explorerState) cancelSizes() {
	if s.sizeCancel != nil {
		s.sizeCancel()
	}
	s.sizeCtx = nil
	s.sizeCancel = nil
	s.sizeRun++
	for path := range s.sizeActive {
		delete(s.sizeActive, path)
	}
}

// waitForWatchEvent blocks until the directory watcher reports a change.
// A closed channel means the watcher stopped, so no further event is sent.
func waitForWatchEvent(owner ID, dir string, events <-chan struct{}) tea.Cmd {
	return func() tea.Msg {
		if _, ok := <-events; !ok {
			return nil
		}
		return watchEvent{owner: owner, dir: dir}
	}
}

// watchCommand starts watching the current directory. A watch failure leaves
// the Explorer usable; only automatic refresh is unavailable.
func (s *explorerState) watchCommand() tea.Cmd {
	s.stopWatch()
	dirWatcher, err := watcher.New(s.cwd, watcher.DefaultDebounce)
	if err != nil {
		return nil
	}
	s.watch = dirWatcher
	s.watchDir = s.cwd
	return waitForWatchEvent(Explorer, s.cwd, dirWatcher.Events())
}

func (s *explorerState) stopWatch() {
	if s.watch != nil {
		_ = s.watch.Close()
		s.watch = nil
	}
	s.watchDir = ""
}

// nextWatchEvent arms the next change notification for the active watcher.
func (s *explorerState) nextWatchEvent() tea.Cmd {
	if s.watch == nil {
		return nil
	}
	return waitForWatchEvent(Explorer, s.watchDir, s.watch.Events())
}

// handleDirectoryChange refreshes the listing after an external change. A
// deletion in progress keeps its own bookkeeping; the next change refreshes.
func (s *explorerState) handleDirectoryChange() tea.Cmd {
	if s.deleting {
		return s.nextWatchEvent()
	}
	return tea.Batch(s.reloadFromDisk(), s.nextWatchEvent())
}

// reloadFromDisk refreshes the listing after an external change. The cursor,
// selection, and scroll position follow the same entries when they survive.
// The status line is left alone so transient size messages do not hide it.
func (s *explorerState) reloadFromDisk() tea.Cmd {
	focus := ""
	if entry, ok := s.current(); ok {
		focus = entry.Path
	}
	cursor := s.cursor
	offset := s.offset
	selected := make(map[string]struct{}, len(s.selected))
	for path := range s.selected {
		selected[path] = struct{}{}
	}

	if err := s.load(s.cwd); err != nil {
		s.err = err
		s.status = "Auto-refresh failed: " + err.Error()
		s.stopWatch()
		return nil
	}

	for path := range selected {
		if s.hasEntry(path) {
			s.selected[path] = struct{}{}
		}
	}
	if focus != "" {
		s.focusEntry(focus)
	} else if cursor >= len(s.entries) {
		s.cursor = maxInt(0, len(s.entries)-1)
	} else {
		s.cursor = cursor
	}
	s.offset = offset
	return s.requestSizes()
}

// hasEntry reports whether path is part of the current listing, including
// entries hidden by the filter.
func (s *explorerState) hasEntry(path string) bool {
	for _, entry := range s.allEntries {
		if samePath(entry.Path, path) {
			return true
		}
	}
	return false
}

// requestSizes starts one background walk per visible directory that has no
// cached size yet. Completed sizes survive navigation and listing changes, so
// toggling hidden files only walks directories that were not measured before.
func (s *explorerState) requestSizes() tea.Cmd {
	if !s.showSizes {
		return nil
	}
	if s.sizeActive == nil {
		s.sizeActive = make(map[string]struct{})
	}
	if s.sizeCtx == nil {
		s.sizeCtx, s.sizeCancel = context.WithCancel(context.Background())
	}
	ctx := s.sizeCtx
	run := s.sizeRun
	commands := make([]tea.Cmd, 0, len(s.entries))
	for _, entry := range s.entries {
		if !entry.IsDir || entry.IsSymlink {
			continue
		}
		if size, cached := s.dirSizes[entry.Path]; cached && size.done {
			continue
		}
		if _, active := s.sizeActive[entry.Path]; active {
			continue
		}
		path := entry.Path
		s.sizeActive[path] = struct{}{}
		commands = append(commands, func() tea.Msg {
			bytes, err := dirsize.Size(ctx, path)
			return dirSizeEvent{owner: Explorer, run: run, path: path, bytes: bytes, err: err}
		})
	}
	if len(commands) == 0 {
		return nil
	}
	return tea.Batch(commands...)
}

// applyDirSize records one finished walk. Results from a superseded run are
// dropped, and a size sort is reapplied so directories move to their place.
func (s *explorerState) applyDirSize(event dirSizeEvent) {
	if event.run != s.sizeRun {
		return
	}
	delete(s.sizeActive, event.path)
	s.dirSizes[event.path] = dirSize{bytes: event.bytes, done: true, err: event.err}
	if s.sort == explorer.SortSize {
		s.sortEntriesKeepFocus()
	}
}

func (s *explorerState) sortEntries() {
	explorer.SortBy(s.allEntries, s.sort, s.reverse, s.effectiveSize)
	s.applyFilter()
}

// applyFilter rebuilds the visible listing from allEntries using the current
// name filter.
func (s *explorerState) applyFilter() {
	if s.filter == "" {
		s.entries = s.allEntries
	} else {
		query := strings.ToLower(s.filter)
		filtered := make([]explorer.Entry, 0, len(s.allEntries))
		for _, entry := range s.allEntries {
			if strings.Contains(strings.ToLower(entry.Name), query) {
				filtered = append(filtered, entry)
			}
		}
		s.entries = filtered
	}
	if s.cursor >= len(s.entries) {
		s.cursor = maxInt(0, len(s.entries)-1)
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
}

// applyFilterKeepFocus rebuilds the filtered listing and keeps the cursor on
// the same entry when the filter still shows it.
func (s *explorerState) applyFilterKeepFocus() {
	focus := ""
	if entry, ok := s.current(); ok {
		focus = entry.Path
	}
	s.applyFilter()
	if focus != "" {
		s.focusEntry(focus)
	}
}

// sortEntriesKeepFocus reorders the listing and keeps the cursor on the same
// entry when it is still visible.
func (s *explorerState) sortEntriesKeepFocus() {
	focus := ""
	if entry, ok := s.current(); ok {
		focus = entry.Path
	}
	s.sortEntries()
	if focus != "" {
		s.focusEntry(focus)
	}
}

// effectiveSize reports the sort size for an entry. Directories without a
// finished walk sort as zero.
func (s *explorerState) effectiveSize(entry explorer.Entry) int64 {
	if !entry.IsDir {
		return entry.Size
	}
	if size, ok := s.dirSizes[entry.Path]; ok && size.done && size.err == nil {
		return size.bytes
	}
	return 0
}

func (s *explorerState) directionLabel() string {
	if s.reverse {
		return "descending"
	}
	return "ascending"
}

func (s *explorerState) current() (explorer.Entry, bool) {
	if s.cursor < 0 || s.cursor >= len(s.entries) {
		return explorer.Entry{}, false
	}
	return s.entries[s.cursor], true
}

func (s *explorerState) move(delta int) {
	if len(s.entries) == 0 {
		return
	}
	s.cursor += delta
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= len(s.entries) {
		s.cursor = len(s.entries) - 1
	}
}

func (s *explorerState) toggleSelection() {
	entry, ok := s.current()
	if !ok {
		return
	}
	if _, exists := s.selected[entry.Path]; exists {
		delete(s.selected, entry.Path)
		return
	}
	s.selected[entry.Path] = struct{}{}
}

func (s *explorerState) focusedPath() (string, bool) {
	if entry, ok := s.current(); ok {
		return entry.Path, true
	}
	if s.cwd != "" {
		return s.cwd, true
	}
	return "", false
}

func (s *explorerState) selectedPaths() []string {
	paths := make([]string, 0, len(s.selected))
	for _, entry := range s.allEntries {
		if _, ok := s.selected[entry.Path]; ok {
			paths = append(paths, entry.Path)
		}
	}
	return paths
}

func (s *explorerState) selectAll() {
	if len(s.entries) == 0 {
		s.status = "Nothing to select."
		return
	}
	for _, entry := range s.entries {
		s.selected[entry.Path] = struct{}{}
	}
	s.status = fmt.Sprintf("Selected %d entries.", len(s.entries))
}

func (s *explorerState) clearSelection() {
	if len(s.selected) == 0 {
		s.status = "No selection to clear."
		return
	}
	count := len(s.selected)
	s.selected = make(map[string]struct{})
	s.status = fmt.Sprintf("Cleared %d selected entries.", count)
}

func (s *explorerState) applyCopy(event copyDoneEvent) {
	s.status = copyStatus(event)
	if event.err != nil {
		s.err = event.err
		return
	}
	s.err = nil
}

func (s *explorerState) deleteTargets() []deleteTarget {
	if len(s.selected) > 0 {
		targets := make([]deleteTarget, 0, len(s.selected))
		for _, entry := range s.allEntries {
			if _, ok := s.selected[entry.Path]; !ok {
				continue
			}
			targets = append(targets, s.deleteTarget(entry))
		}
		return targets
	}

	entry, ok := s.current()
	if !ok {
		return nil
	}
	return []deleteTarget{s.deleteTarget(entry)}
}

func (s *explorerState) deleteTarget(entry explorer.Entry) deleteTarget {
	target := deleteTarget{Path: entry.Path, IsDir: entry.IsDir}
	if !entry.IsDir {
		target.Size = entry.Size
		target.SizeKnown = true
		return target
	}
	if size, ok := s.dirSizes[entry.Path]; ok && size.done && size.err == nil {
		target.Size = size.bytes
		target.SizeKnown = true
	}
	return target
}

func (s *explorerState) toggleHidden() tea.Cmd {
	s.showHidden = !s.showHidden
	if err := s.load(s.cwd); err != nil {
		s.err = err
		s.status = "Cannot reload " + s.cwd + ": " + err.Error()
		return nil
	}

	status := "Hidden files are shown."
	if !s.showHidden {
		status = "Hidden files are hidden."
	}
	if s.options.SaveShowHidden != nil {
		if err := s.options.SaveShowHidden(s.showHidden); err != nil {
			status += " Could not save the config: " + err.Error()
		} else {
			status += " Saved to the config."
		}
	}
	s.status = status
	return s.requestSizes()
}

func (s *explorerState) finishDelete(event deleteDoneEvent) {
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
	kept := s.allEntries[:0]
	for _, entry := range s.allEntries {
		if _, ok := removed[entry.Path]; ok {
			continue
		}
		kept = append(kept, entry)
	}
	s.allEntries = kept
	s.applyFilter()
	if s.cursor >= len(s.entries) {
		s.cursor = maxInt(0, len(s.entries)-1)
	}

	action := "Moved"
	if event.mode == trash.ModePermanent {
		action = "Permanently deleted"
	}
	noun := "entries"
	if len(removed) == 1 {
		noun = "entry"
	}
	status := fmt.Sprintf("%s %d %s (%s).", action, len(removed), noun, deletedSizeLabel(removedBytes, sizeUnknown))
	if len(event.result.Failed) > 0 {
		status += fmt.Sprintf(" %d failed: %s", len(event.result.Failed), summarizeFailure(event.result.Failed[0]))
	}
	s.err = nil
	if event.err != nil {
		status = "Deletion stopped: " + event.err.Error()
		if len(removed) > 0 {
			status += fmt.Sprintf(" %d entries were removed.", len(removed))
		}
		s.err = event.err
	} else if len(removed) == 0 && len(event.result.Failed) > 0 {
		s.err = event.result.Failed[0]
	}
	s.status = status
}

// View implements Screen.
func (e FileExplorer) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := e.state
	fullWidth, fullHeight := width, height
	panelWidth, panelHeight, split := e.terminalSplit(fullWidth, fullHeight)
	splitWidth, splitHeight := fullWidth, fullHeight
	if split {
		if state.term.mode == terminalRight {
			splitWidth = fullWidth - panelWidth
		} else {
			splitHeight = fullHeight - panelHeight
		}
	}
	width, height = splitWidth, splitHeight

	header := fmt.Sprintf("Path: %s  Sort: %s %s  Hidden: %s",
		state.cwd, state.sort.Label(), state.directionLabel(), onOff(state.showHidden))
	if state.search.active {
		header = fmt.Sprintf("Search: %q (%s)  Root: %s",
			state.search.query, state.search.mode.Label(), state.search.root)
	} else if state.filter != "" {
		header += fmt.Sprintf("  Filter: %q", state.filter)
	}
	lines := []string{
		styles.Title.Render("Explorer"),
		styles.Muted.Render(truncatePlain(header, width)),
	}
	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	lines = append(lines, statusStyle.Render(truncatePlain(state.statusLine(), width)), renderExplorerNav(styles, width))

	listHeight := height - len(lines) - 1
	if listHeight < 1 {
		listHeight = 1
	}
	if state.search.active {
		lines = append(lines, e.renderSearchResults(styles, width, listHeight)...)
	} else if len(state.entries) == 0 {
		message := "Empty directory."
		if state.err != nil {
			message = "The directory could not be loaded."
		} else if state.filter != "" {
			message = "No entries match the filter."
		}
		lines = append(lines, styles.Muted.Render(message))
	} else {
		state.ensureVisible(listHeight)
		lines = append(lines, e.renderEntries(styles, width, listHeight)...)
	}

	lines = append(lines, styles.Muted.Render(truncatePlain(state.footerText(), width)))
	if dock := e.renderTerminalDock(styles, width); dock != "" {
		state.term.layout.dockRow = len(lines) - 1
		lines[len(lines)-1] = dock
	} else if state.term != nil {
		state.term.layout.chips = nil
	}
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	view := strings.Join(lines, "\n")
	if state.dialog != nil {
		view = overlay.Center(view, state.dialog.view(styles, width, height), width, height)
	} else if state.rename != nil {
		view = overlay.Center(view, state.rename.view(styles, width, height), width, height)
	} else if state.moveBox != nil {
		view = overlay.Center(view, state.moveBox.view(styles, width, height), width, height)
	} else if state.pasteBox != nil {
		view = overlay.Center(view, state.pasteBox.view(styles, width, height), width, height)
	} else if state.info != nil {
		view = overlay.Center(view, state.info.view(styles, width, height), width, height)
	} else if state.search.prompt != promptNone {
		view = overlay.Center(view, e.renderPrompt(styles, width), width, height)
	} else if state.analysisMenu {
		view = overlay.Center(view, e.renderAnalysisMenu(styles, width), width, height)
	}
	if state.menu != nil {
		view = e.explorerMenuView(styles, view, width, height)
	}
	switch {
	case split:
		view = e.joinTerminalSplit(styles, view, splitWidth, splitHeight, panelWidth, panelHeight)
	case state.term != nil && state.term.visible && e.terminalActiveVisible():
		view = e.renderTerminalOverlay(styles, view, fullWidth, fullHeight)
	}
	if state.term != nil && state.term.switcher {
		box := e.renderTerminalSwitcher(styles, fullWidth, fullHeight)
		view = overlay.Center(view, box, fullWidth, fullHeight)
	}
	if state.term != nil && state.term.confirmClose {
		view = overlay.Center(view, e.renderTerminalClose(styles, fullWidth, fullHeight), fullWidth, fullHeight)
	}
	return view
}

func (e FileExplorer) renderAnalysisMenu(styles theme.Styles, width int) string {
	target := e.state.analysisTarget()
	available := width - 8
	if available < 24 {
		available = 24
	}

	lines := []string{
		styles.Title.Render("Analyze directory"),
		styles.Muted.Render(truncatePlain("Target: "+target, available)),
		"",
	}
	for index, item := range analysisTargets {
		marker := "  "
		titleStyle := styles.Body
		if index == e.state.analysisCursor {
			marker = styles.Accent.Render("> ")
			titleStyle = styles.Accent
		}
		line := marker + titleStyle.Render(item.Title)
		if item.Description != "" {
			line += "  " + styles.Muted.Render(item.Description)
		}
		lines = append(lines, truncatePlain(line, available))
	}
	lines = append(lines,
		"",
		styles.Muted.Render("enter run  esc cancel"),
	)
	return styles.Popup.Render(strings.Join(lines, "\n"))
}

func (s *explorerState) statusLine() string {
	if s.status != "" {
		return s.status
	}
	return "Enter opens a directory or file; h goes to the parent."
}

func (e FileExplorer) renderEntries(styles theme.Styles, width, listHeight int) []string {
	state := e.state
	end := state.offset + listHeight
	if end > len(state.entries) {
		end = len(state.entries)
	}

	lines := make([]string, 0, listHeight)
	for index := state.offset; index < end; index++ {
		lines = append(lines, state.renderEntry(styles, width, index))
	}
	return lines
}

func (s *explorerState) renderEntry(styles theme.Styles, width, index int) string {
	entry := s.entries[index]
	focused := index == s.cursor
	_, selectedEntry := s.selected[entry.Path]

	background := lipgloss.Color("")
	if focused {
		background = styles.Palette.Selection
	} else if selectedEntry {
		background = styles.Palette.Selected
	}
	body := styles.Body
	muted := styles.Muted
	accent := styles.Accent
	success := styles.Success
	nameStyle := styles.Body
	if entry.IsDir {
		nameStyle = styles.Accent
	}
	if entry.Broken {
		nameStyle = styles.Warning
	}
	if background != "" {
		body = body.Background(background)
		muted = muted.Background(background)
		accent = accent.Background(background)
		success = success.Background(background)
		nameStyle = nameStyle.Background(background)
	}

	prefix := body.Render("  ")
	if focused {
		prefix = accent.Render("› ")
	}
	marker := body.Render("  ")
	if selectedEntry {
		marker = success.Render("▌ ")
	}

	showSize := width >= 30
	showType := width >= 48
	showTime := width >= 66
	sizeWidth := 9
	icon := ""
	iconWidth := 0
	if s.options.NerdFonts {
		icon = icons.For(entry.Name, entry.IsDir, entry.Kind) + " "
		iconWidth = lipgloss.Width(icon)
	}
	fixed := 4 + iconWidth
	if showSize {
		// One separator cell keeps the size clear of the kind tag that
		// follows the name.
		fixed += sizeWidth + 1
	}
	if showType {
		fixed += 7
	}
	if showTime {
		fixed += 17
	}
	nameWidth := width - fixed
	if nameWidth < 4 {
		nameWidth = 4
	}

	name := entry.Name
	if entry.IsDir {
		name += "/"
	}
	tag := ""
	if entry.Kind != special.None {
		tag = " " + entry.Kind.Label()
	}
	tagWidth := lipgloss.Width(tag)

	builder := strings.Builder{}
	builder.WriteString(prefix)
	builder.WriteString(marker)
	if icon != "" {
		builder.WriteString(body.Render(icon))
	}
	displayName := truncateWidth(name, maxInt(1, nameWidth-tagWidth))
	padding := maxInt(0, nameWidth-tagWidth-lipgloss.Width(displayName))
	builder.WriteString(nameStyle.Render(displayName + strings.Repeat(" ", padding)))
	if tag != "" {
		builder.WriteString(muted.Render(tag))
	}
	if showSize {
		builder.WriteString(muted.Render(" " + padLeft(s.sizeLabel(entry), sizeWidth)))
	}
	if showType {
		builder.WriteString(muted.Render(" " + padRight(explorer.TypeLabel(entry), 6)))
	}
	if showTime {
		builder.WriteString(muted.Render(" " + entry.ModTime.Format("2006-01-02 15:04")))
	}
	return builder.String()
}

// sizeLabel returns the row size. Directories show a placeholder or their
// background-computed size after the user enables sizes with z.
func (s *explorerState) sizeLabel(entry explorer.Entry) string {
	if !entry.IsDir {
		return humanBytes(entry.Size)
	}
	if !s.showSizes {
		return "-"
	}
	size, ok := s.dirSizes[entry.Path]
	if !ok || !size.done {
		return "…"
	}
	if size.err != nil {
		return "?"
	}
	return humanBytes(size.bytes)
}

// truncateWidth cuts text to width display cells and marks the cut with an
// ellipsis. Rune counts are not enough for wide characters.
func truncateWidth(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(text) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	return ansi.Truncate(text, width, "…")
}

func (s *explorerState) ensureVisible(listHeight int) {
	if s.cursor < s.offset {
		s.offset = s.cursor
	}
	if s.cursor >= s.offset+listHeight {
		s.offset = s.cursor - listHeight + 1
	}
	maxOffset := len(s.entries) - listHeight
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

func (s *explorerState) footerText() string {
	if s.deleting {
		return "Deletion in progress..."
	}
	if s.search.active {
		return fmt.Sprintf("j/k move  enter open  esc close  %d results", len(s.search.results))
	}
	hints := "j/k move  enter open  space select  C/X/P files  R rename  N folder  F file  e edit  i info  d delete  ? help"
	if len(s.selected) > 0 {
		hints += fmt.Sprintf("  selected: %d", len(s.selected))
	}
	return hints
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}

func padLeft(text string, width int) string {
	if len(text) >= width {
		return text
	}
	return strings.Repeat(" ", width-len(text)) + text
}

func padRight(text string, width int) string {
	if len(text) >= width {
		return text
	}
	return text + strings.Repeat(" ", width-len(text))
}

// openExternal hands a file to the desktop's default application.
func openExternal(path string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("cmd", "/c", "start", "", path)
	case "darwin":
		command = exec.Command("open", path)
	default:
		command = exec.Command("xdg-open", path)
	}
	return command.Start()
}

func samePath(left, right string) bool {
	return filepath.Clean(left) == filepath.Clean(right)
}
