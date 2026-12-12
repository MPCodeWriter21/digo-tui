// Package ui contains the root Bubble Tea model and the tab router.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// Options configures the root model.
type Options struct {
	StartPath   string
	ConfigPath  string
	Version     string
	Styles      theme.Styles
	StartScreen screens.ID
	Notice      string
	Duplicates  screens.DuplicateOptions
	Explorer    screens.ExplorerOptions
	Overview    screens.OverviewOptions
	Temp        screens.TempOptions
	Stats       screens.StatsOptions
	Settings    screens.SettingsOptions
	System      screens.SystemOptions
	Keys        keymap.Map
	// DisableMouse turns off mouse reporting and routing. The config exposes
	// the inverse as ui.mouse.
	DisableMouse bool
}

// Model is the root Bubble Tea model. It owns the tab catalogue and the
// per-tab screen models.
type Model struct {
	startPath    string
	configPath   string
	versionLabel string
	styles       theme.Styles
	notice       string
	keys         keymap.Map

	catalog    []screens.Descriptor
	screens    map[screens.ID]screens.Screen
	active     int
	width      int
	height     int
	showHelp   bool
	helpScroll int

	mouseEnabled    bool
	lastClickAt     time.Time
	lastClickX      int
	lastClickY      int
	lastClickScreen screens.ID
}

// New builds the root model with a placeholder for every tab.
func New(opts Options) Model {
	catalog := screens.All()
	model := Model{
		startPath:    opts.StartPath,
		configPath:   opts.ConfigPath,
		versionLabel: opts.Version,
		styles:       opts.Styles,
		notice:       opts.Notice,
		keys:         opts.Keys,
		catalog:      catalog,
		screens:      make(map[screens.ID]screens.Screen, len(catalog)),
		mouseEnabled: !opts.DisableMouse,
	}
	if model.versionLabel == "" {
		model.versionLabel = "digo"
	}
	duplicateOptions := opts.Duplicates
	if duplicateOptions.Root == "" {
		duplicateOptions.Root = opts.StartPath
	}
	if duplicateOptions.Strategy == "" {
		duplicateOptions.Strategy = analyzer.DuplicateBySizeSamples
	}
	duplicateOptions.Keys = opts.Keys
	explorerOptions := opts.Explorer
	if explorerOptions.Root == "" {
		explorerOptions.Root = opts.StartPath
	}
	explorerOptions.Keys = opts.Keys
	overviewOptions := opts.Overview
	if overviewOptions.Root == "" {
		overviewOptions.Root = opts.StartPath
	}
	if overviewOptions.Strategy == "" {
		overviewOptions.Strategy = analyzer.DuplicateBySizeSamples
	}
	overviewOptions.Keys = opts.Keys
	tempOptions := opts.Temp
	if tempOptions.Root == "" {
		tempOptions.Root = opts.StartPath
	}
	tempOptions.Keys = opts.Keys
	statsOptions := opts.Stats
	if statsOptions.Root == "" {
		statsOptions.Root = opts.StartPath
	}
	statsOptions.Keys = opts.Keys
	settingsOptions := opts.Settings
	settingsOptions.Keys = opts.Keys
	systemOptions := opts.System
	systemOptions.Keys = opts.Keys
	for _, descriptor := range catalog {
		switch descriptor.ID {
		case screens.Explorer:
			model.screens[descriptor.ID] = screens.NewExplorer(explorerOptions)
		case screens.Overview:
			model.screens[descriptor.ID] = screens.NewOverview(overviewOptions)
		case screens.Duplicates:
			model.screens[descriptor.ID] = screens.NewDuplicates(duplicateOptions)
		case screens.Temp:
			model.screens[descriptor.ID] = screens.NewTemp(tempOptions)
		case screens.Stats:
			model.screens[descriptor.ID] = screens.NewStats(statsOptions)
		case screens.Settings:
			model.screens[descriptor.ID] = screens.NewSettings(settingsOptions)
		case screens.System:
			model.screens[descriptor.ID] = screens.NewSystem(systemOptions)
		default:
			model.screens[descriptor.ID] = screens.NewPlaceholder(descriptor)
		}
	}
	for i, descriptor := range catalog {
		if descriptor.ID == opts.StartScreen {
			model.active = i
			break
		}
	}
	return model
}

