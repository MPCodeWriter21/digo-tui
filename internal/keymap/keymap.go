// Package keymap stores the built-in key bindings and applies user overrides
// from the configuration file.
package keymap

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Binding is one configurable action for one screen.
type Binding struct {
	Action      string
	Description string
	// Defaults are the built-in keys, most specific first. The first entry is
	// the canonical key the screen switch dispatches on.
	Defaults []string
}

// Screen is one configurable keymap: the global router or a tab.
type Screen struct {
	Name     string
	Bindings []Binding
}

// screens lists every configurable screen in configuration order.
var screens = []Screen{
	{Name: "global", Bindings: []Binding{
		{Action: "next_screen", Description: "next screen", Defaults: []string{"tab"}},
		{Action: "previous_screen", Description: "previous screen", Defaults: []string{"shift+tab"}},
		{Action: "help", Description: "open or close help", Defaults: []string{"?"}},
		{Action: "quit", Description: "quit", Defaults: []string{"q", "ctrl+c"}},
	}},
	{Name: "explorer", Bindings: []Binding{
		{Action: "move_down", Description: "move down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "move up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "first entry", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "last entry", Defaults: []string{"G", "end"}},
		{Action: "open", Description: "open entry", Defaults: []string{"enter"}},
		{Action: "enter_dir", Description: "enter directory", Defaults: []string{"l", "right"}},
		{Action: "parent", Description: "go to parent", Defaults: []string{"h", "left", "backspace"}},
		{Action: "select", Description: "select entry", Defaults: []string{" "}},
		{Action: "select_all", Description: "select all", Defaults: []string{"A"}},
		{Action: "invert", Description: "invert selection", Defaults: []string{"I"}},
		{Action: "clear", Description: "clear selection", Defaults: []string{"esc"}},
		{Action: "filter", Description: "filter by name", Defaults: []string{"/"}},
		{Action: "find_name", Description: "find names", Defaults: []string{"f"}},
		{Action: "find_content", Description: "find contents", Defaults: []string{"c"}},
		{Action: "jump", Description: "jump to path", Defaults: []string{"J"}},
		{Action: "sizes", Description: "directory sizes", Defaults: []string{"z"}},
		{Action: "copy_path", Description: "copy path", Defaults: []string{"y"}},
		{Action: "copy_selected", Description: "copy selected paths", Defaults: []string{"Y"}},
		{Action: "reveal", Description: "reveal", Defaults: []string{"o"}},
		{Action: "analysis", Description: "analyze", Defaults: []string{"a"}},
		{Action: "overview", Description: "full overview", Defaults: []string{"O"}},
		{Action: "delete", Description: "delete selected", Defaults: []string{"d", "delete"}},
		{Action: "rename", Description: "batch rename", Defaults: []string{"n"}},
		{Action: "move", Description: "batch move", Defaults: []string{"v"}},
		{Action: "undo", Description: "undo batch", Defaults: []string{"u"}},
		{Action: "rename_file", Description: "rename file", Defaults: []string{"R", "f2"}},
		{Action: "new_folder", Description: "new folder", Defaults: []string{"N"}},
		{Action: "new_file", Description: "new file", Defaults: []string{"F"}},
		{Action: "edit", Description: "edit in $EDITOR", Defaults: []string{"e"}},
		{Action: "info", Description: "file info", Defaults: []string{"i"}},
		{Action: "terminal", Description: "open a shell here", Defaults: []string{"t"}},
		{Action: "terminal_focus", Description: "focus or detach the terminal", Defaults: []string{"ctrl+\\"}},
		{Action: "terminal_switch", Description: "list terminal sessions", Defaults: []string{"T"}},
		{Action: "terminal_minimize", Description: "minimize or restore the terminal", Defaults: []string{"M", "ctrl+`"}},
		{Action: "terminal_close", Description: "close the terminal", Defaults: []string{"D"}},
		{Action: "terminal_split", Description: "cycle terminal docking", Defaults: []string{"|"}},
		{Action: "copy_files", Description: "copy files", Defaults: []string{"C"}},
		{Action: "cut_files", Description: "cut files", Defaults: []string{"X"}},
		{Action: "paste", Description: "paste files", Defaults: []string{"P"}},
		{Action: "history_back", Description: "back in history", Defaults: []string{"["}},
		{Action: "history_forward", Description: "forward in history", Defaults: []string{"]"}},
		{Action: "home", Description: "home directory", Defaults: []string{"~"}},
		{Action: "hidden", Description: "toggle hidden", Defaults: []string{".", "H"}},
		{Action: "sort", Description: "cycle sort", Defaults: []string{"s"}},
		{Action: "reverse", Description: "reverse sort", Defaults: []string{"S"}},
		{Action: "refresh", Description: "reload", Defaults: []string{"r"}},
		{Action: "extend_up", Description: "extend up", Defaults: []string{"shift+up"}},
		{Action: "extend_down", Description: "extend down", Defaults: []string{"shift+down"}},
		{Action: "extend_home", Description: "extend to first", Defaults: []string{"shift+home"}},
		{Action: "extend_end", Description: "extend to last", Defaults: []string{"shift+end"}},
	}},
	{Name: "overview", Bindings: []Binding{
		{Action: "scan", Description: "run full analysis", Defaults: []string{"s"}},
		{Action: "cancel", Description: "cancel scan", Defaults: []string{"c"}},
		{Action: "refresh", Description: "rerun the analysis", Defaults: []string{"r"}},
		{Action: "activate", Description: "open section or file info", Defaults: []string{"enter"}},
		{Action: "move_down", Description: "move down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "move up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "first row", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "last row", Defaults: []string{"G", "end"}},
	}},
	{Name: "duplicates", Bindings: []Binding{
		{Action: "scan", Description: "start scan", Defaults: []string{"enter", "s"}},
		{Action: "cancel", Description: "cancel scan", Defaults: []string{"c"}},
		{Action: "min_size", Description: "minimum size", Defaults: []string{"m", "min"}},
		{Action: "rules", Description: "edit duplicate rules", Defaults: []string{"R"}},
		{Action: "scope", Description: "files / directories / both", Defaults: []string{"T"}},
		{Action: "select_one_copy", Description: "select one copy per group", Defaults: []string{"D"}},
		{Action: "select_all_but_newest", Description: "select all but newest", Defaults: []string{"N"}},
		{Action: "move_down", Description: "move down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "move up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "first row", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "last row", Defaults: []string{"G", "end"}},
		{Action: "select", Description: "select item", Defaults: []string{" "}},
		{Action: "select_all", Description: "select all", Defaults: []string{"A"}},
		{Action: "clear", Description: "clear selection", Defaults: []string{"esc"}},
		{Action: "copy_path", Description: "copy path", Defaults: []string{"y"}},
		{Action: "copy_selected", Description: "copy selected paths", Defaults: []string{"Y"}},
		{Action: "reveal", Description: "reveal", Defaults: []string{"o"}},
		{Action: "info", Description: "file info", Defaults: []string{"i"}},
		{Action: "next_group", Description: "next group", Defaults: []string{"J"}},
		{Action: "previous_group", Description: "previous group", Defaults: []string{"K"}},
		{Action: "delete", Description: "delete selected", Defaults: []string{"d", "delete"}},
		{Action: "rename", Description: "batch rename", Defaults: []string{"n"}},
		{Action: "move", Description: "batch move", Defaults: []string{"v"}},
		{Action: "undo", Description: "undo last batch", Defaults: []string{"u"}},
	}},
	{Name: "temp", Bindings: []Binding{
		{Action: "scan", Description: "start scan", Defaults: []string{"enter", "s"}},
		{Action: "cancel", Description: "cancel scan", Defaults: []string{"c"}},
		{Action: "move_down", Description: "move down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "move up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "first row", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "last row", Defaults: []string{"G", "end"}},
		{Action: "select", Description: "select item", Defaults: []string{" "}},
		{Action: "select_all", Description: "select all", Defaults: []string{"A"}},
		{Action: "clear", Description: "clear selection", Defaults: []string{"esc"}},
		{Action: "copy_path", Description: "copy path", Defaults: []string{"y"}},
		{Action: "copy_selected", Description: "copy selected paths", Defaults: []string{"Y"}},
		{Action: "reveal", Description: "reveal", Defaults: []string{"o"}},
		{Action: "info", Description: "file info", Defaults: []string{"i"}},
		{Action: "next_group", Description: "next group", Defaults: []string{"J"}},
		{Action: "previous_group", Description: "previous group", Defaults: []string{"K"}},
		{Action: "delete", Description: "delete selected", Defaults: []string{"d", "delete"}},
		{Action: "rename", Description: "batch rename", Defaults: []string{"n"}},
		{Action: "move", Description: "batch move", Defaults: []string{"v"}},
		{Action: "undo", Description: "undo last batch", Defaults: []string{"u"}},
	}},
	{Name: "stats", Bindings: []Binding{
		{Action: "scan", Description: "start scan", Defaults: []string{"enter", "s"}},
		{Action: "cancel", Description: "cancel scan", Defaults: []string{"c"}},
		{Action: "toggle_tree", Description: "toggle tree scan", Defaults: []string{"t"}},
		{Action: "sort_by", Description: "sort by count or size", Defaults: []string{"b"}},
		{Action: "move_down", Description: "move down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "move up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "first row", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "last row", Defaults: []string{"G", "end"}},
	}},
	{Name: "settings", Bindings: []Binding{
		{Action: "move_down", Description: "move down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "move up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "first field", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "last field", Defaults: []string{"G", "end"}},
		{Action: "activate", Description: "edit or cycle", Defaults: []string{"enter"}},
		{Action: "toggle", Description: "toggle a boolean", Defaults: []string{" "}},
		{Action: "decrease", Description: "decrease or cycle back", Defaults: []string{"left"}},
		{Action: "increase", Description: "increase or cycle", Defaults: []string{"right"}},
		{Action: "save", Description: "validate and save", Defaults: []string{"s"}},
		{Action: "defaults", Description: "load defaults", Defaults: []string{"r"}},
		{Action: "revert", Description: "revert changes", Defaults: []string{"esc"}},
		{Action: "edit_file", Description: "open the config in $EDITOR", Defaults: []string{"E"}},
	}},
	{Name: "system", Bindings: []Binding{
		{Action: "refresh", Description: "refresh inventory", Defaults: []string{"r", "R"}},
		{Action: "move_down", Description: "scroll down", Defaults: []string{"j", "down"}},
		{Action: "move_up", Description: "scroll up", Defaults: []string{"k", "up"}},
		{Action: "first", Description: "top", Defaults: []string{"g", "home"}},
		{Action: "last", Description: "bottom", Defaults: []string{"G", "end"}},
		{Action: "page_down", Description: "page down", Defaults: []string{"pgdown"}},
		{Action: "page_up", Description: "page up", Defaults: []string{"pgup"}},
	}},
}

