package screens

import tea "github.com/charmbracelet/bubbletea"

// AnalysisRequest asks the router to switch to Target and scan Root there.
// The Explorer emits it when the user picks an analysis from its menu.
type AnalysisRequest struct {
	Target ID
	Root   string
}

// AnalysisRunner is implemented by screens that can start an analysis on a
// directory chosen elsewhere in the interface.
type AnalysisRunner interface {
	Analyze(root string) (Screen, tea.Cmd)
}