// Init implements tea.Model. Every screen is initialized, not only the active
// one, so background services such as the Explorer directory watcher start
// even when another tab is visible first.
func (m Model) Init() tea.Cmd {
	commands := make([]tea.Cmd, 0, len(m.catalog))
	for _, descriptor := range m.catalog {
		screen, ok := m.screens[descriptor.ID]
		if !ok {
			continue
		}
		commands = append(commands, screen.Init())
	}
	return tea.Batch(commands...)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = size.Width
		m.height = size.Height
		return m, nil
	}
	if mouse, ok := msg.(tea.MouseMsg); ok {
		if !m.mouseEnabled {
			return m, nil
		}
		return m.handleMouse(mouse)
	}
	if preview, ok := msg.(screens.ThemePreview); ok {
		palette, found := theme.Get(preview.Name)
		if !found {
			palette = theme.Default()
		}
		m.styles = theme.NewStyles(palette)
		return m, nil
	}
	if reloaded, ok := msg.(screens.SettingsReloaded); ok {
		m.keys = reloaded.Keys
		if palette, found := theme.Get(reloaded.Config.Theme); found {
			m.styles = theme.NewStyles(palette)
		}
		for _, descriptor := range m.catalog {
			screen, found := m.screens[descriptor.ID]
			if !found {
				continue
			}
			screens.ApplyReloaded(screen, screens.ReloadedConfig(reloaded))
		}
		return m.updateAll(msg)
	}
	if request, ok := msg.(screens.AnalysisRequest); ok {
		return m.startAnalysis(request)
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m.updateAll(msg)
	}

	if !m.showHelp {
		if capturer, ok := m.current().(screens.KeyCapturer); ok && capturer.CapturesAllKeys() {
			return m.updateActive(msg)
		}
	}

	if key.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if !m.showHelp {
		if capturer, ok := m.current().(screens.InputCapturer); ok && capturer.CapturesTextInput() {
			return m.updateActive(msg)
		}
	}

	resolved := m.keys.Resolve("global", key.String())
	switch resolved {
	case "q":
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		return m, tea.Quit
	case "?":
		if !m.showHelp {
			m.helpScroll = 0
		}
		m.showHelp = !m.showHelp
		return m, nil
	}

	if key.String() == "esc" {
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		return m.updateActive(msg)
	}

	if m.showHelp {
		visible, maxScroll := m.helpScrollBounds(maxInt(1, m.width-2), m.height-contentChrome)
		switch key.String() {
		case "j", "down":
			m.helpScroll = clampInt(m.helpScroll+1, 0, maxScroll)
		case "k", "up":
			m.helpScroll = clampInt(m.helpScroll-1, 0, maxScroll)
		case "pgdown", " ":
			m.helpScroll = clampInt(m.helpScroll+visible, 0, maxScroll)
		case "pgup":
			m.helpScroll = clampInt(m.helpScroll-visible, 0, maxScroll)
		case "g", "home":
			m.helpScroll = 0
		case "G", "end":
			m.helpScroll = maxScroll
		}
		return m, nil
	}

	switch resolved {
	case "tab":
		m.cycle(1)
		return m, nil
	case "shift+tab":
		m.cycle(-1)
		return m, nil
	}

	value := key.String()
	if len(value) == 1 && value[0] >= '1' && value[0] <= '9' {
		index := int(value[0] - '1')
		if index < len(m.catalog) {
			m.active = index
			return m, nil
		}
	}

	return m.updateActive(msg)
}

// View implements tea.Model.
func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "Loading digo..."
	}

	header := m.renderHeader()
	footer := m.renderFooter()

	if m.height < 6 {
		return m.paintLines([]string{header, footer})
	}

	separator := m.styles.Separator.Render(strings.Repeat("─", maxInt(1, m.width)))
	contentHeight := m.height - 5

	parts := []string{
		header,
		m.renderTabs(),
		separator,
		m.renderContent(contentHeight),
		separator,
		footer,
	}
	return m.paintLines(parts)
}

// paintLines fills every row and column with the screen background. Without
// this a light palette would still sit on the terminal's dark background.
func (m Model) paintLines(lines []string) string {
	flat := make([]string, 0, m.height)
	for _, line := range lines {
		flat = append(flat, strings.Split(line, "\n")...)
	}
	lines = flat
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	for len(lines) < m.height {
		lines = append(lines, "")
	}
	for index := range lines {
		lines[index] = m.styles.Paint(lines[index], m.width)
	}
	return strings.Join(lines, "\n")
}