// Unbound is returned by Resolve for a key that is a built-in default but is
// not bound in the effective map. It never matches a screen switch case.
const Unbound = "\x00"

// Map is an effective keymap. The zero value uses the built-in defaults.
type Map struct {
	screens   map[string]map[string][]string
	index     map[string]map[string]string
	overrides int
}

// Default returns the built-in keymap.
func Default() Map {
	built := Map{
		screens: make(map[string]map[string][]string, len(screens)),
		index:   make(map[string]map[string]string, len(screens)),
	}
	for _, screen := range screens {
		built.screens[screen.Name] = make(map[string][]string, len(screen.Bindings))
		built.index[screen.Name] = make(map[string]string, len(screen.Bindings))
		for _, binding := range screen.Bindings {
			keys := append([]string(nil), binding.Defaults...)
			built.screens[screen.Name][binding.Action] = keys
		}
		built.reindex(screen.Name)
	}
	return built
}

// Build applies overrides on top of the defaults. A nil or empty override map
// returns the defaults. Unknown screens and actions, invalid key names, empty
// binding lists, duplicate keys, and keys reserved by the global router are
// rejected.
func Build(overrides map[string]map[string][]string) (Map, error) {
	built := Default()
	if len(overrides) == 0 {
		return built, nil
	}

	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		actions := overrides[name]
		screen, ok := findScreen(name)
		if !ok {
			return Map{}, fmt.Errorf("keys.%s: unknown screen; valid screens are %s", name, screenNames())
		}
		actionNames := make([]string, 0, len(actions))
		for action := range actions {
			actionNames = append(actionNames, action)
		}
		sort.Strings(actionNames)
		for _, action := range actionNames {
			keys := actions[action]
			if _, ok := findBinding(screen, action); !ok {
				return Map{}, fmt.Errorf("keys.%s.%s: unknown action; see docs/KEYBINDINGS.md", name, action)
			}
			if len(keys) == 0 {
				return Map{}, fmt.Errorf("keys.%s.%s: at least one key is required", name, action)
			}
			normalized := make([]string, 0, len(keys))
			seen := make(map[string]struct{}, len(keys))
			for _, key := range keys {
				value, err := Normalize(key)
				if err != nil {
					return Map{}, fmt.Errorf("keys.%s.%s: %w", name, action, err)
				}
				if _, duplicate := seen[value]; duplicate {
					return Map{}, fmt.Errorf("keys.%s.%s: key %q is listed twice", name, action, DisplayKey(value))
				}
				seen[value] = struct{}{}
				normalized = append(normalized, value)
			}
			built.screens[name][action] = normalized
			built.overrides++
			built.reindex(name)
		}
	}

	if err := built.validate(); err != nil {
		return Map{}, err
	}
	return built, nil
}

