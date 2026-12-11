package screens

import (
	"strings"
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

func TestCatalogOrder(t *testing.T) {
	want := []ID{Explorer, Overview, Duplicates, Temp, Stats, Settings, System}
	got := All()
	if len(got) != len(want) {
		t.Fatalf("catalogue length = %d, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("catalogue[%d] = %q, want %q", i, got[i].ID, id)
		}
		if got[i].Title == "" || got[i].Description == "" || len(got[i].Roadmap) == 0 {
			t.Fatalf("descriptor %q is incomplete", id)
		}
	}
}

func TestLookup(t *testing.T) {
	for _, descriptor := range All() {
		got, ok := Lookup(descriptor.ID)
		if !ok {
			t.Fatalf("Lookup(%q) failed", descriptor.ID)
		}
		if got.ID != descriptor.ID {
			t.Fatalf("Lookup(%q) = %q", descriptor.ID, got.ID)
		}
	}
	if _, ok := Lookup("missing"); ok {
		t.Fatal("Lookup found an unknown screen")
	}
}

func TestParseID(t *testing.T) {
	tests := []struct {
		input string
		want  ID
		ok    bool
	}{
		{input: "explorer", want: Explorer, ok: true},
		{input: "  Duplicates ", want: Duplicates, ok: true},
		{input: "TEMP", want: Temp, ok: true},
		{input: "settings", want: Settings, ok: true},
		{input: "nope", ok: false},
		{input: "", ok: false},
	}
	for _, test := range tests {
		got, ok := ParseID(test.input)
		if ok != test.ok {
			t.Fatalf("ParseID(%q) ok = %v, want %v", test.input, ok, test.ok)
		}
		if got != test.want {
			t.Fatalf("ParseID(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestFallback(t *testing.T) {
	if got := Fallback().ID; got != Explorer {
		t.Fatalf("Fallback = %q, want %q", got, Explorer)
	}
}

func TestPlaceholderView(t *testing.T) {
	screen := NewPlaceholder(All()[0])
	view := screen.View(theme.NewStyles(theme.Default()), 60, 20)
	if !strings.Contains(view, "Explorer") {
		t.Fatalf("view missing title:\n%s", view)
	}
	if !strings.Contains(view, "Coming in v1.") {
		t.Fatalf("view missing placeholder notice:\n%s", view)
	}
	if screen.Init() != nil {
		t.Fatal("placeholder Init returned a command")
	}
	next, cmd := screen.Update(nil)
	if next == nil || cmd != nil {
		t.Fatal("placeholder Update should return itself and no command")
	}
}

func TestPlaceholderTinyWidth(t *testing.T) {
	screen := NewPlaceholder(All()[0])
	view := screen.View(theme.NewStyles(theme.Default()), 1, 5)
	if view == "" {
		t.Fatal("placeholder rendered nothing at tiny width")
	}
}
