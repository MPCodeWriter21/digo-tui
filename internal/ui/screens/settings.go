package screens

import (
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/config"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// SettingsOptions configure the editable settings screen.
type SettingsOptions struct {
	Config       config.Config
	Path         string
	Save         func(config.Config) error
	Load         func() (config.Config, error)
	Themes       []string
	StartScreens []string
	Keys         keymap.Map
}

// SettingsSaved reports a configuration that was validated and written.
type SettingsSaved struct {
	Config config.Config
}

// SettingsReloaded reports a configuration file that was edited outside the
// TUI and parsed again. The router applies the keymap and palette; the Settings
// form adopts the reloaded values.
type SettingsReloaded struct {
	Config config.Config
	Keys   keymap.Map
}

// SettingsEditorDone reports that the external editor exited.
type SettingsEditorDone struct {
	Err error
}

// ThemePreview asks the router to apply a palette immediately, so the theme
// picker previews before the configuration is saved.
type ThemePreview struct {
	Name string
}

func previewTheme(name string) tea.Cmd {
	return func() tea.Msg { return ThemePreview{Name: name} }
}

type settingKind int

const (
	settingBool settingKind = iota
	settingChoice
	settingInt
	settingFloat
	settingList
	settingText
	settingReadOnly
)

type settingField struct {
	Key   string
	Label string
	Kind  settingKind
	Hint  string
}

var settingFields = []settingField{
	{Key: "theme", Label: "Theme", Kind: settingChoice, Hint: "enter opens the theme picker with live preview"},
	{Key: "ui.theme_dir", Label: "Theme directory", Kind: settingText, Hint: "custom palette TOML files; empty uses the user config dir/themes"},
	{Key: "start_screen", Label: "Start screen", Kind: settingChoice, Hint: "left/right cycles the startup tab"},
	{Key: "ui.show_hidden", Label: "Show hidden", Kind: settingBool, Hint: "space toggles hidden files in the Explorer"},
	{Key: "ui.nerd_fonts", Label: "Nerd fonts", Kind: settingBool, Hint: "space toggles nerd font icons"},
	{Key: "ui.mouse", Label: "Mouse", Kind: settingBool, Hint: "space toggles mouse support; restart digo after saving"},
	{Key: "analysis.max_depth", Label: "Scan depth", Kind: settingInt, Hint: "0 means unlimited; left/right adjust by one"},
	{Key: "analysis.workers", Label: "Scan workers", Kind: settingInt, Hint: "0 means one per CPU; left/right adjust by one"},
	{Key: "analysis.overview_top", Label: "Overview rows", Kind: settingInt, Hint: "file types, largest files, and special directories listed"},
	{Key: "duplicates.strategy", Label: "Duplicate strategy", Kind: settingChoice, Hint: "left/right cycles the matching strategy"},
	{Key: "duplicates.rules", Label: "Duplicate rules", Kind: settingReadOnly, Hint: "read-only here; press R in the Duplicates tab to edit and run rules"},
	{Key: "duplicates.scope", Label: "Duplicate scope", Kind: settingChoice, Hint: "left/right cycles files, directories, or both"},
	{Key: "duplicates.sample_bytes", Label: "Sample bytes", Kind: settingInt, Hint: "bytes sampled per end; enter accepts suffixes"},
	{Key: "duplicates.min_size", Label: "Minimum size", Kind: settingInt, Hint: "smaller files are skipped; enter accepts suffixes"},
	{Key: "duplicates.media_fuzzy", Label: "Media fuzzy", Kind: settingBool, Hint: "space enables similar-title matching for media-name"},
	{Key: "duplicates.fuzzy_threshold", Label: "Fuzzy threshold", Kind: settingFloat, Hint: "0 to 1; left/right adjust by 0.05"},
	{Key: "duplicates.cross_extension", Label: "Cross extension", Kind: settingBool, Hint: "space groups media titles across container formats"},
	{Key: "duplicates.media_tokens", Label: "Media tokens", Kind: settingList, Hint: "comma-separated release tags to strip"},
	{Key: "temp.use_builtin_patterns", Label: "Builtin temp patterns", Kind: settingBool, Hint: "space toggles the built-in temp-file patterns"},
	{Key: "temp.patterns", Label: "Temp patterns", Kind: settingList, Hint: "comma-separated extra glob patterns"},
	{Key: "terminal.shell", Label: "Terminal shell", Kind: settingText, Hint: "shell run by t; empty uses $SHELL or COMSPEC"},
	{Key: "terminal.mode", Label: "Terminal docking", Kind: settingChoice, Hint: "left/right cycles floating, bottom, and right"},
	{Key: "terminal.scrollback", Label: "Terminal scrollback", Kind: settingInt, Hint: "lines kept above the screen; 0 uses 2000"},
	{Key: "delete.use_trash", Label: "Use trash", Kind: settingBool, Hint: "space switches between trash and permanent deletion"},
	{Key: "keymap", Label: "Keybindings", Kind: settingReadOnly, Hint: "read-only; edit the [keys] tables in the configuration file and restart"},
}

var duplicateStrategyChoices = []string{
	"size-samples", "full-hash", "full-bytes", "name", "media-name", "media-name-fuzzy",
}

var duplicateScopeChoices = []string{"files", "directories", "both"}

var terminalModeChoices = []string{"floating", "bottom", "right"}

type settingsState struct {
	original config.Config
	form     config.Config
	path     string
	save     func(config.Config) error
	load     func() (config.Config, error)
	themes   []string
	screens  []string
	keys     keymap.Map

	cursor  int
	offset  int
	editing bool
	input   string
	status  string
	err     error
	// previewed is the palette currently applied by the router.
	previewed string
	// themePicker is open while the theme list is being browsed.
	themePicker *themePicker
	// confirmEditor is set when the external editor was requested with an
	// unsaved form; the second press confirms.
	confirmEditor bool
	// editor resolves the editor command; tests replace it.
	editor func() (string, []string, bool)
}

// themePicker is a scrollable theme list. Moving the cursor previews the
// highlighted palette; enter commits it to the form and esc restores the
// palette that was active when the picker opened.
type themePicker struct {
	original string
	cursor   int
	offset   int
}

// Settings is the editable configuration screen.
type SettingsScreen struct {
	state *settingsState
}

// NewSettings builds the settings screen.
func NewSettings(options SettingsOptions) Screen {
	return SettingsScreen{state: &settingsState{
		original:  options.Config,
		form:      options.Config,
		path:      options.Path,
		save:      options.Save,
		load:      options.Load,
		themes:    options.Themes,
		screens:   options.StartScreens,
		keys:      options.Keys,
		previewed: options.Config.Theme,
		editor:    editorCommand,
	}}
}

// Init implements Screen.
func (s SettingsScreen) Init() tea.Cmd { return nil }

// Bindings implements HelpProvider.
func (s SettingsScreen) Bindings() []HelpBinding {
	keys := s.state.keys
	return []HelpBinding{
		{Keys: HelpKeys(keys, "settings", "move_down", "move_up"), Description: "move down / up"},
		{Keys: HelpKeys(keys, "settings", "activate"), Description: "edit or cycle the value"},
		{Keys: HelpKeys(keys, "settings", "toggle"), Description: "toggle a boolean"},
		{Keys: HelpKeys(keys, "settings", "decrease", "increase"), Description: "cycle or adjust the value"},
		{Keys: HelpKeys(keys, "settings", "save"), Description: "validate and save"},
		{Keys: HelpKeys(keys, "settings", "defaults"), Description: "load defaults"},
		{Keys: HelpKeys(keys, "settings", "revert"), Description: "revert unsaved changes"},
		{Keys: HelpKeys(keys, "settings", "edit_file"), Description: "open the config file in $EDITOR"},
	}
}

// CapturesTextInput reports whether a value is being edited.
func (s SettingsScreen) CapturesTextInput() bool { return s.state != nil && s.state.editing }

// Update implements Screen.
func (s SettingsScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	switch event := msg.(type) {
	case SettingsEditorDone:
		return s.handleEditorDone(event)
	case SettingsReloaded:
		s.adoptReloaded(event)
		return s, nil
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	state := s.state
	if state.themePicker != nil {
		return s.handleThemePickerKey(key)
	}
	if state.editing {
		return s.handleEditKey(key)
	}

	field, ok := state.focused()
	if !ok {
		return s, nil
	}
	switch state.keys.Resolve("settings", key.String()) {
	case "up", "k":
		state.move(-1)
	case "down", "j":
		state.move(1)
	case "home", "g":
		state.cursor = 0
	case "end", "G":
		state.cursor = len(settingFields) - 1
	case "enter":
		switch field.Kind {
		case settingBool:
			state.toggle(field)
		case settingChoice:
			if field.Key == "theme" {
				return s.openThemePicker()
			}
			state.adjust(field, 1)
		case settingReadOnly:
			if field.Key == "keymap" {
				return s.requestExternalEditor()
			}
			state.status = state.keyHint()
		default:
			state.startEdit(field)
		}
	case " ":
		switch field.Kind {
		case settingBool:
			state.toggle(field)
		case settingReadOnly:
			state.status = state.keyHint()
		default:
			state.status = field.Label + " is changed with enter or left/right."
		}
	case "left":
		state.adjust(field, -1)
	case "right":
		state.adjust(field, 1)
	case "s":
		return s, s.saveForm()
	case "r":
		state.form = config.Defaults()
		// Keybindings are edited in the file, not in this form. Keep the
		// loaded overrides so saving defaults does not erase them.
		state.form.Keys = state.original.Keys
		state.dropError()
		state.status = "Defaults loaded. Press s to save them."
	case "esc":
		state.form = state.original
		state.confirmEditor = false
		state.dropError()
		state.status = "Reverted to the last saved configuration."
	case "E":
		return s.requestExternalEditor()
	}
	return s.syncPreview()
}

func (s SettingsScreen) openThemePicker() (Screen, tea.Cmd) {
	state := s.state
	if len(state.themes) == 0 {
		state.status = "No themes are available."
		return s, nil
	}
	cursor := 0
	for index, name := range state.themes {
		if name == state.form.Theme {
			cursor = index
			break
		}
	}
	state.themePicker = &themePicker{original: state.previewed, cursor: cursor}
	return s, nil
}

func (s SettingsScreen) handleThemePickerKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := s.state
	picker := state.themePicker
	total := len(state.themes)
	switch key.String() {
	case "esc":
		original := picker.original
		state.themePicker = nil
		state.status = "Theme preview cancelled."
		if state.previewed != original {
			state.previewed = original
			return s, previewTheme(original)
		}
		return s, nil
	case "enter":
		if total == 0 {
			state.themePicker = nil
			return s, nil
		}
		chosen := state.themes[picker.cursor]
		state.form.Theme = chosen
		state.themePicker = nil
		state.status = fmt.Sprintf("Theme set to %s. Press s to save.", chosen)
		return s.syncPreview()
	case "up", "k":
		picker.cursor--
	case "down", "j":
		picker.cursor++
	case "home", "g":
		picker.cursor = 0
	case "end", "G":
		picker.cursor = total - 1
	case "pgup":
		picker.cursor -= 8
	case "pgdown":
		picker.cursor += 8
	default:
		return s, nil
	}
	if picker.cursor < 0 {
		picker.cursor = 0
	}
	if picker.cursor >= total {
		picker.cursor = maxInt(0, total-1)
	}
	chosen := state.themes[picker.cursor]
	if state.previewed == chosen {
		return s, nil
	}
	state.previewed = chosen
	return s, previewTheme(chosen)
}

// syncPreview emits a palette change when the form theme differs from the one
// currently applied by the router.
func (s SettingsScreen) syncPreview() (Screen, tea.Cmd) {
	state := s.state
	if state.form.Theme == state.previewed {
		return s, nil
	}
	state.previewed = state.form.Theme
	return s, previewTheme(state.form.Theme)
}

func (s SettingsScreen) handleEditKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := s.state
	field, ok := state.focused()
	if !ok {
		state.editing = false
		return s, nil
	}
	switch key.String() {
	case "esc":
		state.editing = false
		state.input = ""
		state.status = "Edit cancelled."
		return s, nil
	case "enter":
		if err := state.commitEdit(field); err != nil {
			state.err = err
			state.status = err.Error()
			return s, nil
		}
		state.editing = false
		state.input = ""
		state.dropError()
		state.status = field.Label + " updated. Press s to save."
		return s.syncPreview()
	case "backspace":
		if state.input != "" {
			runes := []rune(state.input)
			state.input = string(runes[:len(runes)-1])
		}
	case "ctrl+u":
		state.input = ""
	default:
		switch key.Type {
		case tea.KeyRunes:
			state.input += string(key.Runes)
		case tea.KeySpace:
			state.input += " "
		}
	}
	return s, nil
}

