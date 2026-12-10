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
	{keys: "duplicates: enter/s", description: "scan (c cancels, space selects)"},
	{keys: "? / esc", description: "toggle help"},
	{keys: "q / ctrl+c", description: "quit"},
}
