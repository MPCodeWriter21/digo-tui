package screens

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/trash"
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

type deleteDialog struct {
	mode   trash.Mode
	paths  []string
	bytes  int64
	typed  string
	notice string
}

type deleteDoneEvent struct {
	result trash.Result
	err    error
	mode   trash.Mode
}

// duplicateTickMsg keeps the spinner and indeterminate bar moving between
// engine progress snapshots.
type duplicateTickMsg struct{}

type duplicateState struct {
	options DuplicateOptions
	events  chan tea.Msg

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

	dialog   *deleteDialog
	deleting bool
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
		events:   make(chan tea.Msg, 32),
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
	if event, ok := msg.(deleteDoneEvent); ok {
		d.state.finishDelete(event)
		return d, nil
	}
	if _, ok := msg.(duplicateTickMsg); ok {
		d.state.spinner++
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
	if state.dialog != nil {
		return d.handleDialogKey(key)
	}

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
		return d.openDeleteDialog()
	}
	return d, nil
}

func (d DuplicateFinder) openDeleteDialog() (Screen, tea.Cmd) {
	state := d.state
	paths, bytes := state.selectedFiles()
	if len(paths) == 0 {
		state.status = "Select files with space before deleting."
		return d, nil
	}
	state.dialog = &deleteDialog{
		mode:  trash.ModeTrash,
		paths: paths,
		bytes: bytes,
	}
	return d, nil
}

func (d DuplicateFinder) handleDialogKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := d.state
	dialog := state.dialog

	switch key.String() {
	case "esc", "n":
		state.dialog = nil
		state.status = "Deletion cancelled."
		return d, nil
	case "p":
		if dialog.mode == trash.ModeTrash {
			dialog.mode = trash.ModePermanent
			dialog.typed = ""
			dialog.notice = "Permanent deletion cannot be undone."
			return d, nil
		}
	case "enter":
		if dialog.mode == trash.ModeTrash || dialog.typed == "delete" {
			return d.confirmDelete()
		}
		dialog.notice = `Type "delete" exactly to confirm.`
		return d, nil
	case "y":
		if dialog.mode == trash.ModeTrash {
			return d.confirmDelete()
		}
		return d, nil
	case "backspace":
		if dialog.mode == trash.ModePermanent && dialog.typed != "" {
			runes := []rune(dialog.typed)
			dialog.typed = string(runes[:len(runes)-1])
			dialog.notice = ""
		}
		return d, nil
	}

	if dialog.mode == trash.ModePermanent && key.Type == tea.KeyRunes {
		dialog.typed += string(key.Runes)
		if len(dialog.typed) > 32 {
			dialog.typed = dialog.typed[:32]
		}
		dialog.notice = ""
	}
	return d, nil
}