// requestExternalEditor opens the configuration file in $VISUAL or $EDITOR.
// The form is saved first when it holds unsaved edits, so a later save cannot
// overwrite the external changes. A second press confirms the overwrite.
func (s SettingsScreen) requestExternalEditor() (Screen, tea.Cmd) {
	state := s.state
	if strings.TrimSpace(state.path) == "" {
		state.status = "This session has no configuration file to edit."
		return s, nil
	}
	resolve := state.editor
	if resolve == nil {
		resolve = editorCommand
	}
	name, arguments, ok := resolve()
	if !ok {
		state.err = fmt.Errorf("no editor")
		state.status = "Set $VISUAL or $EDITOR to choose an editor."
		return s, nil
	}

	var saveCmd tea.Cmd
	if !reflect.DeepEqual(state.form, state.original) {
		if !state.confirmEditor {
			state.confirmEditor = true
			state.status = "The form has unsaved edits. " + name + " opens the config file and a later save overwrites it. Press " +
				s.editKey() + " again to save and open the file, or s to save first."
			return s, nil
		}
		saveCmd = s.saveForm()
		if state.err != nil {
			state.confirmEditor = false
			return s, saveCmd
		}
	}
	state.confirmEditor = false
	state.dropError()

	target := state.path
	if _, err := os.Stat(target); err != nil {
		form := state.form
		if form.Validate() != nil || state.save == nil {
			form = config.Defaults()
		}
		if err := s.writeConfig(form); err != nil {
			state.err = err
			state.status = "Could not create " + target + ": " + err.Error()
			return s, nil
		}
	}

	command := exec.Command(name, append(arguments, target)...)
	state.status = "Opened " + target + " in " + name + "."
	editorCmd := tea.ExecProcess(command, func(err error) tea.Msg {
		return SettingsEditorDone{Err: err}
	})
	if saveCmd != nil {
		return s, tea.Batch(saveCmd, editorCmd)
	}
	return s, editorCmd
}

