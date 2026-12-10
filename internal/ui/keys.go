package ui

type binding struct {
	keys        string
	description string
}

// navigationBindings drive the help view. Feature screens will add their own
// j/k, arrow, enter, and h/l bindings here when they land.
var navigationBindings = []binding{
	{keys: "tab / shift+tab", description: "next / previous screen"},
	{keys: "1-5", description: "jump to a screen"},
	{keys: "explorer: enter/h", description: "open/descend, parent (space selects, d deletes)"},
	{keys: "duplicates: enter/s", description: "scan (space selects, m minimum size, d deletes)"},
	{keys: "temp: enter/s", description: "scan (space selects, d deletes)"},
	{keys: "? / esc", description: "toggle help"},
	{keys: "q / ctrl+c", description: "quit"},
}
