package ui

type binding struct {
	keys        string
	description string
}

// globalBindings are shown in every help popup. Tabs add their own list through
// screens.HelpProvider.
var globalBindings = []binding{
	{keys: "tab / shift+tab", description: "next / previous screen"},
	{keys: "1-6", description: "jump to a screen"},
	{keys: "? / esc", description: "open / close help"},
	{keys: "q / ctrl+c", description: "quit"},
}
