package screens

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/filters"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// StatsOptions configure the file-type statistics screen.
type StatsOptions struct {
	Root     string
	MaxDepth int
	Workers  int
	Filters  filters.Set
	// Tree selects a whole-tree scan. False limits the scan to the files
	// directly inside Root.
	Tree bool
	Keys keymap.Map
}

type statsEvent struct {
	run      int
	progress *analyzer.Progress
	result   *analyzer.TypeStatistics
	err      error
}

// statsTickMsg keeps the spinner moving between engine progress snapshots.
type statsTickMsg struct {
	run int
}

type statsState struct {
	options StatsOptions
	events  chan tea.Msg

	run      int
	running  bool
	spinner  int
	cancel   context.CancelFunc
	progress analyzer.Progress
	result   analyzer.TypeStatistics
	err      error
	status   string

	byCount bool
	cursor  int
	offset  int
}

// StatsScreen shows file-type breakdowns by count and size.
type StatsScreen struct {
	state *statsState
}

// NewStats builds the statistics screen.
func NewStats(options StatsOptions) Screen {
	return StatsScreen{state: &statsState{
		options: options,
		events:  make(chan tea.Msg, 32),
	}}
}

// Init implements Screen.
func (s StatsScreen) Init() tea.Cmd { return nil }

// Bindings implements HelpProvider.
func (s StatsScreen) Bindings() []HelpBinding {
	keys := s.state.options.Keys
	return []HelpBinding{
		{Keys: HelpKeys(keys, "stats", "scan"), Description: "scan file types"},
		{Keys: HelpKeys(keys, "stats", "cancel"), Description: "cancel scan"},
		{Keys: HelpKeys(keys, "stats", "toggle_tree"), Description: "toggle tree / directory"},
		{Keys: HelpKeys(keys, "stats", "sort_by"), Description: "sort by size / count"},
		{Keys: HelpKeys(keys, "stats", "move_down", "move_up"), Description: "move down / up"},
		{Keys: HelpKeys(keys, "stats", "first", "last"), Description: "first / last"},
	}
}

// Analyze sets the scan root and starts a fresh scan. It replaces a running
// scan, so the Explorer can redirect the tab at any time.
func (s StatsScreen) Analyze(root string) (Screen, tea.Cmd) {
	s.state.options.Root = root
	return s, s.startScan()
}

// CapturesTextInput reports whether the screen is reading raw text.
func (s StatsScreen) CapturesTextInput() bool { return false }

// Update implements Screen.
func (s StatsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if event, ok := msg.(statsEvent); ok {
		if event.run != s.state.run {
			if s.state.running {
				return s, waitForStatsEvent(s.state.events)
			}
			return s, nil
		}
		s.state.apply(event)
		if s.state.running {
			return s, waitForStatsEvent(s.state.events)
		}
		return s, nil
	}
	if tick, ok := msg.(statsTickMsg); ok {
		if tick.run == s.state.run {
			s.state.spinner++
		}
		if s.state.running {
			return s, waitForStatsEvent(s.state.events)
		}
		return s, nil
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	return s.handleKey(key)
}

func (s StatsScreen) handleKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := s.state
	switch state.options.Keys.Resolve("stats", key.String()) {
	case "enter", "s":
		if state.running {
			state.status = "A scan is already running. Press c to cancel it."
			return s, nil
		}
		return s, s.startScan()
	case "c":
		if !state.running || state.cancel == nil {
			state.status = "No scan is running."
			return s, nil
		}
		state.cancel()
		state.status = "Cancelling the scan..."
	case "t":
		state.options.Tree = !state.options.Tree
		return s, s.startScan()
	case "b":
		state.byCount = !state.byCount
		if state.byCount {
			state.status = "Sorted by file count."
		} else {
			state.status = "Sorted by total size."
		}
		state.sortTypes()
		state.cursor = 0
		state.offset = 0
	case "up", "k":
		state.move(-1)
	case "down", "j":
		state.move(1)
	case "home", "g":
		state.cursor = 0
	case "end", "G":
		if len(state.result.Types) > 0 {
			state.cursor = len(state.result.Types) - 1
		}
	}
	return s, nil
}