func (m Model) current() screens.Screen {
	screen, ok := m.screens[m.activeID()]
	if !ok {
		return screens.NewPlaceholder(screens.Fallback())
	}
	return screen
}

func (m Model) activeID() screens.ID {
	if len(m.catalog) == 0 {
		return ""
	}
	return m.catalog[m.active].ID
}

func (m *Model) cycle(delta int) {
	total := len(m.catalog)
	if total == 0 {
		return
	}
	m.active = (m.active + delta + total) % total
}

// startAnalysis switches to the target tab and starts its analysis on root.
func (m Model) startAnalysis(request screens.AnalysisRequest) (tea.Model, tea.Cmd) {
	found := false
	for index, descriptor := range m.catalog {
		if descriptor.ID == request.Target {
			m.active = index
			found = true
			break
		}
	}
	if !found {
		return m, nil
	}
	screen, ok := m.screens[request.Target]
	if !ok {
		return m, nil
	}
	runner, ok := screen.(screens.AnalysisRunner)
	if !ok {
		return m, nil
	}
	next, cmd := runner.Analyze(request.Root)
	m.screens[request.Target] = next
	return m, cmd
}

func (m Model) updateActive(msg tea.Msg) (tea.Model, tea.Cmd) {
	id := m.activeID()
	next, cmd := m.current().Update(msg)
	m.screens[id] = next
	return m, cmd
}

// updateAll routes non-key messages to every screen, so background scans keep
// reporting progress while another tab is visible.
func (m Model) updateAll(msg tea.Msg) (tea.Model, tea.Cmd) {
	commands := make([]tea.Cmd, 0, len(m.catalog))
	for _, descriptor := range m.catalog {
		screen, ok := m.screens[descriptor.ID]
		if !ok {
			continue
		}
		next, cmd := screen.Update(msg)
		m.screens[descriptor.ID] = next
		if cmd != nil {
			commands = append(commands, cmd)
		}
	}
	if len(commands) == 0 {
		return m, nil
	}
	return m, tea.Batch(commands...)
}

func (m Model) renderHeader() string {
	leftPlain := m.versionLabel
	leftWidth := lipgloss.Width(leftPlain)
	if leftWidth >= m.width {
		return m.styles.Header.Render(truncateRight(leftPlain, m.width))
	}

	left := m.styles.Header.Render(leftPlain)
	available := m.width - leftWidth - 1
	rightPlain := truncateLeft(m.startPath, available)
	if rightPlain == "" {
		return left
	}

	gap := m.width - leftWidth - lipgloss.Width(rightPlain)
	if gap < 0 {
		gap = 0
	}
	return left + strings.Repeat(" ", gap) + m.styles.HeaderPath.Render(rightPlain)
}

func (m Model) renderTabs() string {
	parts := make([]string, 0, len(m.catalog))
	for i, descriptor := range m.catalog {
		if i == m.active {
			parts = append(parts, m.styles.TabActive.Render(descriptor.Title))
			continue
		}
		parts = append(parts, m.styles.TabIdle.Render(descriptor.Title))
	}

	line := strings.Join(parts, m.styles.Separator.Render(" "))
	if lipgloss.Width(line) <= m.width {
		return line
	}

	if len(m.catalog) == 0 {
		return ""
	}
	active := m.catalog[m.active]
	compact := fmt.Sprintf("%s  %d/%d", active.Title, m.active+1, len(m.catalog))
	if lipgloss.Width(compact) > m.width {
		compact = truncateRight(compact, m.width)
	}
	return m.styles.TabActive.Render(compact)
}

func (m Model) renderContent(height int) string {
	width := maxInt(1, m.width-2)
	content := m.current().View(m.styles, width, height)
	if m.showHelp {
		content = overlay.Center(content, m.renderHelp(width, height), width, height)
	}
	return fitLines(content, height)
}

func (m Model) renderHelp(width, height int) string {
	descriptor, _ := screens.Lookup(m.activeID())
	boxWidth := width - 6
	if boxWidth > 74 {
		boxWidth = 74
	}
	if boxWidth < 24 {
		boxWidth = maxInt(16, width-2)
	}
	textWidth := maxInt(12, boxWidth-4)

	visible, maxScroll := m.helpScrollBounds(width, height)
	lines := m.helpLines(textWidth, descriptor.Title)
	scroll := clampInt(m.helpScroll, 0, maxScroll)
	end := scroll + visible
	if end > len(lines) {
		end = len(lines)
	}
	window := append([]string(nil), lines[scroll:end]...)

	footer := "j/k or wheel scroll  ·  ? / esc close"
	if maxScroll > 0 {
		footer = fmt.Sprintf("j/k or wheel scroll  %d-%d/%d  ·  ? / esc close",
			scroll+1, end, len(lines))
	}
	window = append(window, "", m.styles.Muted.Render(truncateRight(footer, textWidth)))
	return m.styles.Popup.Width(boxWidth).Render(strings.Join(window, "\n"))
}

