package screens

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// DuplicateOptions configure the Duplicates screen.
type DuplicateOptions struct {
	Root       string
	Strategy   analyzer.DuplicateStrategy
	SampleSize int64
	MinSize    int64
	MaxDepth   int
	Workers    int
}

type duplicateEvent struct {
	progress *analyzer.DuplicateProgress
	result   *analyzer.DuplicateResult
	err      error
}

type duplicateRow struct {
	group int
	file  int // -1 for a group header
}

type duplicateState struct {
	options DuplicateOptions
	events  chan duplicateEvent

	running  bool
	cancel   context.CancelFunc
	progress analyzer.DuplicateProgress
	result   analyzer.DuplicateResult
	err      error
	status   string

	rows     []duplicateRow
	cursor   int
	offset   int
	selected map[string]struct{}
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
	return DuplicateFinder{state: &duplicateState{
		options:  options,
		events:   make(chan duplicateEvent, 32),
		selected: make(map[string]struct{}),
	}}
}

// Init implements Screen.
func (d DuplicateFinder) Init() tea.Cmd { return nil }

// Update implements Screen.
func (d DuplicateFinder) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if event, ok := msg.(duplicateEvent); ok {
		d.state.apply(event)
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

	switch key.String() {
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
	case "d", "delete":
		state.status = "Deletion is disabled until the trash backend lands (Task 20261210-074210)."
		return d, nil
	}
	return d, nil
}

func (d DuplicateFinder) startScan() tea.Cmd {
	state := d.state
	if strings.TrimSpace(state.options.Root) == "" {
		state.status = "No start path. Restart digo inside a directory."
		return nil
	}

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
	state.status = "Starting scan..."

	options := state.options
	events := state.events
	go func() {
		result, err := analyzer.FindDuplicates(ctx, analyzer.DuplicateOptions{
			Root:       options.Root,
			Strategy:   options.Strategy,
			SampleSize: options.SampleSize,
			MinSize:    options.MinSize,
			MaxDepth:   options.MaxDepth,
			Workers:    options.Workers,
			Progress: func(progress analyzer.DuplicateProgress) {
				snapshot := progress
				select {
				case events <- duplicateEvent{progress: &snapshot}:
				default:
				}
			},
		})
		events <- duplicateEvent{result: &result, err: err}
	}()

	return waitForDuplicateEvent(events)
}

func waitForDuplicateEvent(events <-chan duplicateEvent) tea.Cmd {
	return func() tea.Msg {
		return <-events
	}
}

func (s *duplicateState) apply(event duplicateEvent) {
	if event.progress != nil {
		s.progress = *event.progress
		s.status = formatDuplicateProgress(s.progress)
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
		Groups:     len(s.result.Groups),
		Bytes:      s.result.Bytes,
		Errors:     len(s.result.Errors),
	}
	s.rows = flattenGroups(s.result.Groups)
	if s.cursor >= len(s.rows) {
		s.cursor = maxInt(0, len(s.rows)-1)
	}
	s.status = formatDuplicateResult(s.result, s.err)
}

func (s *duplicateState) move(delta int) {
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

func (s *duplicateState) toggleSelection() {
	if len(s.rows) == 0 || s.cursor < 0 || s.cursor >= len(s.rows) {
		return
	}
	row := s.rows[s.cursor]
	group := s.result.Groups[row.group]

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

func flattenGroups(groups []analyzer.DuplicateGroup) []duplicateRow {
	rows := make([]duplicateRow, 0)
	for groupIndex, group := range groups {
		rows = append(rows, duplicateRow{group: groupIndex, file: -1})
		for fileIndex := range group.Files {
			rows = append(rows, duplicateRow{group: groupIndex, file: fileIndex})
		}
	}
	return rows
}

// View implements Screen.
func (d DuplicateFinder) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := d.state

	lines := []string{
		styles.Title.Render("Duplicate finder"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s  Strategy: %s", state.options.Root, state.options.Strategy), width)),
	}
	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	lines = append(lines, statusStyle.Render(truncatePlain(state.statusLine(), width)), "")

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
	return strings.Join(lines, "\n")
}

func (d DuplicateFinder) emptyLines(styles theme.Styles, width int) []string {
	if d.state.running {
		return []string{styles.Muted.Render("Scanning the selected path...")}
	}
	if d.state.err != nil {
		return []string{styles.Error.Render(truncatePlain("Scan failed: "+d.state.err.Error(), width))}
	}
	return []string{
		styles.Body.Render("Press enter or s to scan for duplicates."),
		styles.Muted.Render("Symlinks and hard-link aliases are skipped. Empty files are excluded by default."),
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
	group := s.result.Groups[row.group]
	prefix := "  "
	if cursor {
		prefix = styles.Accent.Render(">") + " "
	}

	if row.file < 0 {
		header := fmt.Sprintf("%d files  %s each  %s wasted", len(group.Files), humanBytes(group.Size), humanBytes(group.Wasted))
		return prefix + styles.Accent.Render(truncatePlain(header, width-2))
	}

	file := group.Files[row.file]
	marker := "[ ] "
	if _, ok := s.selected[file.Path]; ok {
		marker = styles.Success.Render("[x] ")
	}
	available := width - 6
	if available < 4 {
		available = 4
	}
	return prefix + marker + styles.Body.Render(truncatePlain(file.RelPath, available))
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

func (s *duplicateState) statusLine() string {
	if s.status != "" {
		return s.status
	}
	return "Ready."
}

func (s *duplicateState) footerText() string {
	selected, bytes := s.selectionTotals()
	hints := "enter/s scan  c cancel  j/k move  space select  d delete"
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
	for _, group := range s.result.Groups {
		for _, file := range group.Files {
			if _, ok := s.selected[file.Path]; ok {
				count++
				bytes += file.Size
			}
		}
	}
	return count, bytes
}

func formatDuplicateProgress(progress analyzer.DuplicateProgress) string {
	switch progress.Phase {
	case analyzer.DuplicateScanning:
		return fmt.Sprintf("Scanning: %d entries, %s seen, %d errors", progress.Scanned, humanBytes(progress.Bytes), progress.Errors)
	case analyzer.DuplicateComparing:
		return fmt.Sprintf("Comparing: %d/%d files, %d errors", progress.Processed, progress.Candidates, progress.Errors)
	default:
		return "Scanning..."
	}
}

func formatDuplicateResult(result analyzer.DuplicateResult, err error) string {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "Scan cancelled. Partial results are shown."
		}
		return "Scan failed: " + err.Error()
	}
	if len(result.Groups) == 0 {
		return fmt.Sprintf("No duplicates found in %d files (%s scanned).", result.Candidates, humanBytes(result.Bytes))
	}
	groupWord := "groups"
	if len(result.Groups) == 1 {
		groupWord = "group"
	}
	status := fmt.Sprintf("%d %s, %d files, %s wasted. Delete stays disabled until the trash backend lands.",
		len(result.Groups), groupWord, result.Candidates, humanBytes(result.Wasted()))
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
