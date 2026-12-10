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
