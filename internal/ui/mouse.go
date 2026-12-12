package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
)

const (
	// tabRow is the terminal row that holds the tab bar.
	tabRow = 1
	// contentTop is the first terminal row of the content area.
	contentTop = 3
	// contentChrome is the header, tab bar, two separators, and footer.
	contentChrome = 5
	// doubleClickWindow is how long two clicks on one cell stay a double
	// click.
	doubleClickWindow = 450 * time.Millisecond
)

// tabSpan is the clickable cell range of one tab.
type tabSpan struct {
	index int
	start int
	end   int
}

// tabCellWidth is the width the tab bar gives one title. Both tab styles use
// horizontal padding of one cell, so the styled cell is two cells wider than
// the title. Counting the padding keeps clicks precise; without it every later
// tab is hit one cell too far left.
func tabCellWidth(title string) int {
	return lipgloss.Width(title) + 2
}

// tabSpans returns the cell range of every tab. A false compact argument means
// the full bar fits; nil spans plus true means the bar fell back to the compact
// layout. Spans include the styled padding, so every visible tab cell is a
// target.
func tabSpans(catalog []screens.Descriptor, width int) ([]tabSpan, bool) {
	if width <= 0 {
		return nil, true
	}
	total := 0
	for index, descriptor := range catalog {
		if index > 0 {
			total++
		}
		total += tabCellWidth(descriptor.Title)
	}
	if total > width {
		return nil, true
	}
	spans := make([]tabSpan, 0, len(catalog))
	start := 0
	for index, descriptor := range catalog {
		size := tabCellWidth(descriptor.Title)
		spans = append(spans, tabSpan{index: index, start: start, end: start + size})
		start += size + 1
	}
	return spans, false
}

// tabHit resolves a click or wheel row to a tab index. compact reports the
// overflowing bar, where the router cycles instead of selecting a hidden tab.
func tabHit(catalog []screens.Descriptor, width, x int, active int) (int, bool, bool) {
	spans, compact := tabSpans(catalog, width)
	if compact {
		return active, true, x >= 0 && x < width
	}
	for _, span := range spans {
		if x >= span.start && x < span.end {
			return span.index, false, true
		}
	}
	return 0, false, false
}

// isDoubleClick reports whether two clicks on the same cell are close enough
// in time to count as a double click.
func isDoubleClick(prevX, prevY int, prevAt time.Time, x, y int, now time.Time) bool {
	if prevAt.IsZero() {
		return false
	}
	if prevX != x || prevY != y {
		return false
	}
	elapsed := now.Sub(prevAt)
	return elapsed >= 0 && elapsed <= doubleClickWindow
}

// contentPoint converts a terminal cell to content-relative coordinates.
func (m Model) contentPoint(x, y int) (int, int, bool) {
	if m.height < contentChrome+1 {
		return 0, 0, false
	}
	height := m.height - contentChrome
	if height < 1 || y < contentTop || y >= contentTop+height {
		return 0, 0, false
	}
	width := maxInt(1, m.width-2)
	relX := x - 1
	if relX < 0 {
		relX = 0
	}
	if relX >= width {
		relX = width - 1
	}
	return relX, y - contentTop, true
}

// handleMouse routes one mouse event. The router owns every coordinate
// conversion; screens only see content-relative cells.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	event := tea.MouseEvent(msg)
	wheel := 0
	switch event.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelLeft:
		wheel = -1
	case tea.MouseButtonWheelDown, tea.MouseButtonWheelRight:
		wheel = 1
	}
	if wheel != 0 && event.Action == tea.MouseActionMotion {
		return m, nil
	}
	press := event.Action == tea.MouseActionPress || wheel != 0
	if !press {
		return m, nil
	}

	if m.showHelp {
		_, maxScroll := m.helpScrollBounds(maxInt(1, m.width-2), m.height-contentChrome)
		if wheel != 0 {
			m.helpScroll = clampInt(m.helpScroll+wheel*3, 0, maxScroll)
			return m, nil
		}
		if event.Button == tea.MouseButtonLeft {
			contentHeight := m.height - contentChrome
			width := maxInt(1, m.width-2)
			box := m.renderHelp(width, contentHeight)
			bounds := overlay.Bounds(box, width, contentHeight)
			relX, relY, ok := m.contentPoint(event.X, event.Y)
			if !ok || !bounds.Contains(relX, relY) {
				m.showHelp = false
			}
		}
		return m, nil
	}

	if event.Y == tabRow {
		if wheel != 0 {
			m.cycle(wheel)
			return m, nil
		}
		if event.Button == tea.MouseButtonLeft {
			if index, compact, ok := tabHit(m.catalog, m.width, event.X, m.active); ok {
				if compact {
					m.cycle(1)
				} else {
					m.active = index
				}
			}
		}
		return m, nil
	}

	relX, relY, ok := m.contentPoint(event.X, event.Y)
	if !ok {
		return m, nil
	}
	if wheel == 0 && event.Button != tea.MouseButtonLeft && event.Button != tea.MouseButtonRight &&
		event.Button != tea.MouseButtonBackward && event.Button != tea.MouseButtonForward {
		return m, nil
	}

	double := false
	now := time.Now()
	if wheel == 0 && event.Button == tea.MouseButtonLeft {
		double = isDoubleClick(m.lastClickX, m.lastClickY, m.lastClickAt, event.X, event.Y, now) &&
			m.lastClickScreen == m.activeID()
		m.lastClickX = event.X
		m.lastClickY = event.Y
		m.lastClickAt = now
		m.lastClickScreen = m.activeID()
	}

	screen, ok := m.screens[m.activeID()]
	if !ok {
		return m, nil
	}
	handler, ok := screen.(screens.MouseHandler)
	if !ok {
		return m, nil
	}
	button := screens.MouseButtonNone
	switch event.Button {
	case tea.MouseButtonLeft:
		button = screens.MouseButtonLeft
	case tea.MouseButtonRight:
		button = screens.MouseButtonRight
	case tea.MouseButtonMiddle:
		button = screens.MouseButtonMiddle
	case tea.MouseButtonBackward:
		button = screens.MouseButtonBackward
	case tea.MouseButtonForward:
		button = screens.MouseButtonForward
	}
	mouse := screens.MouseEvent{
		X:      relX,
		Y:      relY,
		Wheel:  wheel,
		Button: button,
		Double: double,
	}
	next, cmd := handler.HandleMouse(m.styles, maxInt(1, m.width-2), m.height-contentChrome, mouse)
	if next != nil {
		m.screens[m.activeID()] = next
	}
	return m, cmd
}