func (s *statsState) move(delta int) {
	if len(s.result.Types) == 0 {
		return
	}
	s.cursor += delta
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= len(s.result.Types) {
		s.cursor = len(s.result.Types) - 1
	}
}

func (s StatsScreen) startScan() tea.Cmd {
	state := s.state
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
	state.result = analyzer.TypeStatistics{}
	state.cursor = 0
	state.offset = 0
	state.progress = analyzer.Progress{}
	state.status = ""

	options := state.options
	depth := options.MaxDepth
	if !options.Tree {
		depth = 1
	}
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
				case events <- statsTickMsg{run: run}:
				default:
				}
			}
		}
	}()

	go func() {
		defer close(done)
		result, err := analyzer.AnalyzeTypes(ctx, analyzer.Options{
			Root:     options.Root,
			MaxDepth: depth,
			Workers:  options.Workers,
			Filters:  options.Filters,
			Progress: func(progress analyzer.Progress) {
				snapshot := progress
				select {
				case events <- statsEvent{run: run, progress: &snapshot}:
				default:
				}
			},
		})
		events <- statsEvent{run: run, result: &result, err: err}
	}()

	return waitForStatsEvent(events)
}

func waitForStatsEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-events
	}
}

func (s *statsState) apply(event statsEvent) {
	if event.progress != nil {
		s.progress = *event.progress
		return
	}
	if event.result == nil {
		return
	}
	s.running = false
	s.cancel = nil
	s.result = *event.result
	s.err = event.err
	s.sortTypes()
	if s.cursor >= len(s.result.Types) {
		s.cursor = maxInt(0, len(s.result.Types)-1)
	}
	switch {
	case event.err == nil:
		s.status = fmt.Sprintf("%d %s, %d %s, %s total.",
			len(s.result.Types), plural(len(s.result.Types), "type", "types"),
			s.result.TotalFiles, plural(int(s.result.TotalFiles), "file", "files"),
			humanBytes(s.result.TotalBytes))
	case errors.Is(event.err, context.Canceled):
		s.status = "Scan cancelled. Partial statistics are shown."
	default:
		s.status = "Scan failed: " + event.err.Error()
	}
}

func (s *statsState) sortTypes() {
	if !s.byCount {
		return
	}
	sort.SliceStable(s.result.Types, func(i, j int) bool {
		if s.result.Types[i].Count != s.result.Types[j].Count {
			return s.result.Types[i].Count > s.result.Types[j].Count
		}
		if s.result.Types[i].Bytes != s.result.Types[j].Bytes {
			return s.result.Types[i].Bytes > s.result.Types[j].Bytes
		}
		return s.result.Types[i].Extension < s.result.Types[j].Extension
	})
}

// View implements Screen.
func (s StatsScreen) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := s.state

	scope := "whole tree"
	if !state.options.Tree {
		scope = "this directory"
	}
	depth := "unlimited"
	if !state.options.Tree {
		depth = "1"
	} else if state.options.MaxDepth > 0 {
		depth = fmt.Sprintf("%d", state.options.MaxDepth)
	}

	lines := []string{
		styles.Title.Render("Statistics"),
		styles.Muted.Render(truncatePlain(fmt.Sprintf("Path: %s  Scope: %s  Depth: %s  Order: %s",
			state.options.Root, scope, depth, orderLabel(state.byCount)), width)),
	}

	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	bar, _ := renderActionBar(styles, statsActions, width)
	lines = append(lines, statusStyle.Render(truncatePlain(state.statusText(), width)), bar)

	if len(state.result.Types) == 0 {
		lines = append(lines, s.emptyLines(styles, width)...)
	} else {
		lines = append(lines, s.renderTable(styles, width, height-len(lines)-1)...)
	}

	lines = append(lines, styles.Muted.Render(truncatePlain(
		"enter/s scan  c cancel  t tree/dir  b order  j/k move", width)))
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	return strings.Join(lines, "\n")
}

// statsActions are the clickable chips above the type table.
var statsActions = []Action{
	{ID: "scan", Label: "[scan]"},
	{ID: "cancel", Label: "[cancel]"},
	{ID: "tree", Label: "[tree/dir]"},
	{ID: "order", Label: "[order]"},
}

