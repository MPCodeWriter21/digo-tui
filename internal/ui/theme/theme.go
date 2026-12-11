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

// Light is the default light palette.
var Light = Palette{
	Name:        "digo-light",
	Description: "Default light palette",
	Background:  lipgloss.Color("#f7f9fc"),
	Foreground:  lipgloss.Color("#1d2836"),
	Accent:      lipgloss.Color("#0b6bcb"),
	Muted:       lipgloss.Color("#5b6b80"),
	Border:      lipgloss.Color("#cfd9e6"),
	Selection:   lipgloss.Color("#dcebff"),
	Selected:    lipgloss.Color("#cfe3ff"),
	Error:       lipgloss.Color("#c0362c"),
	Success:     lipgloss.Color("#1f7a4d"),
	Warning:     lipgloss.Color("#9a6700"),
}

// CatppuccinMocha is the Catppuccin dark flavor.
var CatppuccinMocha = Palette{
	Name:        "catppuccin-mocha",
	Description: "Catppuccin Mocha (dark)",
	Background:  lipgloss.Color("#1e1e2e"),
	Foreground:  lipgloss.Color("#cdd6f4"),
	Accent:      lipgloss.Color("#89b4fa"),
	Muted:       lipgloss.Color("#7f849c"),
	Border:      lipgloss.Color("#45475a"),
	Selection:   lipgloss.Color("#313244"),
	Selected:    lipgloss.Color("#292a3d"),
	Error:       lipgloss.Color("#f38ba8"),
	Success:     lipgloss.Color("#a6e3a1"),
	Warning:     lipgloss.Color("#f9e2af"),
}

// CatppuccinLatte is the Catppuccin light flavor.
var CatppuccinLatte = Palette{
	Name:        "catppuccin-latte",
	Description: "Catppuccin Latte (light)",
	Background:  lipgloss.Color("#eff1f5"),
	Foreground:  lipgloss.Color("#4c4f69"),
	Accent:      lipgloss.Color("#1e66f5"),
	Muted:       lipgloss.Color("#8c8fa1"),
	Border:      lipgloss.Color("#ccd0da"),
	Selection:   lipgloss.Color("#dce0e8"),
	Selected:    lipgloss.Color("#e6e9ef"),
	Error:       lipgloss.Color("#d20f39"),
	Success:     lipgloss.Color("#40a02b"),
	Warning:     lipgloss.Color("#df8e1d"),
}

// Dracula is the Dracula palette.
var Dracula = Palette{
	Name:        "dracula",
	Description: "Dracula (dark)",
	Background:  lipgloss.Color("#282a36"),
	Foreground:  lipgloss.Color("#f8f8f2"),
	Accent:      lipgloss.Color("#bd93f9"),
	Muted:       lipgloss.Color("#6272a4"),
	Border:      lipgloss.Color("#44475a"),
	Selection:   lipgloss.Color("#44475a"),
	Selected:    lipgloss.Color("#383a4a"),
	Error:       lipgloss.Color("#ff5555"),
	Success:     lipgloss.Color("#50fa7b"),
	Warning:     lipgloss.Color("#f1fa8c"),
}

// Nord is the Nord palette.
var Nord = Palette{
	Name:        "nord",
	Description: "Nord (dark)",
	Background:  lipgloss.Color("#2e3440"),
	Foreground:  lipgloss.Color("#d8dee9"),
	Accent:      lipgloss.Color("#88c0d0"),
	Muted:       lipgloss.Color("#616e88"),
	Border:      lipgloss.Color("#434c5e"),
	Selection:   lipgloss.Color("#3b4252"),
	Selected:    lipgloss.Color("#434c5e"),
	Error:       lipgloss.Color("#bf616a"),
	Success:     lipgloss.Color("#a3be8c"),
	Warning:     lipgloss.Color("#ebcb8b"),
}

// GruvboxDark is the Gruvbox dark palette.
var GruvboxDark = Palette{
	Name:        "gruvbox-dark",
	Description: "Gruvbox (dark)",
	Background:  lipgloss.Color("#282828"),
	Foreground:  lipgloss.Color("#ebdbb2"),
	Accent:      lipgloss.Color("#83a598"),
	Muted:       lipgloss.Color("#928374"),
	Border:      lipgloss.Color("#3c3836"),
	Selection:   lipgloss.Color("#3c3836"),
	Selected:    lipgloss.Color("#504945"),
	Error:       lipgloss.Color("#fb4934"),
	Success:     lipgloss.Color("#b8bb26"),
	Warning:     lipgloss.Color("#fabd2f"),
}

