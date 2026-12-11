package screens

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/filters"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// OverviewOptions configure the full directory overview.
type OverviewOptions struct {
	Root     string
	MaxDepth int
	Workers  int
	Filters  filters.Set
	TopN     int

	Rules                     analyzer.DuplicateRules
	Strategy                  analyzer.DuplicateStrategy
	SampleSize                int64
	MinSize                   int64
	FuzzyThreshold            float64
	MediaTokens               []string
	MediaRequireSameExtension bool

	UseBuiltinTempPatterns bool
	TempPatterns           []string

	Keys keymap.Map
}

type overviewEvent struct {
	run      int
	progress *analyzer.OverviewProgress
	result   *analyzer.OverviewResult
	err      error
}

// overviewTickMsg keeps the spinner moving between engine progress snapshots.
type overviewTickMsg struct {
	run int
}

type overviewAction uint8

const (
	overviewNone overviewAction = iota
	overviewDuplicates
	overviewTemp
	overviewStats
	overviewInfo
)

type overviewLine struct {
	text   string
	kind   overviewLineKind
	action overviewAction
	path   string
}

type overviewLineKind uint8

const (
	overviewBody overviewLineKind = iota
	overviewHeader
	overviewMuted
	overviewError
)

type overviewState struct {
	options OverviewOptions
	events  chan tea.Msg

	run      int
	running  bool
	spinner  int
	cancel   context.CancelFunc
	progress analyzer.OverviewProgress
	result   analyzer.OverviewResult
	hasData  bool
	err      error
	status   string

	lines  []overviewLine
	cursor int
	offset int
	info   *infoPanel
}

// OverviewScreen runs every analyzer and reports one directory summary.
type OverviewScreen struct {
	state *overviewState
}

// NewOverview builds the overview screen.
func NewOverview(options OverviewOptions) Screen {
	return OverviewScreen{state: &overviewState{
		options: options,
		events:  make(chan tea.Msg, 32),
	}}
}

// Init implements Screen.
func (s OverviewScreen) Init() tea.Cmd { return nil }

// Bindings implements HelpProvider.
func (s OverviewScreen) Bindings() []HelpBinding {
	keys := s.state.options.Keys
	return []HelpBinding{
		{Keys: HelpKeys(keys, "overview", "scan"), Description: "run full analysis"},
		{Keys: HelpKeys(keys, "overview", "cancel"), Description: "cancel scan"},
		{Keys: HelpKeys(keys, "overview", "refresh"), Description: "rerun the analysis"},
		{Keys: HelpKeys(keys, "overview", "activate"), Description: "open section or file info"},
		{Keys: HelpKeys(keys, "overview", "move_down", "move_up"), Description: "move down / up"},
		{Keys: HelpKeys(keys, "overview", "first", "last"), Description: "first / last"},
	}
}

// Analyze sets the scan root and starts a fresh overview.
func (s OverviewScreen) Analyze(root string) (Screen, tea.Cmd) {
	s.state.options.Root = root
	return s, s.startScan()
}

// CapturesTextInput reports whether the screen reads raw text.
func (s OverviewScreen) CapturesTextInput() bool { return false }

// Update implements Screen.
func (s OverviewScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	state := s.state
	if event, ok := msg.(overviewEvent); ok {
		if event.run != state.run {
			if state.running {
				return s, waitForOverviewEvent(state.events)
			}
			return s, nil
		}
		state.apply(event)
		if state.running {
			return s, waitForOverviewEvent(state.events)
		}
		return s, nil
	}
	if tick, ok := msg.(overviewTickMsg); ok {
		if tick.run == state.run {
			state.spinner++
		}
		if state.running {
			return s, waitForOverviewEvent(state.events)
		}
		return s, nil
	}
	if event, ok := msg.(infoProbeEvent); ok {
		if event.owner == Overview && state.info != nil {
			state.info.applyProbe(event)
		}
		return s, nil
	}
	if event, ok := msg.(infoHashEvent); ok {
		if event.owner == Overview && state.info != nil {
			state.info.applyHash(event)
		}
		return s, nil
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	return s.handleKey(key)
}

func (s OverviewScreen) handleKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := s.state
	if state.info != nil {
		switch key.String() {
		case "esc", "i":
			state.info = nil
		case "h":
			command, ok := state.info.startHash()
			if !ok {
				return s, nil
			}
			return s, command
		}
		return s, nil
	}
	switch state.options.Keys.Resolve("overview", key.String()) {
	case "enter":
		if state.running {
			state.status = "An analysis is already running. Press c to cancel it."
			return s, nil
		}
		if !state.hasData {
			return s, s.startScan()
		}
		return s, s.activate()
	case "s":
		if state.running {
			state.status = "An analysis is already running. Press c to cancel it."
			return s, nil
		}
		return s, s.startScan()
	case "r":
		if state.running {
			state.status = "An analysis is already running. Press c to cancel it."
			return s, nil
		}
		return s, s.startScan()
	case "c":
		if !state.running || state.cancel == nil {
			state.status = "No analysis is running."
			return s, nil
		}
		state.cancel()
		state.status = "Cancelling the analysis..."
	case "up", "k":
		state.move(-1)
	case "down", "j":
		state.move(1)
	case "home", "g":
		state.cursor = 0
	case "end", "G":
		state.cursor = maxInt(0, len(state.lines)-1)
	}
	return s, nil
}