// writeConfig writes one configuration through the save hook.
func (s SettingsScreen) writeConfig(form config.Config) error {
	if s.state.save == nil {
		return fmt.Errorf("no config writer")
	}
	return s.state.save(form)
}

// editKey is the configured key that opens the file, for status messages.
func (s SettingsScreen) editKey() string {
	keys := s.state.keys.Keys("settings", "edit_file")
	if len(keys) == 0 {
		return "E"
	}
	return keys[0]
}

// handleEditorDone reloads the file after the editor exits.
func (s SettingsScreen) handleEditorDone(event SettingsEditorDone) (Screen, tea.Cmd) {
	state := s.state
	if event.Err != nil {
		state.err = fmt.Errorf("editor failed: %w", event.Err)
		state.status = "Editor failed for " + state.path + ": " + event.Err.Error()
		return s, nil
	}
	if state.load == nil {
		state.status = "Closed the editor for " + state.path + "."
		return s, nil
	}
	reloaded, err := state.load()
	if err != nil {
		state.err = fmt.Errorf("invalid config: %w", err)
		state.status = "Kept the running config. " + state.path + " was not applied: " + err.Error()
		return s, nil
	}
	state.original = reloaded
	state.form = reloaded
	state.previewed = reloaded.Theme
	state.dropError()
	state.refreshKeys(reloaded)
	state.status = "Reloaded " + state.path + "."
	return s, func() tea.Msg {
		return SettingsReloaded{Config: reloaded, Keys: state.keys}
	}
}