// GruvboxLight is the Gruvbox light palette.
var GruvboxLight = Palette{
	Name:        "gruvbox-light",
	Description: "Gruvbox (light)",
	Background:  lipgloss.Color("#fbf1c7"),
	Foreground:  lipgloss.Color("#3c3836"),
	Accent:      lipgloss.Color("#076678"),
	Muted:       lipgloss.Color("#928374"),
	Border:      lipgloss.Color("#d5c4a1"),
	Selection:   lipgloss.Color("#ebdbb2"),
	Selected:    lipgloss.Color("#e0d5b0"),
	Error:       lipgloss.Color("#9d0006"),
	Success:     lipgloss.Color("#79740e"),
	Warning:     lipgloss.Color("#b57614"),
}

// SolarizedDark is the Solarized dark palette.
var SolarizedDark = Palette{
	Name:        "solarized-dark",
	Description: "Solarized (dark)",
	Background:  lipgloss.Color("#002b36"),
	Foreground:  lipgloss.Color("#839496"),
	Accent:      lipgloss.Color("#268bd2"),
	Muted:       lipgloss.Color("#586e75"),
	Border:      lipgloss.Color("#073642"),
	Selection:   lipgloss.Color("#073642"),
	Selected:    lipgloss.Color("#0a3f4d"),
	Error:       lipgloss.Color("#dc322f"),
	Success:     lipgloss.Color("#859900"),
	Warning:     lipgloss.Color("#b58900"),
}

// SolarizedLight is the Solarized light palette.
var SolarizedLight = Palette{
	Name:        "solarized-light",
	Description: "Solarized (light)",
	Background:  lipgloss.Color("#fdf6e3"),
	Foreground:  lipgloss.Color("#657b83"),
	Accent:      lipgloss.Color("#268bd2"),
	Muted:       lipgloss.Color("#93a1a1"),
	Border:      lipgloss.Color("#eee8d5"),
	Selection:   lipgloss.Color("#eee8d5"),
	Selected:    lipgloss.Color("#e6dfc8"),
	Error:       lipgloss.Color("#dc322f"),
	Success:     lipgloss.Color("#859900"),
	Warning:     lipgloss.Color("#b58900"),
}

// TokyoNight is the Tokyo Night palette.
var TokyoNight = Palette{
	Name:        "tokyo-night",
	Description: "Tokyo Night (dark)",
	Background:  lipgloss.Color("#1a1b26"),
	Foreground:  lipgloss.Color("#c0caf5"),
	Accent:      lipgloss.Color("#7aa2f7"),
	Muted:       lipgloss.Color("#565f89"),
	Border:      lipgloss.Color("#292e42"),
	Selection:   lipgloss.Color("#292e42"),
	Selected:    lipgloss.Color("#33467c"),
	Error:       lipgloss.Color("#f7768e"),
	Success:     lipgloss.Color("#9ece6a"),
	Warning:     lipgloss.Color("#e0af68"),
}

// OneDark is the Atom One Dark palette.
var OneDark = Palette{
	Name:        "one-dark",
	Description: "Atom One Dark",
	Background:  lipgloss.Color("#282c34"),
	Foreground:  lipgloss.Color("#abb2bf"),
	Accent:      lipgloss.Color("#61afef"),
	Muted:       lipgloss.Color("#5c6370"),
	Border:      lipgloss.Color("#3e4451"),
	Selection:   lipgloss.Color("#3e4451"),
	Selected:    lipgloss.Color("#474e5d"),
	Error:       lipgloss.Color("#e06c75"),
	Success:     lipgloss.Color("#98c379"),
	Warning:     lipgloss.Color("#e5c07b"),
}

// Monokai is the Monokai palette.
var Monokai = Palette{
	Name:        "monokai",
	Description: "Monokai (dark)",
	Background:  lipgloss.Color("#272822"),
	Foreground:  lipgloss.Color("#f8f8f2"),
	Accent:      lipgloss.Color("#66d9ef"),
	Muted:       lipgloss.Color("#75715e"),
	Border:      lipgloss.Color("#49483e"),
	Selection:   lipgloss.Color("#49483e"),
	Selected:    lipgloss.Color("#57574a"),
	Error:       lipgloss.Color("#f92672"),
	Success:     lipgloss.Color("#a6e22e"),
	Warning:     lipgloss.Color("#e6db74"),
}

var registry = []Palette{
	Dark,
	Light,
	CatppuccinMocha,
	CatppuccinLatte,
	Dracula,
	Nord,
	GruvboxDark,
	GruvboxLight,
	SolarizedDark,
	SolarizedLight,
	TokyoNight,
	OneDark,
	Monokai,
}

// Register adds custom palettes. A palette whose name matches a registered one
// replaces it, so a user file can tune a built-in theme.
func Register(palettes ...Palette) {
	for _, palette := range palettes {
		replaced := false
		for index := range registry {
			if strings.EqualFold(registry[index].Name, palette.Name) {
				registry[index] = palette
				replaced = true
				break
			}
		}
		if !replaced {
			registry = append(registry, palette)
		}
	}
}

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