// overviewActions are the clickable chips above the report.
var overviewActions = []Action{
	{ID: "scan", Label: "[scan]"},
	{ID: "cancel", Label: "[cancel]"},
}

// runAction runs one clickable chip.
func (s OverviewScreen) runAction(id string) (Screen, tea.Cmd) {
	state := s.state
	switch id {
	case "scan":
		if state.running {
			state.status = "An analysis is already running. Press c to cancel it."
			return s, nil
		}
		return s, s.startScan()
	case "cancel":
		if !state.running || state.cancel == nil {
			state.status = "No analysis is running."
			return s, nil
		}
		state.cancel()
		state.status = "Cancelling the analysis..."
	}
	return s, nil
}

// activate follows the cursor's section link.
func (s OverviewScreen) activate() tea.Cmd {
	state := s.state
	if state.cursor < 0 || state.cursor >= len(state.lines) {
		return nil
	}
	line := state.lines[state.cursor]
	switch line.action {
	case overviewDuplicates:
		return analysisRequestCommand(Duplicates, state.options.Root)
	case overviewTemp:
		return analysisRequestCommand(Temp, state.options.Root)
	case overviewStats:
		return analysisRequestCommand(Stats, state.options.Root)
	case overviewInfo:
		panel, command := newInfoPanel(Overview, line.path)
		state.info = panel
		return command
	}
	return nil
}

func analysisRequestCommand(target ID, root string) tea.Cmd {
	return func() tea.Msg {
		return AnalysisRequest{Target: target, Root: root}
	}
}

func (s *overviewState) move(delta int) {
	if len(s.lines) == 0 {
		return
	}
	s.cursor += delta
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= len(s.lines) {
		s.cursor = len(s.lines) - 1
	}
}

func (s OverviewScreen) startScan() tea.Cmd {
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
	state.result = analyzer.OverviewResult{}
	state.hasData = false
	state.lines = nil
	state.cursor = 0
	state.offset = 0
	state.progress = analyzer.OverviewProgress{}
	state.status = "Running the full analysis..."
	state.info = nil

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
				case events <- overviewTickMsg{run: run}:
				default:
				}
			}
		}
	}()

	go func() {
		defer close(done)
		result, err := analyzer.AnalyzeOverview(ctx, analyzer.OverviewOptions{
			Root:                      options.Root,
			MaxDepth:                  options.MaxDepth,
			Workers:                   options.Workers,
			Filters:                   options.Filters,
			TopN:                      options.TopN,
			Rules:                     options.Rules,
			Strategy:                  options.Strategy,
			SampleSize:                options.SampleSize,
			MinSize:                   options.MinSize,
			FuzzyThreshold:            options.FuzzyThreshold,
			MediaTokens:               options.MediaTokens,
			MediaRequireSameExtension: options.MediaRequireSameExtension,
			UseBuiltinTempPatterns:    options.UseBuiltinTempPatterns,
			TempPatterns:              options.TempPatterns,
			Progress: func(progress analyzer.OverviewProgress) {
				snapshot := progress
				select {
				case events <- overviewEvent{run: run, progress: &snapshot}:
				default:
				}
			},
		})
		events <- overviewEvent{run: run, result: &result, err: err}
	}()

	return waitForOverviewEvent(events)
}

func waitForOverviewEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-events
	}
}

func (s *overviewState) apply(event overviewEvent) {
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
	s.hasData = true
	s.err = event.err
	s.buildLines()
	s.cursor = 0
	s.offset = 0
	switch {
	case event.err == nil:
		s.status = fmt.Sprintf("Analysis finished in %s: %d %s, %d %s, %s total.",
			event.result.Duration.Round(time.Millisecond),
			event.result.Files, plural(int(event.result.Files), "file", "files"),
			event.result.Directories, plural(int(event.result.Directories), "directory", "directories"),
			humanBytes(event.result.Bytes))
	case errors.Is(event.err, context.Canceled):
		s.status = "Analysis cancelled. Partial results are shown."
	default:
		s.status = "Analysis failed: " + event.err.Error()
	}
}

func (s *overviewState) buildLines() {
	result := s.result
	lines := make([]overviewLine, 0, 32)
	header := func(text string, action overviewAction) {
		lines = append(lines, overviewLine{text: text, kind: overviewHeader, action: action})
	}
	body := func(text string, action overviewAction) {
		lines = append(lines, overviewLine{text: text, kind: overviewBody, action: action})
	}
	muted := func(text string, action overviewAction) {
		lines = append(lines, overviewLine{text: text, kind: overviewMuted, action: action})
	}
	errLine := func(text string) {
		lines = append(lines, overviewLine{text: text, kind: overviewError})
	}

	body(fmt.Sprintf("Totals: %d files · %d directories · %s · %s",
		result.Files, result.Directories, humanBytes(result.Bytes),
		result.Duration.Round(time.Millisecond)), overviewNone)
	body(fmt.Sprintf("Scan errors: %d", len(result.Errors)), overviewNone)
	lines = append(lines, overviewLine{})

	header("File types · enter opens Statistics", overviewStats)
	if len(result.Types) == 0 {
		muted("  none", overviewNone)
	}
	for _, stat := range result.Types {
		body(fmt.Sprintf("  %-12s %8d  %7.1f%%  %10s  %6.1f%%",
			truncatePlain(stat.Extension, 12), stat.Count, stat.CountPercent,
			humanBytes(stat.Bytes), stat.SizePercent), overviewStats)
	}
	if result.TypeTotal > len(result.Types) {
		muted(fmt.Sprintf("  … and %d more", result.TypeTotal-len(result.Types)), overviewNone)
	}
	lines = append(lines, overviewLine{})

	header("Largest files · enter opens file info", overviewNone)
	if len(result.Largest) == 0 {
		muted("  none", overviewNone)
	}
	for _, file := range result.Largest {
		body(fmt.Sprintf("  %10s  %s  %s", humanBytes(file.Size),
			file.ModTime.Format("2006-01-02 15:04"), file.Path), overviewInfo)
		lines[len(lines)-1].path = file.Path
	}
	lines = append(lines, overviewLine{})

	dup := result.Duplicates
	header("Duplicates · enter opens the duplicate finder", overviewDuplicates)
	body(fmt.Sprintf("  %d %s · %d files · %s wasted · strategy %s",
		dup.Groups, plural(dup.Groups, "group", "groups"), dup.Files,
		humanBytes(dup.Wasted), dup.Strategy), overviewDuplicates)
	lines = append(lines, overviewLine{})

	temp := result.Temp
	header("Temp and useless files · enter opens the temp finder", overviewTemp)
	body(fmt.Sprintf("  %d %s · %s · %d pattern · %d empty file · %d empty dir · %d broken link",
		temp.Items, plural(int(temp.Items), "item", "items"), humanBytes(temp.Bytes),
		temp.Patterns, temp.Empty, temp.Dirs, temp.Broken), overviewTemp)
	lines = append(lines, overviewLine{})

	header("Special directories · enter opens file info", overviewNone)
	if len(result.Specials) == 0 {
		muted("  none", overviewNone)
	}
	for _, item := range result.Specials {
		body(fmt.Sprintf("  %-12s %10s  %s", item.Kind.Label(), humanBytes(item.Bytes), item.Path), overviewInfo)
		lines[len(lines)-1].path = item.Path
	}
	if result.SpecialTotal > len(result.Specials) {
		muted(fmt.Sprintf("  … and %d more", result.SpecialTotal-len(result.Specials)), overviewNone)
	}
	lines = append(lines, overviewLine{})

	header(fmt.Sprintf("Errors (%d)", len(result.Errors)), overviewNone)
	if len(result.Errors) == 0 {
		muted("  none", overviewNone)
	}
	const maxErrors = 25
	for index, problem := range result.Errors {
		if index == maxErrors {
			errLine(fmt.Sprintf("  … and %d more", len(result.Errors)-maxErrors))
			break
		}
		errLine("  " + problem.Path + ": " + problem.Err.Error())
	}
	s.lines = lines
}

