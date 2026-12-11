package screens

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/icons"
	"github.com/MPCodeWriter21/digo-tui/internal/search"
	"github.com/MPCodeWriter21/digo-tui/internal/special"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// promptKind identifies the open text prompt.
type promptKind int

const (
	promptNone promptKind = iota
	promptFilter
	promptSearchName
	promptSearchContent
	promptJump
	promptRename
	promptNewFolder
	promptNewFile
)

// searchState holds the filter, the prompts, and the recursive search results
// of one Explorer screen.
type searchState struct {
	prompt promptKind
	input  string
	notice string

	active    bool
	running   bool
	query     string
	mode      search.Mode
	root      string
	results   []search.Match
	cursor    int
	offset    int
	run       int
	cancel    context.CancelFunc
	searchErr error
}

// searchResultEvent carries the outcome of one recursive search.
type searchResultEvent struct {
	owner   ID
	run     int
	root    string
	query   string
	mode    search.Mode
	matches []search.Match
	err     error
}

func (e FileExplorer) startPrompt(kind promptKind) (Screen, tea.Cmd) {
	state := e.state
	state.search.prompt = kind
	state.search.notice = ""
	state.search.input = ""
	if kind == promptFilter {
		state.search.input = state.filter
	}
	return e, nil
}

// handlePromptKey edits the open prompt. Printable runes, including a bracketed
// paste, append to the input.
func (e FileExplorer) handlePromptKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := e.state
	prompt := &state.search
	switch key.String() {
	case "esc":
		kind := prompt.prompt
		prompt.prompt = promptNone
		prompt.notice = ""
		prompt.input = ""
		if kind == promptFilter {
			state.filter = ""
			state.applyFilterKeepFocus()
			state.status = "Filter cleared."
		}
		return e, nil
	case "enter":
		return e.commitPrompt()
	case "backspace":
		if prompt.input != "" {
			runes := []rune(prompt.input)
			prompt.input = string(runes[:len(runes)-1])
		}
	case "ctrl+u":
		prompt.input = ""
	default:
		switch key.Type {
		case tea.KeyRunes:
			prompt.input += string(key.Runes)
		case tea.KeySpace:
			prompt.input += " "
		}
	}

	prompt.notice = ""
	if prompt.prompt == promptFilter {
		state.filter = prompt.input
		state.applyFilterKeepFocus()
	}
	return e, nil
}

func (e FileExplorer) commitPrompt() (Screen, tea.Cmd) {
	state := e.state
	prompt := &state.search
	value := strings.TrimSpace(prompt.input)

	switch prompt.prompt {
	case promptFilter:
		state.filter = prompt.input
		prompt.prompt = promptNone
		state.applyFilterKeepFocus()
		if state.filter == "" {
			state.status = "Filter cleared."
			return e, nil
		}
		state.status = fmt.Sprintf("Filtering %d of %d entries by %q.",
			len(state.entries), len(state.allEntries), state.filter)
		return e, nil
	case promptSearchName, promptSearchContent:
		if value == "" {
			prompt.notice = "Type a search term."
			return e, nil
		}
		mode := search.ByName
		if prompt.prompt == promptSearchContent {
			mode = search.ByContent
		}
		return e.startSearch(mode)
	case promptRename, promptNewFolder, promptNewFile:
		return e.commitCreateOrRename(value)
	case promptJump:
		if value == "" {
			prompt.notice = "Type a path."
			return e, nil
		}
		path, isDir, err := resolveJumpPath(state.cwd, value)
		if err != nil {
			prompt.notice = "Cannot open " + value + ": " + err.Error()
			return e, nil
		}
		prompt.prompt = promptNone
		if isDir {
			return e, state.navigate(path, "")
		}
		return e, state.navigate(filepath.Dir(path), path)
	}
	return e, nil
}

