package overlay

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestCenterPlacesBoxInTheMiddle(t *testing.T) {
	base := "one\ntwo\nthree\nfour\nfive"
	box := "[BOX]"

	got := Center(base, box, 11, 5)
	lines := strings.Split(got, "\n")
	if len(lines) != 5 {
		t.Fatalf("height = %d, want 5", len(lines))
	}
	for i, line := range lines {
		if width := lipgloss.Width(line); width != 11 {
			t.Fatalf("line %d width = %d, want 11: %q", i, width, line)
		}
	}
	if !strings.Contains(lines[2], "[BOX]") {
		t.Fatalf("box missing from the middle line: %q", lines[2])
	}
	if index := strings.Index(lines[2], "[BOX]"); index != 3 {
		t.Fatalf("box starts at %d, want 3: %q", index, lines[2])
	}
}

func TestCenterKeepsBaseAroundPopup(t *testing.T) {
	base := "left edge .......... right edge"
	got := Center(base, "[X]", 31, 1)
	if !strings.Contains(got, "left edge") || !strings.Contains(got, "right edge") {
		t.Fatalf("base text was lost: %q", got)
	}
	if !strings.Contains(got, "[X]") {
		t.Fatalf("popup missing: %q", got)
	}
}

func TestCenterHandlesANSIWidth(t *testing.T) {
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000"))
	base := red.Render("red text here") + "\nsecond line"
	popup := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Render("ok")

	got := Center(base, popup, 20, 3)
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("height = %d, want 3", len(lines))
	}
	for i, line := range lines {
		if width := lipgloss.Width(line); width != 20 {
			t.Fatalf("line %d width = %d, want 20: %q", i, width, line)
		}
	}
	if !strings.Contains(ansi.Strip(got), "red") {
		t.Fatalf("base text was lost: %q", got)
	}
}
