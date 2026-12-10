// Package theme defines Digo's color palettes and derived styles.
package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette is a named set of colors. Adding a theme means appending a Palette
// to the registry; no rendering code needs to change.
type Palette struct {
	Name        string
	Description string

	Background lipgloss.Color
	Foreground lipgloss.Color
	Accent     lipgloss.Color
	Muted      lipgloss.Color
	Border     lipgloss.Color
	Selection  lipgloss.Color
	Selected   lipgloss.Color
	Error      lipgloss.Color
	Success    lipgloss.Color
	Warning    lipgloss.Color
}

// Dark is the default fixed dark palette shipped with v1.
var Dark = Palette{
	Name:        "digo-dark",
	Description: "Default dark palette",
	Background:  lipgloss.Color("#0b1017"),
	Foreground:  lipgloss.Color("#d8e2ee"),
	Accent:      lipgloss.Color("#5cc8ff"),
	Muted:       lipgloss.Color("#7b8ca1"),
	Border:      lipgloss.Color("#2a3a4d"),
	Selection:   lipgloss.Color("#17324a"),
	Selected:    lipgloss.Color("#122535"),
	Error:       lipgloss.Color("#ff6b6b"),
	Success:     lipgloss.Color("#5fd38d"),
	Warning:     lipgloss.Color("#f2c14e"),
}

var registry = []Palette{Dark}

// List returns a copy of the registered palettes in display order.
func List() []Palette {
	out := make([]Palette, len(registry))
	copy(out, registry)
	return out
}

// Default returns the default palette.
func Default() Palette {
	return registry[0]
}

// Get looks up a palette by name, case-insensitively.
func Get(name string) (Palette, bool) {
	for _, palette := range registry {
		if strings.EqualFold(palette.Name, name) {
			return palette, true
		}
	}
	return Palette{}, false
}

// Names returns the registered palette names in display order.
func Names() []string {
	names := make([]string, len(registry))
	for i, palette := range registry {
		names[i] = palette.Name
	}
	return names
}
