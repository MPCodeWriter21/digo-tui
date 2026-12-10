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