// commitCreateOrRename validates and applies the rename, new-folder, and
// new-file prompts. A failure keeps the prompt open with a notice.
func (e FileExplorer) commitCreateOrRename(value string) (Screen, tea.Cmd) {
	state := e.state
	prompt := &state.search
	if value == "" {
		prompt.notice = "Type a name."
		return e, nil
	}
	if strings.TrimSpace(value) != value || strings.ContainsAny(value, `/\`) {
		prompt.notice = "A name cannot contain path separators or edge spaces."
		return e, nil
	}
	if runtime.GOOS == "windows" && strings.ContainsAny(value, `<>:"|?*`) {
		prompt.notice = `A name cannot contain <>:"|?* on Windows.`
		return e, nil
	}
	if value == "." || value == ".." {
		prompt.notice = "Choose a different name."
		return e, nil
	}
	target := filepath.Join(state.cwd, value)
	kind := prompt.prompt
	if kind == promptRename {
		entry, ok := state.current()
		if !ok {
			prompt.prompt = promptNone
			state.status = "Nothing to rename."
			return e, nil
		}
		if samePath(entry.Path, target) {
			prompt.notice = "The name did not change."
			return e, nil
		}
		if _, err := os.Lstat(target); err == nil {
			prompt.notice = value + " already exists."
			return e, nil
		}
		if err := os.Rename(entry.Path, target); err != nil {
			prompt.notice = "Cannot rename: " + err.Error()
			return e, nil
		}
		prompt.prompt = promptNone
		prompt.input = ""
		command := state.refresh()
		state.focusEntry(target)
		state.status = "Renamed " + entry.Name + " to " + value + "."
		return e, command
	}
	if _, err := os.Lstat(target); err == nil {
		prompt.notice = value + " already exists."
		return e, nil
	}
	if kind == promptNewFolder {
		if err := os.Mkdir(target, 0o755); err != nil {
			prompt.notice = "Cannot create the folder: " + err.Error()
			return e, nil
		}
		prompt.prompt = promptNone
		prompt.input = ""
		command := state.refresh()
		state.focusEntry(target)
		state.status = "Created folder " + value + "."
		return e, command
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		prompt.notice = "Cannot create the file: " + err.Error()
		return e, nil
	}
	if err := file.Close(); err != nil {
		prompt.notice = "Cannot create the file: " + err.Error()
		return e, nil
	}
	prompt.prompt = promptNone
	prompt.input = ""
	command := state.refresh()
	state.focusEntry(target)
	state.status = "Created file " + value + "."
	return e, command
}

// startSingleRename opens the rename prompt with the focused name.
func (e FileExplorer) startSingleRename() (Screen, tea.Cmd) {
	state := e.state
	entry, ok := state.current()
	if !ok {
		state.status = "Nothing to rename."
		return e, nil
	}
	screen, command := e.startPrompt(promptRename)
	state.search.input = entry.Name
	return screen, command
}

// startSearch runs a recursive name or content search below the current
// directory. Results arrive as a searchResultEvent.
func (e FileExplorer) startSearch(mode search.Mode) (Screen, tea.Cmd) {
	state := e.state
	if state.search.cancel != nil {
		state.search.cancel()
	}
	state.search.run++
	run := state.search.run
	query := state.search.input
	root := state.cwd

	state.search.prompt = promptNone
	state.search.notice = ""
	state.search.active = true
	state.search.running = true
	state.search.query = query
	state.search.mode = mode
	state.search.root = root
	state.search.results = nil
	state.search.cursor = 0
	state.search.offset = 0
	state.search.searchErr = nil
	state.status = fmt.Sprintf("Searching %s for %q...", mode.Label(), query)

	ctx, cancel := context.WithCancel(context.Background())
	state.search.cancel = cancel
	return e, func() tea.Msg {
		matches, err := search.Run(ctx, search.Options{Root: root, Query: query, Mode: mode})
		return searchResultEvent{
			owner:   Explorer,
			run:     run,
			root:    root,
			query:   query,
			mode:    mode,
			matches: matches,
			err:     err,
		}
	}
}

func (s *explorerState) applySearchResults(event searchResultEvent) {
	s.search.running = false
	if event.err != nil {
		s.search.searchErr = event.err
		s.search.results = nil
		s.err = event.err
		s.status = "Search stopped: " + event.err.Error()
		return
	}
	s.err = nil
	s.search.searchErr = nil
	s.search.results = event.matches
	s.search.cursor = 0
	s.search.offset = 0
	s.status = fmt.Sprintf("%d matches for %q in %s.", len(event.matches), event.query, event.root)
}

// cancelSearch stops a running search and invalidates its eventual result.
func (s *explorerState) cancelSearch() {
	if s.search.cancel != nil {
		s.search.cancel()
		s.search.cancel = nil
	}
	s.search.run++
}

func (e FileExplorer) closeSearch() (Screen, tea.Cmd) {
	state := e.state
	state.cancelSearch()
	state.search.active = false
	state.search.running = false
	state.search.results = nil
	state.search.searchErr = nil
	state.err = nil
	state.status = "Search closed."
	return e, nil
}

func (e FileExplorer) handleSearchKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := e.state
	switch key.String() {
	case "esc":
		return e.closeSearch()
	case "up", "k":
		moveSearchCursor(state, -1)
	case "down", "j":
		moveSearchCursor(state, 1)
	case "home", "g":
		state.search.cursor = 0
	case "end", "G":
		if len(state.search.results) > 0 {
			state.search.cursor = len(state.search.results) - 1
		}
	case "enter":
		return e.openSearchResult()
	}
	return e, nil
}

func moveSearchCursor(state *explorerState, delta int) {
	total := len(state.search.results)
	if total == 0 {
		return
	}
	state.search.cursor += delta
	if state.search.cursor < 0 {
		state.search.cursor = 0
	}
	if state.search.cursor >= total {
		state.search.cursor = total - 1
	}
}