// helpScrollBounds reports how many content rows fit and the last useful
// scroll offset.
func (m Model) helpScrollBounds(width, height int) (int, int) {
	descriptor, _ := screens.Lookup(m.activeID())
	boxWidth := width - 6
	if boxWidth > 74 {
		boxWidth = 74
	}
	if boxWidth < 24 {
		boxWidth = maxInt(16, width-2)
	}
	textWidth := maxInt(12, boxWidth-4)
	visible := height - 4
	if visible < 1 {
		visible = 1
	}
	total := len(m.helpLines(textWidth, descriptor.Title))
	return visible, maxInt(0, total-visible)
}

// helpLines builds the full help body: a heading per section and one row per
// binding. Sections keep the order in which they first appear.
func (m Model) helpLines(width int, title string) []string {
	lines := []string{
		m.styles.Title.Render(truncateRight("Keyboard shortcuts · "+title, width)),
	}
	lines = append(lines, m.helpSection("Global", globalHelp(m.keys), width)...)

	bindings := []screens.HelpBinding(nil)
	if provider, ok := m.current().(screens.HelpProvider); ok {
		bindings = provider.Bindings()
	}
	if len(bindings) == 0 {
		lines = append(lines, "", "  "+m.styles.Muted.Render("No screen-specific shortcuts yet."))
		return lines
	}
	groups := make([]string, 0, 4)
	byGroup := make(map[string][]screens.HelpBinding)
	for _, item := range bindings {
		group := item.Group
		if group == "" {
			group = title
		}
		if _, seen := byGroup[group]; !seen {
			groups = append(groups, group)
		}
		byGroup[group] = append(byGroup[group], item)
	}
	for _, group := range groups {
		lines = append(lines, m.helpSection(group, byGroup[group], width)...)
	}
	return lines
}

// helpSection renders one heading and its rows.
func (m Model) helpSection(title string, items []screens.HelpBinding, width int) []string {
	keyWidth := 19
	descWidth := maxInt(8, width-keyWidth-3)
	lines := []string{"", m.styles.Muted.Bold(true).Render(title)}
	for _, item := range items {
		lines = append(lines, m.helpRow(item.Keys, item.Description, keyWidth, descWidth))
	}
	return lines
}

func (m Model) helpRow(keys, description string, keyWidth, descWidth int) string {
	key := padRight(truncateRight(keys, keyWidth), keyWidth)
	return "  " + m.styles.HelpKey.Render(key) + " " +
		m.styles.HelpDesc.Render(truncateRight(description, descWidth))
}

func clampInt(value, low, high int) int {
	if high < low {
		high = low
	}
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func (m Model) renderFooter() string {
	hints := "tab/1-7 screens  ? help  q quit"
	if m.showHelp {
		hints = "j/k scroll  ? / esc close help"
	}
	if lipgloss.Width(hints) > m.width {
		hints = "? help  q quit"
	}

	if m.notice != "" {
		available := m.width - lipgloss.Width(hints) - 2
		if available > 8 {
			return m.styles.Warning.Render(truncateRight(m.notice, available)) +
				"  " + m.styles.Footer.Render(hints)
		}
	}

	if lipgloss.Width(hints) > m.width {
		hints = truncateRight(hints, m.width)
	}
	return m.styles.Footer.Render(hints)
}

func fitLines(content string, height int) string {
	if height < 1 {
		height = 1
	}

	lines := strings.Split(content, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}

	for i, line := range lines {
		lines[i] = " " + line
	}
	return strings.Join(lines, "\n")
}

func truncateRight(text string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	if max == 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

func truncateLeft(text string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	if max == 1 {
		return "…"
	}
	return "…" + string(runes[len(runes)-(max-1):])
}

func padRight(text string, width int) string {
	if current := lipgloss.Width(text); current < width {
		return text + strings.Repeat(" ", width-current)
	}
	return text
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