// validate rejects collisions inside a screen and keys the global router owns.
func (m Map) validate() error {
	globalOwners := make(map[string]string)
	for _, binding := range screenByName("global").Bindings {
		for _, key := range m.screens["global"][binding.Action] {
			globalOwners[key] = binding.Action
		}
	}
	for _, screen := range screens {
		effective := m.screens[screen.Name]
		owners := make(map[string]string, len(effective))
		for _, binding := range screen.Bindings {
			for _, key := range effective[binding.Action] {
				if previous, clash := owners[key]; clash && previous != binding.Action {
					return fmt.Errorf("keys.%s.%s: key %q conflicts with keys.%s.%s",
						screen.Name, binding.Action, DisplayKey(key), screen.Name, previous)
				}
				owners[key] = binding.Action
				if screen.Name == "global" {
					continue
				}
				if action, reserved := globalOwners[key]; reserved {
					return fmt.Errorf("keys.%s.%s: key %q is reserved by keys.global.%s",
						screen.Name, binding.Action, DisplayKey(key), action)
				}
				if isDigit(key) {
					return fmt.Errorf("keys.%s.%s: key %q is reserved for jumping between tabs",
						screen.Name, binding.Action, key)
				}
			}
		}
	}
	return nil
}

// reindex rebuilds the key to canonical lookup for one screen. The canonical
// token is the action's first built-in key; it never changes when the user
// rebinds the action, so screen switches keep dispatching on a stable value.
func (m *Map) reindex(screen string) {
	declared := screenByName(screen)
	index := make(map[string]string, len(m.screens[screen]))
	for _, binding := range declared.Bindings {
		if len(binding.Defaults) == 0 {
			continue
		}
		canonical := binding.Defaults[0]
		for _, key := range m.screens[screen][binding.Action] {
			index[key] = canonical
		}
	}
	m.index[screen] = index
}