// View implements Screen.
func (s OverviewScreen) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := s.state

	top := []string{
		styles.Title.Render("Overview"),
		styles.Muted.Render(truncatePlain("Path: "+state.options.Root, width)),
	}
	total := state.options.TopN
	if total <= 0 {
		total = 10
	}

	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	top = append(top, statusStyle.Render(truncatePlain(state.statusText(), width)))
	bar, _ := renderActionBar(styles, overviewActions, width)
	top = append(top, bar)
	if state.running {
		top = append(top, styles.Muted.Render(truncatePlain(state.progressText(), width)))
	}

	footer := styles.Muted.Render(truncatePlain(
		"enter/s scan or open  r rescan  c cancel  j/k move  ? help", width))
	bodyHeight := height - len(top) - 1
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	lines := state.lines
	if !state.hasData {
		lines = s.emptyLines(total)
	}
	if state.cursor < state.offset {
		state.offset = state.cursor
	}
	if state.cursor >= state.offset+bodyHeight {
		state.offset = state.cursor - bodyHeight + 1
	}
	if state.offset < 0 {
		state.offset = 0
	}
	end := state.offset + bodyHeight
	if end > len(lines) {
		end = len(lines)
	}

	rendered := make([]string, 0, len(top)+bodyHeight+1)
	rendered = append(rendered, top...)
	for index := state.offset; index < end; index++ {
		line := lines[index]
		text := truncatePlain(line.text, width)
		if index == state.cursor && len(lines) > 0 {
			rendered = append(rendered, styles.RowCursor.Render(text))
			continue
		}
		switch line.kind {
		case overviewHeader:
			rendered = append(rendered, styles.Accent.Bold(true).Render(text))
		case overviewMuted:
			rendered = append(rendered, styles.Muted.Render(text))
		case overviewError:
			rendered = append(rendered, styles.Error.Render(text))
		default:
			rendered = append(rendered, styles.Body.Render(text))
		}
	}
	rendered = append(rendered, footer)
	if len(rendered) > height {
		rendered = rendered[:maxInt(1, height)]
	}
	view := strings.Join(rendered, "\n")
	if state.info != nil {
		view = overlay.Center(view, state.info.view(styles, width, height), width, height)
	}
	return view
}

func (s OverviewScreen) emptyLines(topN int) []overviewLine {
	return []overviewLine{
		{text: "Run every analyzer once and see what the directory contains:", kind: overviewBody},
		{text: fmt.Sprintf("  file and directory totals, the top %d file types and files,", topN), kind: overviewMuted},
		{text: "  duplicate waste, temp files, empty entries, special directories, errors.", kind: overviewMuted},
		{},
		{text: "Press enter or s to start. The report stays until r reruns it.", kind: overviewBody},
	}
}

func (s *overviewState) statusText() string {
	if s.running {
		frame := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[s.spinner%10]
		return frame + " " + phaseLabel(s.progress.Phase)
	}
	if s.status != "" {
		return s.status
	}
	return "Press enter or s to run the full analysis."
}

func (s *overviewState) progressText() string {
	progress := s.progress
	return fmt.Sprintf("%d/%d stages · %d files · %d dirs · %s · %d errors · %s",
		progress.Completed, progress.Total, progress.Files, progress.Directories,
		humanBytes(progress.Bytes), progress.Errors,
		truncatePlain(progress.CurrentPath, 60))
}

func phaseLabel(phase string) string {
	switch phase {
	case "files":
		return "Scanning files..."
	case "duplicates":
		return "Comparing duplicate candidates..."
	case "temp":
		return "Finding temp and useless files..."
	case "special":
		return "Sizing special directories..."
	case "done":
		return "Finishing the report..."
	default:
		return "Analyzing..."
	}
}
