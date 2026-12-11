package ui

import (
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
)

// globalHelp lists the router shortcuts from the effective keymap.
func globalHelp(keys keymap.Map) []screens.HelpBinding {
	return []screens.HelpBinding{
		{Keys: screens.HelpKeys(keys, "global", "next_screen", "previous_screen"), Description: "next / previous screen"},
		{Keys: "1-7", Description: "jump to a screen"},
		{Keys: screens.HelpKeys(keys, "global", "help"), Description: "open / close help"},
		{Keys: screens.HelpKeys(keys, "global", "quit"), Description: "quit"},
	}
}