// Resolve maps a pressed key to the canonical key for its action. Keys that are
// built-in defaults but unbound by the effective map return Unbound, so
// removed defaults stop working. Unknown keys, such as modal text input, pass
// through unchanged.
func (m Map) Resolve(screen, key string) string {
	if effective, ok := m.index[screen]; ok {
		if canonical, ok := effective[key]; ok {
			return canonical
		}
	}
	if m.screens == nil {
		// Zero value: the built-in defaults are the effective map.
		if canonical, ok := defaultCanonical(screen, key); ok {
			return canonical
		}
		return key
	}
	if isDefaultKey(screen, key) {
		return Unbound
	}
	return key
}

// Keys returns the effective keys for one action, in configuration order.
func (m Map) Keys(screen, action string) []string {
	if effective, ok := m.screens[screen]; ok {
		if keys, ok := effective[action]; ok {
			return append([]string(nil), keys...)
		}
	}
	if binding, ok := findBindingByScreen(screen, action); ok {
		return append([]string(nil), binding.Defaults...)
	}
	return nil
}

// Bindings returns the effective bindings for one screen.
func (m Map) Bindings(screen string) []Binding {
	declared, ok := findScreen(screen)
	if !ok {
		return nil
	}
	effective := m.screens[screen]
	result := make([]Binding, 0, len(declared.Bindings))
	for _, binding := range declared.Bindings {
		keys := binding.Defaults
		if effective != nil {
			if configured, ok := effective[binding.Action]; ok {
				keys = configured
			}
		}
		result = append(result, Binding{
			Action:      binding.Action,
			Description: binding.Description,
			Defaults:    append([]string(nil), keys...),
		})
	}
	return result
}