// adoptReloaded takes the values the router applied after a reload.
func (s SettingsScreen) adoptReloaded(event SettingsReloaded) {
	state := s.state
	state.original = event.Config
	state.form = event.Config
	state.previewed = event.Config.Theme
	state.keys = event.Keys
}

// refreshKeys rebuilds the keymap from the reloaded configuration. An invalid
// keymap keeps the running one so the TUI stays usable.
func (s *settingsState) refreshKeys(cfg config.Config) {
	built, err := keymap.Build(cfg.Keys)
	if err != nil {
		s.err = err
		return
	}
	s.keys = built
}

func (s SettingsScreen) saveForm() tea.Cmd {
	state := s.state
	form := state.form
	if err := form.Validate(); err != nil {
		state.err = err
		state.status = "Fix the configuration errors before saving: " + err.Error()
		return nil
	}
	if state.save == nil {
		state.err = fmt.Errorf("no config writer")
		state.status = "This session cannot save the configuration."
		return nil
	}
	if err := state.save(form); err != nil {
		state.err = err
		state.status = "Could not save the configuration: " + err.Error()
		return nil
	}
	state.original = form
	state.err = nil
	state.status = "Saved to " + state.path + "."
	return func() tea.Msg { return SettingsSaved{Config: form} }
}

func (s *settingsState) focused() (settingField, bool) {
	if s.cursor < 0 || s.cursor >= len(settingFields) {
		return settingField{}, false
	}
	return settingFields[s.cursor], true
}