// runAction runs one clickable chip.
func (s StatsScreen) runAction(id string) (Screen, tea.Cmd) {
	state := s.state
	switch id {
	case "scan":
		if state.running {
			state.status = "A scan is already running. Press c to cancel it."
			return s, nil
		}
		return s, s.startScan()
	case "cancel":
		if !state.running || state.cancel == nil {
			state.status = "No scan is running."
			return s, nil
		}
		state.cancel()
		state.status = "Cancelling the scan..."
	case "tree":
		state.options.Tree = !state.options.Tree
		return s, s.startScan()
	case "order":
		state.byCount = !state.byCount
		if state.byCount {
			state.status = "Sorted by file count."
		} else {
			state.status = "Sorted by total size."
		}
		state.sortTypes()
		state.cursor = 0
		state.offset = 0
	}
	return s, nil
}

func orderLabel(byCount bool) string {
	if byCount {
		return "count"
	}
	return "size"
}

func (s *statsState) statusText() string {
	if s.running {
		frame := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[s.spinner%10]
		return fmt.Sprintf("%s Scanning %s entries · %s seen",
			frame, formatCount(s.progress.Entries), humanBytes(s.progress.Bytes))
	}
	return s.status
}

func (s StatsScreen) emptyLines(styles theme.Styles, width int) []string {
	state := s.state
	if state.running {
		return []string{styles.Muted.Render("Scanning...")}
	}
	if state.err != nil {
		return []string{styles.Error.Render(truncatePlain("Scan failed: "+state.err.Error(), width))}
	}
	return []string{
		styles.Body.Render("Press enter or s to group files by extension."),
		styles.Muted.Render(truncatePlain(
			"The scan counts files and bytes per extension. Use t for the current directory only.", width)),
	}
}

func (s StatsScreen) renderTable(styles theme.Styles, width, height int) []string {
	state := s.state
	if height < 4 {
		height = 4
	}
	labelWidth := clampLabelWidth(width)
	countWidth := 7
	sizeWidth := 10
	percentWidth := 6

	header := fmt.Sprintf("%-*s %*s %*s %*s %*s",
		labelWidth, "TYPE",
		countWidth, "COUNT",
		percentWidth, "CNT%",
		sizeWidth, "SIZE",
		percentWidth, "SIZE%")
	barRoom := width - len([]rune(header)) - 2
	if barRoom >= 8 {
		header += "  BAR"
	}

	lines := []string{styles.Muted.Render(truncatePlain(header, width))}

	available := height - len(lines) - 1
	if available < 1 {
		available = 1
	}
	state.ensureVisible(available)

	end := state.offset + available
	if end > len(state.result.Types) {
		end = len(state.result.Types)
	}
	for index := state.offset; index < end; index++ {
		stat := state.result.Types[index]
		prefix := "  "
		nameStyle := styles.Body
		if index == state.cursor {
			prefix = styles.Accent.Render("› ")
			nameStyle = styles.Accent
		}
		line := fmt.Sprintf("%-*s %*s %5.1f%% %*s %5.1f%%",
			labelWidth, truncatePlain(stat.Extension, labelWidth),
			countWidth, formatCount(stat.Count),
			stat.CountPercent,
			sizeWidth, humanBytes(stat.Bytes),
			stat.SizePercent)
		if barRoom >= 8 {
			line += "  " + styles.Success.Render(statBar(stat.SizePercent, barRoom))
		}
		lines = append(lines, prefix+nameStyle.Render(line))
	}
	return lines
}

func clampLabelWidth(width int) int {
	labelWidth := width / 6
	if labelWidth < 8 {
		labelWidth = 8
	}
	if labelWidth > 16 {
		labelWidth = 16
	}
	return labelWidth
}

func (s *statsState) ensureVisible(height int) {
	if s.cursor < s.offset {
		s.offset = s.cursor
	}
	if s.cursor >= s.offset+height {
		s.offset = s.cursor - height + 1
	}
	if s.offset < 0 {
		s.offset = 0
	}
}

// statBar draws a filled bar for a percentage. The filled and empty cells
// never exceed the requested width.
func statBar(percent float64, width int) string {
	if width < 1 {
		return ""
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := int(percent*float64(width)/100 + 0.5)
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}