func (d DuplicateFinder) confirmDelete() (Screen, tea.Cmd) {
	state := d.state
	dialog := state.dialog
	state.dialog = nil
	state.deleting = true

	paths := append([]string(nil), dialog.paths...)
	mode := dialog.mode
	state.status = fmt.Sprintf("Removing %d files...", len(paths))

	return d, func() tea.Msg {
		result, err := trash.Delete(context.Background(), paths, mode)
		return deleteDoneEvent{result: result, err: err, mode: mode}
	}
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
				case events <- duplicateTickMsg{}:
				default:
				}
			}
		}
	}()

	go func() {
		defer close(done)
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

func (s *duplicateState) selectedFiles() ([]string, int64) {
	var (
		paths []string
		bytes int64
	)
	for _, group := range s.result.Groups {
		for _, file := range group.Files {
			if _, ok := s.selected[file.Path]; ok {
				paths = append(paths, file.Path)
				bytes += file.Size
			}
		}
	}
	sort.Strings(paths)
	return paths, bytes
}

func (s *duplicateState) finishDelete(event deleteDoneEvent) {
	s.deleting = false

	removed := make(map[string]struct{}, len(event.result.Succeeded))
	var removedBytes int64
	for _, path := range event.result.Succeeded {
		removed[path] = struct{}{}
		delete(s.selected, path)
	}
	for _, group := range s.result.Groups {
		for _, file := range group.Files {
			if _, ok := removed[file.Path]; ok {
				removedBytes += file.Size
			}
		}
	}

	s.result = removeDeletedFiles(s.result, removed)
	s.result.Candidates -= int64(len(removed))
	if s.result.Candidates < 0 {
		s.result.Candidates = 0
	}
	s.result.Bytes -= removedBytes
	if s.result.Bytes < 0 {
		s.result.Bytes = 0
	}
	s.progress.Groups = len(s.result.Groups)
	s.rows = flattenGroups(s.result.Groups)
	s.offset = 0
	if s.cursor >= len(s.rows) {
		s.cursor = maxInt(0, len(s.rows)-1)
	}

	action := "Moved"
	if event.mode == trash.ModePermanent {
		action = "Permanently deleted"
	}
	noun := "files"
	if len(removed) == 1 {
		noun = "file"
	}
	status := fmt.Sprintf("%s %d %s (%s).", action, len(removed), noun, humanBytes(removedBytes))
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
	groups := make([]analyzer.DuplicateGroup, 0, len(result.Groups))
	for _, group := range result.Groups {
		files := make([]analyzer.DuplicateFile, 0, len(group.Files))
		for _, file := range group.Files {
			if _, ok := removed[file.Path]; ok {
				continue
			}
			files = append(files, file)
		}
		if len(files) < 2 {
			continue
		}
		groups = append(groups, analyzer.DuplicateGroup{
			Size:   group.Size,
			Files:  files,
			Wasted: group.Size * int64(len(files)-1),
		})
	}
	result.Groups = groups
	return result
}

func summarizeFailure(failure trash.Failure) string {
	return filepath.Base(failure.Path) + ": " + failure.Err.Error()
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
	if state.dialog != nil {
		return d.renderDeleteDialog(styles, width, height)
	}

	lines := []string{
		styles.Title.Render("Duplicate finder"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s  Strategy: %s", state.options.Root, state.options.Strategy), width)),
	}
	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	lines = append(lines, statusStyle.Render(truncatePlain(state.statusText(width), width)), "")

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

func (d DuplicateFinder) renderDeleteDialog(styles theme.Styles, width, height int) string {
	dialog := d.state.dialog
	count := len(dialog.paths)
	noun := "files"
	if count == 1 {
		noun = "file"
	}

	lines := []string{
		styles.Title.Render("Delete files"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s", d.state.options.Root), width)),
		"",
	}

	if dialog.mode == trash.ModeTrash {
		lines = append(lines,
			styles.Body.Render(truncatePlain(fmt.Sprintf("Move %d %s (%s) to the trash?", count, noun, humanBytes(dialog.bytes)), width)),
			styles.Muted.Render("You can restore them from the operating system trash."),
		)
	} else {
		lines = append(lines,
			styles.Warning.Render(truncatePlain(fmt.Sprintf("Permanently delete %d %s (%s)?", count, noun, humanBytes(dialog.bytes)), width)),
			styles.Error.Render("This cannot be undone."),
			"",
			styles.Body.Render(truncatePlain("Type delete to confirm: "+dialog.typed+"_", width)),
		)
	}

	if dialog.notice != "" {
		lines = append(lines, "", styles.Warning.Render(truncatePlain(dialog.notice, width)))
	}

	maxPaths := height - len(lines) - 3
	if maxPaths > 0 {
		lines = append(lines, "")
		for index, path := range dialog.paths {
			if index >= maxPaths {
				lines = append(lines, styles.Muted.Render(fmt.Sprintf("... and %d more", len(dialog.paths)-index)))
				break
			}
			lines = append(lines, styles.Muted.Render(truncatePlain("  "+path, width)))
		}
	}

	hints := "enter/y move to trash  p permanent delete  esc cancel"
	if dialog.mode == trash.ModePermanent {
		hints = `type "delete", enter confirm  esc cancel`
	}
	lines = append(lines, "", styles.Body.Render(truncatePlain(hints, width)))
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

func (s *duplicateState) footerText() string {
	if s.deleting {
		return "Deletion in progress..."
	}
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