// openSearchResult jumps to the entry behind the focused match. A filter would
// hide the target, so it is cleared first.
func (e FileExplorer) openSearchResult() (Screen, tea.Cmd) {
	state := e.state
	if state.search.cursor < 0 || state.search.cursor >= len(state.search.results) {
		return e, nil
	}
	match := state.search.results[state.search.cursor]
	state.cancelSearch()
	state.search.active = false
	state.search.running = false
	state.search.results = nil
	state.search.searchErr = nil
	state.err = nil
	state.filter = ""

	if match.IsDir {
		return e, state.navigate(match.Path, "")
	}
	return e, state.navigate(filepath.Dir(match.Path), match.Path)
}

// resolveJumpPath turns typed input into an existing path. A leading ~ expands
// to the home directory; relative paths resolve below base.
func resolveJumpPath(base, input string) (string, bool, error) {
	path := strings.TrimSpace(input)
	if path == "" {
		return "", false, fmt.Errorf("empty path")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false, err
		}
		path = filepath.Join(home, path[1:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return path, false, err
	}
	return path, info.IsDir(), nil
}

// renderSearchResults draws the recursive result list below the status line.
func (e FileExplorer) renderSearchResults(styles theme.Styles, width, listHeight int) []string {
	state := e.state
	if state.search.running {
		return []string{styles.Muted.Render("Searching...")}
	}
	if len(state.search.results) == 0 {
		return []string{styles.Muted.Render("No matches.")}
	}

	ensureSearchVisible(state, listHeight)
	end := state.search.offset + listHeight
	if end > len(state.search.results) {
		end = len(state.search.results)
	}
	lines := make([]string, 0, listHeight)
	for index := state.search.offset; index < end; index++ {
		lines = append(lines, e.renderSearchResult(styles, width, index))
	}
	return lines
}

func ensureSearchVisible(state *explorerState, listHeight int) {
	cursor := state.search.cursor
	if cursor < state.search.offset {
		state.search.offset = cursor
	}
	if cursor >= state.search.offset+listHeight {
		state.search.offset = cursor - listHeight + 1
	}
	if state.search.offset < 0 {
		state.search.offset = 0
	}
}

func (e FileExplorer) renderSearchResult(styles theme.Styles, width, index int) string {
	state := e.state
	match := state.search.results[index]
	focused := index == state.search.cursor

	prefix := "  "
	nameStyle := styles.Body
	if focused {
		prefix = styles.Accent.Render("› ")
		nameStyle = styles.Accent
	}
	icon := ""
	if state.options.NerdFonts {
		icon = icons.For(filepath.Base(match.Path), match.IsDir, special.None) + " "
	}

	label := searchResultLabel(state.search.root, match)
	line := ""
	if match.Line > 0 {
		line = fmt.Sprintf(":%d", match.Line)
	}
	head := icon + label + line
	headWidth := lipgloss.Width(icon) + lipgloss.Width(label) + lipgloss.Width(line)

	snippet := ""
	if match.Text != "" {
		room := width - 2 - headWidth - 2
		if room >= 12 {
			snippet = "  " + truncateWidth(match.Text, room)
		}
	}
	head = truncateWidth(head, maxInt(1, width-2-lipgloss.Width(snippet)))
	return prefix + nameStyle.Render(head) + styles.Muted.Render(snippet)
}

func searchResultLabel(root string, match search.Match) string {
	label := match.Path
	if relative, err := filepath.Rel(root, match.Path); err == nil {
		label = relative
	}
	if match.IsDir {
		label += "/"
	}
	return label
}

// renderPrompt draws the text prompt as a centered popup.
func (e FileExplorer) renderPrompt(styles theme.Styles, width int) string {
	state := e.state
	prompt := &state.search

	title := "Filter this directory"
	description := "Show only entries whose name contains the text. Enter keeps the filter."
	hint := "enter apply  esc clear"
	switch prompt.prompt {
	case promptSearchName:
		title = "Search names"
		description = "Search every name below " + state.cwd + "."
		hint = "enter search  esc cancel"
	case promptSearchContent:
		title = "Search names and contents"
		description = "Search names and text below " + state.cwd + "."
		hint = "enter search  esc cancel"
	case promptJump:
		title = "Jump to path"
		description = "Type or paste a full or relative path."
		hint = "enter open  esc cancel"
	case promptRename:
		title = "Rename entry"
		description = "Type the new name for the focused entry."
		hint = "enter rename  esc cancel"
	case promptNewFolder:
		title = "New folder"
		description = "The folder is created in " + state.cwd + "."
		hint = "enter create  esc cancel"
	case promptNewFile:
		title = "New file"
		description = "An empty file is created in " + state.cwd + "."
		hint = "enter create  esc cancel"
	}

	available := width - 8
	if available < 24 {
		available = 24
	}
	lines := []string{
		styles.Title.Render(truncatePlain(title, available)),
		styles.Muted.Render(truncatePlain(description, available)),
		"",
		styles.Body.Render(truncatePlain("> "+prompt.input+"_", available)),
	}
	if prompt.notice != "" {
		lines = append(lines, "", styles.Warning.Render(truncatePlain(prompt.notice, available)))
	}
	lines = append(lines, "", styles.Muted.Render(truncatePlain(hint, available)))
	return styles.Popup.Render(strings.Join(lines, "\n"))
}