// Overrides reports how many actions were replaced by the configuration.
func (m Map) Overrides() int { return m.overrides }

// Screens lists the configurable screen names.
func Screens() []string {
	names := make([]string, 0, len(screens))
	for _, screen := range screens {
		names = append(names, screen.Name)
	}
	return names
}

// Normalize validates one key name and returns the form Bubble Tea uses in
// KeyMsg.String. "space" is accepted as a friendly alias for " ".
func Normalize(key string) (string, error) {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return "", fmt.Errorf("key %q is empty", key)
	}
	if trimmed == "space" {
		return " ", nil
	}
	if validKeyName(trimmed) {
		return trimmed, nil
	}
	for _, prefix := range []string{"ctrl+", "alt+", "shift+"} {
		if strings.HasPrefix(trimmed, prefix) {
			rest := strings.TrimPrefix(trimmed, prefix)
			if validKeyName(rest) && rest != " " {
				return trimmed, nil
			}
			break
		}
	}
	return "", fmt.Errorf("key %q is not a valid key name", key)
}

// validKeyName reports whether name is a special key or a single rune.
func validKeyName(name string) bool {
	if _, ok := namedKeys[name]; ok {
		return true
	}
	return utf8.RuneCountInString(name) == 1
}

var namedKeys = map[string]struct{}{
	"enter": {}, "esc": {}, "tab": {}, "backspace": {}, "delete": {},
	"insert": {}, "home": {}, "end": {}, "pgup": {}, "pgdown": {},
	"up": {}, "down": {}, "left": {}, "right": {}, "shift+tab": {},
	"f1": {}, "f2": {}, "f3": {}, "f4": {}, "f5": {}, "f6": {},
	"f7": {}, "f8": {}, "f9": {}, "f10": {}, "f11": {}, "f12": {},
	"f13": {}, "f14": {}, "f15": {}, "f16": {}, "f17": {}, "f18": {},
	"f19": {}, "f20": {},
}

// DisplayKey formats a key for help and error messages.
func DisplayKey(key string) string {
	if key == " " {
		return "space"
	}
	return key
}

func findScreen(name string) (Screen, bool) {
	for _, screen := range screens {
		if screen.Name == name {
			return screen, true
		}
	}
	return Screen{}, false
}

func screenByName(name string) Screen {
	screen, _ := findScreen(name)
	return screen
}

func findBinding(screen Screen, action string) (Binding, bool) {
	for _, binding := range screen.Bindings {
		if binding.Action == action {
			return binding, true
		}
	}
	return Binding{}, false
}

func findBindingByScreen(screen, action string) (Binding, bool) {
	declared, ok := findScreen(screen)
	if !ok {
		return Binding{}, false
	}
	return findBinding(declared, action)
}

func isDefaultKey(screen, key string) bool {
	declared, ok := findScreen(screen)
	if !ok {
		return false
	}
	for _, binding := range declared.Bindings {
		for _, candidate := range binding.Defaults {
			if candidate == key {
				return true
			}
		}
	}
	return false
}

func isDigit(key string) bool {
	return len(key) == 1 && key[0] >= '1' && key[0] <= '9'
}

func defaultCanonical(screen, key string) (string, bool) {
	declared, ok := findScreen(screen)
	if !ok {
		return "", false
	}
	for _, binding := range declared.Bindings {
		for _, candidate := range binding.Defaults {
			if candidate == key {
				return binding.Defaults[0], true
			}
		}
	}
	return "", false
}

func screenNames() string {
	names := Screens()
	return strings.Join(names, ", ")
}
