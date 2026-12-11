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
