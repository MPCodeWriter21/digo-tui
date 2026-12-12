// Package screens defines the screens shown in the top tab bar.
package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// ID identifies a screen and matches the start_screen config value.
type ID string

const (
	Explorer   ID = "explorer"
	Overview   ID = "overview"
	Duplicates ID = "duplicates"
	Temp       ID = "temp"
	Stats      ID = "stats"
	Settings   ID = "settings"
	System     ID = "system"
)

// Descriptor describes a screen in the tab catalogue.
type Descriptor struct {
	ID          ID
	Title       string
	Description string
	Roadmap     []string
}

// Screen is implemented by every tab. The router owns nothing else.
type Screen interface {
	Init() tea.Cmd
	Update(tea.Msg) (Screen, tea.Cmd)
	View(styles theme.Styles, width, height int) string
}

// InputCapturer is implemented by screens that read raw text in a modal. The
// router must route printable keys to them instead of treating the keys as tab
// shortcuts.
type InputCapturer interface {
	CapturesTextInput() bool
}

// KeyCapturer is implemented by screens that forward every key to a child
// process, such as an embedded terminal. While it reports true the router skips
// the global quit, help, tab, and digit bindings.
type KeyCapturer interface {
	CapturesAllKeys() bool
}

var catalog = []Descriptor{
	{
		ID:          Explorer,
		Title:       "Explorer",
		Description: "Browse, sort, and inspect the files on your disk.",
		Roadmap: []string{
			"Directory listing with size, modified time, and type",
			"Vim and arrow navigation with sort controls",
			"Hidden-file toggle and permission-safe errors",
			"Delete selected entries through the trash",
		},
	},
	{
		ID:          Overview,
		Title:       "Overview",
		Description: "Run every analyzer and see one summary of the directory.",
		Roadmap: []string{
			"One scan for totals, file types, duplicates, temp items, and special directories",
			"Largest files with direct file info",
			"Section links into the detailed tabs",
			"Shared progress and one cancel action",
		},
	},
	{
		ID:          Duplicates,
		Title:       "Duplicates",
		Description: "Find duplicate files with configurable matching strategies.",
		Roadmap: []string{
			"Size plus first and last sample bytes (default)",
			"Full SHA-256 hash, full-bytes, and name matching",
			"Groups with wasted-space totals",
			"Safe deletion of selected duplicates",
		},
	},
	{
		ID:          Temp,
		Title:       "Temp files",
		Description: "Find temp files, empty entries, and broken symlinks.",
		Roadmap: []string{
			"Built-in patterns for temp, backup, and editor files",
			"User-defined include patterns",
			"Empty files and directories",
			"Broken symlinks on supported platforms",
			"Bulk deletion through the trash",
		},
	},
	{
		ID:          Stats,
		Title:       "Statistics",
		Description: "See what takes space, grouped by file type.",
		Roadmap: []string{
			"Percentages by file count and total size",
			"Whole-tree and current-directory scopes",
			"Filter-aware aggregation",
			"Terminal-sized tables and bars",
		},
	},
	{
		ID:          Settings,
		Title:       "Settings",
		Description: "View and edit the Digo configuration.",
		Roadmap: []string{
			"Theme selection and start screen",
			"Duplicate strategies, media options, sample and minimum sizes",
			"Scan workers, depth, temp patterns, and trash behaviour",
			"Save, defaults reset, and revert with inline validation",
		},
	},
	{
		ID:          System,
		Title:       "System",
		Description: "Read-only hardware and disk inventory.",
		Roadmap: []string{
			"Host, CPU, memory, GPU, disk, and network details",
			"Platform-specific fields with graceful fallbacks",
			"Asynchronous collection and refresh",
			"Temperatures and SMART health when exposed without extra privileges",
		},
	},
}

// All returns a copy of the tab catalogue in display order.
func All() []Descriptor {
	out := make([]Descriptor, len(catalog))
	copy(out, catalog)
	return out
}

// Lookup returns the descriptor for id.
func Lookup(id ID) (Descriptor, bool) {
	for _, descriptor := range catalog {
		if descriptor.ID == id {
			return descriptor, true
		}
	}
	return Descriptor{}, false
}

// ParseID normalises a config value into a screen ID.
func ParseID(value string) (ID, bool) {
	id := ID(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := Lookup(id); !ok {
		return "", false
	}
	return id, true
}

// Fallback is the screen used when config names an unknown screen.
func Fallback() Descriptor {
	return catalog[0]
}
