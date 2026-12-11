package theme

import (
	"strings"
	"testing"
)

func TestDefaultIsRegistered(t *testing.T) {
	got := Default()
	if got.Name == "" {
		t.Fatal("default palette has no name")
	}
	if _, ok := Get(got.Name); !ok {
		t.Fatalf("default palette %q is not registered", got.Name)
	}
}

func TestGetCaseInsensitive(t *testing.T) {
	got, ok := Get("DIGO-DARK")
	if !ok {
		t.Fatal("Get did not find the default palette")
	}
	if got.Name != Dark.Name {
		t.Fatalf("Get returned %q, want %q", got.Name, Dark.Name)
	}
}

func TestGetUnknown(t *testing.T) {
	if _, ok := Get("missing"); ok {
		t.Fatal("Get found an unknown palette")
	}
}

func TestListReturnsCopy(t *testing.T) {
	first := List()
	if len(first) == 0 {
		t.Fatal("List returned no palettes")
	}
	first[0].Name = "mutated"

	second := List()
	if second[0].Name == "mutated" {
		t.Fatal("List exposed the registry")
	}
}

func TestNames(t *testing.T) {
	names := Names()
	if len(names) != len(List()) {
		t.Fatalf("Names length = %d, want %d", len(names), len(List()))
	}
	if names[0] != Default().Name {
		t.Fatalf("Names[0] = %q, want %q", names[0], Default().Name)
	}
}

func TestNewStylesUsesPalette(t *testing.T) {
	styles := NewStyles(Dark)
	if styles.Palette.Name != Dark.Name {
		t.Fatalf("palette = %q, want %q", styles.Palette.Name, Dark.Name)
	}
}

// The popup covers the screen with its own lines, so it must not paint a
// background that differs from the rest of the UI.
func TestPopupDoesNotSetBackground(t *testing.T) {
	styles := NewStyles(Dark)
	if rendered := styles.Popup.Render("x"); strings.Contains(rendered, "48;") {
		t.Fatalf("popup sets a background: %q", rendered)
	}
}

func TestRegistryShipsLightAndFamousPalettes(t *testing.T) {
	names := Names()
	required := []string{
		"digo-dark", "digo-light", "catppuccin-mocha", "catppuccin-latte",
		"dracula", "nord", "gruvbox-dark", "gruvbox-light",
		"solarized-dark", "solarized-light", "tokyo-night", "one-dark", "monokai",
	}
	have := make(map[string]bool, len(names))
	for _, name := range names {
		have[name] = true
	}
	for _, name := range required {
		if !have[name] {
			t.Fatalf("missing palette %q in %v", name, names)
		}
	}
	for _, palette := range List() {
		colors := map[string]string{
			"background": string(palette.Background), "foreground": string(palette.Foreground),
			"accent": string(palette.Accent), "muted": string(palette.Muted),
			"border": string(palette.Border), "selection": string(palette.Selection),
			"selected": string(palette.Selected), "error": string(palette.Error),
			"success": string(palette.Success), "warning": string(palette.Warning),
		}
		for field, value := range colors {
			if !hexColor.MatchString(value) {
				t.Fatalf("palette %q %s = %q is not a hex color", palette.Name, field, value)
			}
		}
	}
}

func TestRegisterAppendsAndReplaces(t *testing.T) {
	custom := Palette{
		Name: "test-custom", Description: "test", Background: "#000000",
		Foreground: "#ffffff", Accent: "#123456", Muted: "#777777",
		Border: "#333333", Selection: "#222222", Selected: "#111111",
		Error: "#ff0000", Success: "#00ff00", Warning: "#ffff00",
	}
	Register(custom)
	got, ok := Get("test-custom")
	if !ok || got.Description != "test" {
		t.Fatalf("custom palette not registered: %+v ok=%v", got, ok)
	}

	replacement := custom
	replacement.Description = "replaced"
	Register(replacement)
	got, _ = Get("TEST-CUSTOM")
	if got.Description != "replaced" {
		t.Fatalf("replacement description = %q", got.Description)
	}
}