func (s *settingsState) move(delta int) {
	total := len(settingFields)
	if total == 0 {
		return
	}
	s.cursor += delta
	if s.cursor < 0 {
		s.cursor = 0
	}
	if s.cursor >= total {
		s.cursor = total - 1
	}
}

func (s *settingsState) dropError() {
	s.err = nil
}

func (s *settingsState) toggle(field settingField) {
	switch field.Key {
	case "ui.show_hidden":
		s.form.UI.ShowHidden = !s.form.UI.ShowHidden
	case "ui.nerd_fonts":
		s.form.UI.NerdFonts = !s.form.UI.NerdFonts
	case "ui.mouse":
		s.form.UI.Mouse = !s.form.UI.Mouse
	case "duplicates.media_fuzzy":
		s.form.Duplicates.MediaFuzzy = !s.form.Duplicates.MediaFuzzy
	case "duplicates.cross_extension":
		s.form.Duplicates.CrossExtension = !s.form.Duplicates.CrossExtension
	case "temp.use_builtin_patterns":
		s.form.Temp.UseBuiltinPatterns = !s.form.Temp.UseBuiltinPatterns
	case "delete.use_trash":
		s.form.Delete.UseTrash = !s.form.Delete.UseTrash
	default:
		return
	}
	s.dropError()
	s.status = field.Label + " updated. Press s to save."
}

func (s *settingsState) adjust(field settingField, delta int) {
	switch field.Key {
	case "start_screen":
		s.form.StartScreen = cycleChoice(s.form.StartScreen, s.screens, delta)
	case "duplicates.strategy":
		s.form.Duplicates.Strategy = config.Strategy(cycleChoice(
			string(s.form.Duplicates.Strategy), duplicateStrategyChoices, delta))
	case "duplicates.scope":
		s.form.Duplicates.Scope = cycleChoice(s.form.Duplicates.Scope, duplicateScopeChoices, delta)
	case "analysis.max_depth":
		s.form.Analysis.MaxDepth = clampInt(s.form.Analysis.MaxDepth+delta, 0, 1024)
	case "analysis.workers":
		s.form.Analysis.Workers = clampInt(s.form.Analysis.Workers+delta, 0, 256)
	case "analysis.overview_top":
		s.form.Analysis.OverviewTop = clampInt(s.form.Analysis.OverviewTop+delta, 0, 100)
	case "duplicates.sample_bytes":
		s.form.Duplicates.SampleBytes = clampInt64(s.form.Duplicates.SampleBytes+int64(delta)*1024, 0, 1<<30)
	case "duplicates.min_size":
		s.form.Duplicates.MinSize = clampInt64(s.form.Duplicates.MinSize+int64(delta)*1024, 0, 1<<40)
	case "duplicates.fuzzy_threshold":
		s.form.Duplicates.FuzzyThreshold = clampFloat(s.form.Duplicates.FuzzyThreshold+float64(delta)*0.05, 0, 1)
	case "terminal.mode":
		s.form.Terminal.Mode = cycleChoice(s.form.Terminal.Mode, terminalModeChoices, delta)
	case "terminal.scrollback":
		s.form.Terminal.Scrollback = clampInt(s.form.Terminal.Scrollback+delta, 0, 100000)
	default:
		if field.Kind == settingReadOnly {
			s.status = s.keyHint()
			return
		}
		s.status = field.Label + " is edited with enter."
		return
	}
	s.dropError()
	s.status = field.Label + " updated. Press s to save."
}

func (s *settingsState) startEdit(field settingField) {
	s.editing = true
	s.input = s.editSeed(field)
	s.status = "Editing " + strings.ToLower(field.Label) + ". Enter applies, esc cancels."
}

