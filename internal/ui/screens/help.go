package screens

import (
	"strings"

	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
)

// HelpBinding is one keyboard shortcut shown in the help popup and the docs.
// Group names the section the row belongs to; an empty group uses the screen
// title.
type HelpBinding struct {
	Keys        string
	Description string
	Group       string
}

// HelpProvider is implemented by screens that expose their own shortcuts. The
// root model shows the active screen's bindings under a separate heading.
type HelpProvider interface {
	Bindings() []HelpBinding
}

// HelpKeys formats the effective keys for a group of actions. A group shows the
// primary key of each action so related shortcuts fit on one help row; a single
// action lists every key.
func HelpKeys(m keymap.Map, screen string, actions ...string) string {
	parts := make([]string, 0, len(actions))
	for _, action := range actions {
		keys := m.Keys(screen, action)
		if len(actions) > 1 && len(keys) > 1 {
			keys = keys[:1]
		}
		display := make([]string, 0, len(keys))
		for _, key := range keys {
			display = append(display, keymap.DisplayKey(key))
		}
		parts = append(parts, strings.Join(display, " / "))
	}
	return strings.Join(parts, " / ")
}
