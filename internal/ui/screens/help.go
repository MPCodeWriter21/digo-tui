package screens

// HelpBinding is one keyboard shortcut shown in the help popup and the docs.
type HelpBinding struct {
	Keys        string
	Description string
}

// HelpProvider is implemented by screens that expose their own shortcuts. The
// root model shows the active screen's bindings under a separate heading.
type HelpProvider interface {
	Bindings() []HelpBinding
}
