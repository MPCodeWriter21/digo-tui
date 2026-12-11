package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
)

func mouseClick(x, y int) tea.MouseMsg {
	return tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y}
}

func mouseWheel(x, y int, down bool) tea.MouseMsg {
	button := tea.MouseButtonWheelUp
	if down {
		button = tea.MouseButtonWheelDown
	}
	return tea.MouseMsg{Action: tea.MouseActionPress, Button: button, X: x, Y: y}
}

func TestTabHitFullBar(t *testing.T) {
	catalog := screens.All()
	spans, compact := tabSpans(catalog, 200)
	if compact {
		t.Fatal("wide bar fell back to compact")
	}
	if len(spans) != len(catalog) {
		t.Fatalf("spans = %d, want %d", len(spans), len(catalog))
	}
	index, compact, ok := tabHit(catalog, 200, spans[3].start, 0)
	if !ok || compact || index != 3 {
		t.Fatalf("hit = %d compact=%v ok=%v", index, compact, ok)
	}
	if _, _, ok := tabHit(catalog, 200, spans[0].end, 0); ok {
		t.Fatal("separator counted as a tab")
	}
}

func TestTabSpansMatchRenderedCells(t *testing.T) {
	model := testModel()
	visible := ansi.Strip(model.renderTabs())
	width := model.width

	// Walk the styled tab cells exactly as the bar lays them out. A separator
	// cell belongs to no tab, so a click there must miss.
	owner := make([]int, 0, len(visible))
	for index, descriptor := range model.catalog {
		if index > 0 && len(owner) < width {
			owner = append(owner, -1)
		}
		for cell := 0; cell < tabCellWidth(descriptor.Title) && len(owner) < width; cell++ {
			owner = append(owner, index)
		}
	}
	if len(owner) != len([]rune(visible)) {
		t.Fatalf("tab math width %d, rendered width %d", len(owner), len([]rune(visible)))
	}
	for x := 0; x < width; x++ {
		got, compact, ok := tabHit(model.catalog, width, x, 0)
		if compact {
			t.Fatalf("width %d unexpectedly compact", width)
		}
		want := -1
		if x < len(owner) {
			want = owner[x]
		}
		if want < 0 {
			if ok {
				t.Fatalf("separator cell %d hit tab %d", x, got)
			}
			continue
		}
		if !ok || got != want {
			t.Fatalf("cell %d hit %d ok=%v, want %d", x, got, ok, want)
		}
	}
}

func TestTabClickOnTempFilesOpensTemp(t *testing.T) {
	model := testModel()
	visible := ansi.Strip(model.renderTabs())
	position := strings.Index(visible, "files")
	if position < 0 {
		t.Fatalf("tab bar has no Temp files label: %q", visible)
	}
	updated, _ := model.Update(mouseClick(position, tabRow))
	model = updated.(Model)
	if got := model.activeID(); got != screens.Temp {
		t.Fatalf("clicking the Temp files label opened %q", got)
	}
}

func TestTabHitCompactBar(t *testing.T) {
	catalog := screens.All()
	if _, compact := tabSpans(catalog, 10); !compact {
		t.Fatal("narrow bar did not go compact")
	}
	index, compact, ok := tabHit(catalog, 10, 3, 2)
	if !ok || !compact || index != 2 {
		t.Fatalf("compact hit = %d compact=%v ok=%v", index, compact, ok)
	}
}

func TestContentPointMapping(t *testing.T) {
	model := testModel()
	x, y, ok := model.contentPoint(5, 7)
	if !ok || x != 4 || y != 4 {
		t.Fatalf("point = %d,%d ok=%v", x, y, ok)
	}
	if _, _, ok := model.contentPoint(5, 2); ok {
		t.Fatal("separator mapped into content")
	}
	if _, _, ok := model.contentPoint(5, model.height-1); ok {
		t.Fatal("footer mapped into content")
	}
}

func TestMouseTabClickActivates(t *testing.T) {
	model := testModel()
	spans, compact := tabSpans(model.catalog, model.width)
	if compact {
		t.Fatalf("width %d compact", model.width)
	}
	updated, _ := model.Update(mouseClick(spans[2].start, tabRow))
	model = updated.(Model)
	if model.active != 2 {
		t.Fatalf("active = %d, want 2", model.active)
	}
}

func TestMouseWheelOverTabsCycles(t *testing.T) {
	model := testModel()
	start := model.active
	updated, _ := model.Update(mouseWheel(0, tabRow, true))
	model = updated.(Model)
	if model.active != (start+1)%len(model.catalog) {
		t.Fatalf("active = %d, want %d", model.active, (start+1)%len(model.catalog))
	}
}

func TestMouseDisabledIgnoresClicks(t *testing.T) {
	model := New(Options{StartScreen: screens.Explorer, DisableMouse: true})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model = updated.(Model)
	spans, _ := tabSpans(model.catalog, model.width)
	updated, _ = model.Update(mouseClick(spans[3].start, tabRow))
	model = updated.(Model)
	if model.active != 0 {
		t.Fatalf("disabled mouse changed active tab to %d", model.active)
	}
}

func TestHelpClickOutsideCloses(t *testing.T) {
	model := testModel()
	updated, _ := model.Update(runeMessage('?'))
	model = updated.(Model)
	if !model.showHelp {
		t.Fatal("help did not open")
	}
	updated, _ = model.Update(mouseClick(1, contentTop))
	model = updated.(Model)
	if model.showHelp {
		t.Fatal("click outside the help box did not close it")
	}
}

func TestHelpClickInsideStays(t *testing.T) {
	model := testModel()
	updated, _ := model.Update(runeMessage('?'))
	model = updated.(Model)
	width := maxInt(1, model.width-2)
	height := model.height - contentChrome
	box := model.renderHelp(width, height)
	bounds := overlay.Bounds(box, width, height)
	updated, _ = model.Update(mouseClick(bounds.Left+1, contentTop+bounds.Top+1))
	model = updated.(Model)
	if !model.showHelp {
		t.Fatal("click inside the help box closed it")
	}
}

func TestIsDoubleClick(t *testing.T) {
	now := time.Now()
	if isDoubleClick(3, 4, now.Add(-100*time.Millisecond), 3, 4, now) == false {
		t.Fatal("close same-cell clicks were not a double click")
	}
	if isDoubleClick(3, 4, now.Add(-2*time.Second), 3, 4, now) {
		t.Fatal("stale click counted as a double click")
	}
	if isDoubleClick(3, 4, now.Add(-100*time.Millisecond), 4, 4, now) {
		t.Fatal("different cell counted as a double click")
	}
}