func (s *settingsState) editSeed(field settingField) string {
	switch field.Key {
	case "analysis.max_depth":
		return strconv.Itoa(s.form.Analysis.MaxDepth)
	case "analysis.workers":
		return strconv.Itoa(s.form.Analysis.Workers)
	case "analysis.overview_top":
		return strconv.Itoa(s.form.Analysis.OverviewTop)
	case "duplicates.sample_bytes":
		return strconv.FormatInt(s.form.Duplicates.SampleBytes, 10)
	case "duplicates.min_size":
		return strconv.FormatInt(s.form.Duplicates.MinSize, 10)
	case "duplicates.fuzzy_threshold":
		return strconv.FormatFloat(s.form.Duplicates.FuzzyThreshold, 'f', 2, 64)
	case "duplicates.media_tokens":
		return strings.Join(s.form.Duplicates.MediaTokens, ", ")
	case "temp.patterns":
		return strings.Join(s.form.Temp.Patterns, ", ")
	case "terminal.shell":
		return s.form.Terminal.Shell
	case "terminal.scrollback":
		return strconv.Itoa(s.form.Terminal.Scrollback)
	case "ui.theme_dir":
		return s.form.UI.ThemeDir
	}
	return ""
}

func (s *settingsState) commitEdit(field settingField) error {
	value := strings.TrimSpace(s.input)
	switch field.Key {
	case "analysis.max_depth":
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("scan depth must be zero or a positive number")
		}
		s.form.Analysis.MaxDepth = parsed
	case "analysis.workers":
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("scan workers must be zero or a positive number")
		}
		s.form.Analysis.Workers = parsed
	case "analysis.overview_top":
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("overview rows must be zero or a positive number")
		}
		s.form.Analysis.OverviewTop = parsed
	case "duplicates.sample_bytes":
		parsed, err := parseSizeInput(value)
		if err != nil {
			return err
		}
		s.form.Duplicates.SampleBytes = parsed
	case "duplicates.min_size":
		parsed, err := parseSizeInput(value)
		if err != nil {
			return err
		}
		s.form.Duplicates.MinSize = parsed
	case "duplicates.fuzzy_threshold":
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || parsed < 0 || parsed > 1 {
			return fmt.Errorf("fuzzy threshold must be between 0 and 1")
		}
		s.form.Duplicates.FuzzyThreshold = parsed
	case "duplicates.media_tokens":
		s.form.Duplicates.MediaTokens = splitList(value)
	case "temp.patterns":
		s.form.Temp.Patterns = splitList(value)
	case "terminal.shell":
		s.form.Terminal.Shell = value
	case "terminal.scrollback":
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return fmt.Errorf("terminal scrollback must be zero or a positive number")
		}
		s.form.Terminal.Scrollback = parsed
	case "ui.theme_dir":
		s.form.UI.ThemeDir = value
	default:
		return fmt.Errorf("%s is changed with left/right or space", field.Label)
	}
	return nil
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			items = append(items, trimmed)
		}
	}
	return items
}

func cycleChoice(current string, choices []string, delta int) string {
	if len(choices) == 0 {
		return current
	}
	index := -1
	for i, choice := range choices {
		if choice == current {
			index = i
			break
		}
	}
	if index < 0 {
		if delta < 0 {
			return choices[len(choices)-1]
		}
		return choices[0]
	}
	index = (index + delta + len(choices)) % len(choices)
	return choices[index]
}

func clampInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func clampInt64(value, low, high int64) int64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func clampFloat(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func (s *settingsState) display(field settingField) string {
	switch field.Key {
	case "theme":
		return s.form.Theme
	case "start_screen":
		return s.form.StartScreen
	case "ui.show_hidden":
		return onOff(s.form.UI.ShowHidden)
	case "ui.nerd_fonts":
		return onOff(s.form.UI.NerdFonts)
	case "ui.mouse":
		return onOff(s.form.UI.Mouse)
	case "ui.theme_dir":
		if s.form.UI.ThemeDir == "" {
			return "(user config dir)/themes"
		}
		return s.form.UI.ThemeDir
	case "analysis.max_depth":
		if s.form.Analysis.MaxDepth == 0 {
			return "unlimited"
		}
		return strconv.Itoa(s.form.Analysis.MaxDepth)
	case "analysis.workers":
		if s.form.Analysis.Workers == 0 {
			return "auto"
		}
		return strconv.Itoa(s.form.Analysis.Workers)
	case "analysis.overview_top":
		if s.form.Analysis.OverviewTop == 0 {
			return "auto (10)"
		}
		return strconv.Itoa(s.form.Analysis.OverviewTop)
	case "duplicates.strategy":
		return string(s.form.Duplicates.Strategy)
	case "duplicates.rules":
		if label := configRulesLabel(s.form.Duplicates.Rules); label != "" {
			return label
		}
		return "strategy: " + string(s.form.Duplicates.Strategy)
	case "duplicates.scope":
		if s.form.Duplicates.Scope == "" {
			return "files"
		}
		return s.form.Duplicates.Scope
	case "duplicates.sample_bytes":
		return fmt.Sprintf("%s (%d bytes)", humanBytes(s.form.Duplicates.SampleBytes), s.form.Duplicates.SampleBytes)
	case "duplicates.min_size":
		return fmt.Sprintf("%s (%d bytes)", humanBytes(s.form.Duplicates.MinSize), s.form.Duplicates.MinSize)
	case "duplicates.media_fuzzy":
		return onOff(s.form.Duplicates.MediaFuzzy)
	case "duplicates.fuzzy_threshold":
		return strconv.FormatFloat(s.form.Duplicates.FuzzyThreshold, 'f', 2, 64)
	case "duplicates.cross_extension":
		return onOff(s.form.Duplicates.CrossExtension)
	case "duplicates.media_tokens":
		return listLabel(s.form.Duplicates.MediaTokens)
	case "temp.use_builtin_patterns":
		return onOff(s.form.Temp.UseBuiltinPatterns)
	case "temp.patterns":
		return listLabel(s.form.Temp.Patterns)
	case "terminal.shell":
		if s.form.Terminal.Shell == "" {
			return "platform default"
		}
		return s.form.Terminal.Shell
	case "terminal.mode":
		if s.form.Terminal.Mode == "" {
			return config.DefaultTerminalMode
		}
		return s.form.Terminal.Mode
	case "terminal.scrollback":
		if s.form.Terminal.Scrollback == 0 {
			return fmt.Sprintf("default (%d)", config.DefaultTerminalScrollback)
		}
		return strconv.Itoa(s.form.Terminal.Scrollback)
	case "delete.use_trash":
		return onOff(s.form.Delete.UseTrash)
	case "keymap":
		if s.keys.Overrides() == 0 {
			return "built-in defaults"
		}
		return fmt.Sprintf("%d action(s) overridden", s.keys.Overrides())
	}
	return ""
}

// keyHint explains where the keymap is edited.
func (s *settingsState) keyHint() string {
	path := s.path
	if strings.TrimSpace(path) == "" {
		path = "the configuration file"
	}
	return "Read-only. Edit the [keys] tables in " + path + " and restart."
}

// configRulesLabel renders persisted rule groups as AND/OR clusters.
func configRulesLabel(groups []config.RuleGroup) string {
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		clauses := make([]string, 0, len(group.Clauses))
		for _, clause := range group.Clauses {
			clauses = append(clauses, clause.Type)
		}
		if len(clauses) == 0 {
			continue
		}
		parts = append(parts, strings.Join(clauses, " AND "))
	}
	return strings.Join(parts, " OR ")
}

func listLabel(items []string) string {
	if len(items) == 0 {
		return "(none)"
	}
	return strings.Join(items, ", ")
}

