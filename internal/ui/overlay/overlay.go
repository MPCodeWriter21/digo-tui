package overlay

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// Center draws box over base, centering it in a width by height terminal area.
// The base stays visible around the box. Both arguments may contain ANSI
// escape codes; lines are measured and cut by visible width.
func Center(base, box string, width, height int) string {
	if width <= 0 || height <= 0 {
		return base
	}

	baseLines := strings.Split(base, "\n")
	if len(baseLines) > height {
		baseLines = baseLines[:height]
	}
	for len(baseLines) < height {
		baseLines = append(baseLines, "")
	}
	for i := range baseLines {
		baseLines[i] = fitLine(baseLines[i], width)
	}

	boxLines := strings.Split(box, "\n")
	if len(boxLines) > height {
		boxLines = boxLines[:height]
	}

	boxWidth := 0
	for _, line := range boxLines {
		boxWidth = maxInt(boxWidth, lipgloss.Width(line))
	}
	if boxWidth > width {
		boxWidth = width
	}

	top := (height - len(boxLines)) / 2
	left := (width - boxWidth) / 2

	for i, boxLine := range boxLines {
		boxLine = fitLine(boxLine, boxWidth)
		line := fitLine(baseLines[top+i], width)
		baseLines[top+i] = ansi.Truncate(line, left, "") + boxLine + ansi.TruncateLeft(line, left+boxWidth, "")
	}
	return strings.Join(baseLines, "\n")
}

// Place draws box over base with its top-left corner at left, top. The box is
// clamped inside the width by height area, so a context menu opened near an
// edge still fits. Both arguments may contain ANSI escape codes.
func Place(base, box string, width, height, left, top int) string {
	rect := PlaceBounds(box, width, height, left, top)
	return place(base, box, width, height, rect)
}

// PlaceBounds reports where Place puts box for the requested top-left corner.
func PlaceBounds(box string, width, height, left, top int) Rect {
	if width <= 0 || height <= 0 {
		return Rect{}
	}
	lines := strings.Split(box, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	boxWidth := 0
	for _, line := range lines {
		boxWidth = maxInt(boxWidth, lipgloss.Width(line))
	}
	if boxWidth > width {
		boxWidth = width
	}
	if left < 0 {
		left = 0
	}
	if top < 0 {
		top = 0
	}
	if left+boxWidth > width {
		left = maxInt(0, width-boxWidth)
	}
	if top+len(lines) > height {
		top = maxInt(0, height-len(lines))
	}
	return Rect{Left: left, Top: top, Right: left + boxWidth, Bottom: top + len(lines)}
}

// position draws box at an explicit rectangle. It shares the row compositing
// with Center so hit-testing and rendering cannot drift apart.
func place(base, box string, width, height int, rect Rect) string {
	if width <= 0 || height <= 0 {
		return base
	}
	baseLines := strings.Split(base, "\n")
	if len(baseLines) > height {
		baseLines = baseLines[:height]
	}
	for len(baseLines) < height {
		baseLines = append(baseLines, "")
	}
	for i := range baseLines {
		baseLines[i] = fitLine(baseLines[i], width)
	}

	boxLines := strings.Split(box, "\n")
	if len(boxLines) > height {
		boxLines = boxLines[:height]
	}
	boxWidth := rect.Right - rect.Left
	top := rect.Top
	left := rect.Left

	for i, boxLine := range boxLines {
		row := top + i
		if row < 0 || row >= height {
			continue
		}
		boxLine = fitLine(boxLine, boxWidth)
		line := fitLine(baseLines[row], width)
		baseLines[row] = ansi.Truncate(line, left, "") + boxLine + ansi.TruncateLeft(line, left+boxWidth, "")
	}
	return strings.Join(baseLines, "\n")
}

// Rect is a half-open cell rectangle: Left and Top are inclusive, Right and
// Bottom are exclusive.
type Rect struct {
	Left, Top, Right, Bottom int
}

// Contains reports whether the cell sits inside the rectangle.
func (r Rect) Contains(x, y int) bool {
	return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}

// Bounds reports where Center places box inside a width by height area. The
// math mirrors Center so hit-testing stays correct after resizes.
func Bounds(box string, width, height int) Rect {
	if width <= 0 || height <= 0 {
		return Rect{}
	}
	lines := strings.Split(box, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	boxWidth := 0
	for _, line := range lines {
		boxWidth = maxInt(boxWidth, lipgloss.Width(line))
	}
	if boxWidth > width {
		boxWidth = width
	}
	top := (height - len(lines)) / 2
	left := (width - boxWidth) / 2
	bottom := top + len(lines)
	if bottom > height {
		bottom = height
	}
	return Rect{Left: left, Top: top, Right: left + boxWidth, Bottom: bottom}
}

func fitLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	line = ansi.Truncate(line, width, "")
	if current := lipgloss.Width(line); current < width {
		line += strings.Repeat(" ", width-current)
	}
	return line
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