// View implements Screen.
func (s SettingsScreen) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := s.state

	lines := []string{
		styles.Title.Render("Settings"),
		styles.Muted.Render(truncatePlain("Config: "+state.path, width)),
	}
	statusStyle := styles.Body
	if state.err != nil {
		statusStyle = styles.Error
	}
	status := state.status
	if status == "" {
		status = "Edit values, then press s to validate and save."
	}
	lines = append(lines, statusStyle.Render(truncatePlain(status, width)))
	swatch := styles.Accent.Render("██") + styles.Success.Render("██") +
		styles.Error.Render("██") + styles.Warning.Render("██")
	lines = append(lines, styles.Muted.Render("Preview: ")+swatch+" "+
		styles.Body.Render(styles.Palette.Name), "")

	available := height - len(lines) - 1
	if available < 1 {
		available = 1
	}
	state.ensureVisible(available)
	labelWidth := 20
	if width < 60 {
		labelWidth = 16
	}
	end := state.offset + available
	if end > len(settingFields) {
		end = len(settingFields)
	}
	for index := state.offset; index < end; index++ {
		field := settingFields[index]
		focused := index == state.cursor
		prefix := "  "
		labelStyle := styles.Body
		valueStyle := styles.Muted
		if focused {
			prefix = styles.Accent.Render("› ")
			labelStyle = styles.Accent
			valueStyle = styles.Body
		}
		value := state.display(field)
		if focused && state.editing {
			value = state.input + "_"
		}
		line := fmt.Sprintf("%-*s  %s", labelWidth, field.Label, value)
		lines = append(lines, prefix+labelStyle.Render(truncatePlain(line, maxInt(4, width-2))))
		_ = valueStyle
	}

	if field, ok := state.focused(); ok {
		hint := field.Hint
		if field.Key == "keymap" {
			hint = state.keyHint()
		}
		lines = append(lines, "", styles.Muted.Render(truncatePlain(hint, width)))
	}
	lines = append(lines, styles.Muted.Render(truncatePlain(
		"enter edit/cycle  space toggle  left/right adjust  s save  r defaults  esc revert  "+s.editKey()+" edit config", width)))
	if path := strings.TrimSpace(state.path); path != "" {
		lines = append(lines, styles.Muted.Render(truncatePlain(
			"config: "+path+"  (E opens it in $VISUAL/$EDITOR)", width)))
	}
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	view := strings.Join(lines, "\n")
	if state.themePicker != nil {
		view = overlay.Center(view, s.renderThemePicker(styles, width, height), width, height)
	}
	return view
}

// renderThemePicker draws the scrollable theme list. The highlighted palette is
// applied for preview; only enter commits it to the form.
func (s SettingsScreen) renderThemePicker(styles theme.Styles, width, height int) string {
	state := s.state
	picker := state.themePicker

	// The popup adds one border cell per side and two padding cells per side.
	const frame = 6
	totalWidth := width - 8
	if totalWidth > 60 {
		totalWidth = 60
	}
	if totalWidth < 24+frame {
		totalWidth = maxInt(18+frame, width-2)
	}
	textWidth := maxInt(12, totalWidth-frame)
	boxWidth := textWidth + 4

	// Keep the border inside short terminals: the hint and footer are dropped
	// before any row or border is cut.
	showHint := height >= 14
	showFooter := height >= 11
	chrome := 4
	if showHint {
		chrome++
	}
	if showFooter {
		chrome += 2
	}
	maxRows := height - chrome
	if maxRows > 14 {
		maxRows = 14
	}
	if maxRows < 1 {
		maxRows = 1
	}
	if maxRows > len(state.themes) {
		maxRows = len(state.themes)
	}
	if picker.cursor < picker.offset {
		picker.offset = picker.cursor
	}
	if picker.cursor >= picker.offset+maxRows {
		picker.offset = picker.cursor - maxRows + 1
	}
	end := picker.offset + maxRows
	if end > len(state.themes) {
		end = len(state.themes)
	}

	lines := []string{styles.Title.Render(truncatePlain("Themes", textWidth))}
	if showHint {
		lines = append(lines, styles.Muted.Render(truncatePlain(
			"Preview applies live. enter chooses, esc cancels.", textWidth)))
	}
	lines = append(lines, "")
	for index := picker.offset; index < end; index++ {
		name := state.themes[index]
		description := ""
		if palette, ok := theme.Get(name); ok {
			description = palette.Description
		}
		prefix := styles.Muted.Render("  ")
		style := styles.Body
		if index == picker.cursor {
			prefix = styles.Accent.Render("› ")
			style = styles.Accent
		}
		row := prefix + style.Render(truncatePlain(name, maxInt(4, textWidth-2)))
		remaining := textWidth - lipgloss.Width(row) - 2
		if description != "" && remaining > 4 {
			row += "  " + styles.Muted.Render(truncatePlain(description, remaining))
		}
		if pad := textWidth - lipgloss.Width(row); pad > 0 {
			row += strings.Repeat(" ", pad)
		}
		lines = append(lines, row)
	}
	if showFooter {
		lines = append(lines,
			"",
			styles.Muted.Render(truncatePlain("j/k scroll  g/G first/last  enter choose  esc cancel", textWidth)),
		)
	}
	return styles.Popup.Width(boxWidth).Render(strings.Join(lines, "\n"))
}

func (s *settingsState) ensureVisible(height int) {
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
