package screens

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/explorer"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/overlay"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// explorerMenu is the right-click context menu state. The menu opens at the
// clicked cell so it stays next to the pointer.
type explorerMenu struct {
	cursor int
	x      int
	y      int
}

// explorerMenuItem is one context-menu command.
type explorerMenuItem struct {
	id    string
	label string
}

var explorerMenuItems = []explorerMenuItem{
	{id: "open", label: "Open"},
	{id: "back", label: "Back"},
	{id: "forward", label: "Forward"},
	{id: "up", label: "Parent folder"},
	{id: "refresh", label: "Reload"},
	{id: "analyze", label: "Analyze"},
	{id: "copy_path", label: "Copy path"},
	{id: "info", label: "File info"},
	{id: "edit", label: "Edit file"},
	{id: "rename", label: "Rename"},
	{id: "new_folder", label: "New folder"},
	{id: "new_file", label: "New file"},
	{id: "delete", label: "Delete"},
}

// explorerNavItems are the clickable toolbar chips on the Explorer's navigation
// row. The row replaces the old blank spacer, so the list keeps its geometry.
var explorerNavItems = []Action{
	{ID: "back", Label: "[back]"},
	{ID: "forward", Label: "[forward]"},
	{ID: "up", Label: "[up]"},
	{ID: "reload", Label: "[reload]"},
	{ID: "analyze", Label: "[analyze]"},
	{ID: "menu", Label: "[menu]"},
}

// renderExplorerNav draws the navigation row.
func renderExplorerNav(styles theme.Styles, width int) string {
	bar, _ := renderActionBar(styles, explorerNavItems, width)
	return bar
}

// explorerNavHit resolves a click on the navigation row.
func explorerNavHit(styles theme.Styles, width int, event MouseEvent) (string, bool) {
	return actionBarHit(styles, explorerNavItems, width, event.X, event.Y, 3, event)
}

// renderExplorerMenu draws the right-click menu. Each row carries the item
// label so a click can be resolved without duplicating the layout math.
func (e FileExplorer) renderExplorerMenu(styles theme.Styles) string {
	menu := e.state.menu
	lines := []string{styles.Title.Render("Actions")}
	for index, item := range explorerMenuItems {
		marker := "  "
		label := styles.Body.Render(item.label)
		if menu != nil && index == menu.cursor {
			marker = styles.Accent.Render("> ")
			label = styles.Accent.Render(item.label)
		}
		lines = append(lines, marker+label)
	}
	lines = append(lines, "", styles.Muted.Render("enter run  esc close"))
	return styles.Popup.Render(strings.Join(lines, "\n"))
}

// handleMenuKey drives the context menu.
func (e FileExplorer) handleMenuKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	menu := e.state.menu
	if menu == nil {
		return e, nil
	}
	switch key.String() {
	case "esc", "q":
		e.state.menu = nil
		return e, nil
	case "up", "k":
		menu.cursor = (menu.cursor - 1 + len(explorerMenuItems)) % len(explorerMenuItems)
		return e, nil
	case "down", "j", "tab":
		menu.cursor = (menu.cursor + 1) % len(explorerMenuItems)
		return e, nil
	case "home", "g":
		menu.cursor = 0
		return e, nil
	case "end", "G":
		menu.cursor = len(explorerMenuItems) - 1
		return e, nil
	case "enter":
		return e.runMenuAction(explorerMenuItems[menu.cursor].id)
	}
	return e, nil
}

// runNavAction runs one clickable navigation chip.
func (e FileExplorer) runNavAction(id string) (Screen, tea.Cmd) {
	switch id {
	case "back":
		return e.navigateHistory(-1)
	case "forward":
		return e.navigateHistory(1)
	case "up":
		if parent, ok := explorer.Parent(e.state.cwd); ok {
			return e, e.state.navigate(parent, e.state.cwd)
		}
		e.state.status = "Already at the filesystem root."
	case "reload":
		return e, e.state.refresh()
	case "analyze":
		e.state.analysisMenu = true
		e.state.analysisCursor = 0
	case "menu":
		e.state.menu = &explorerMenu{cursor: 0, x: 1, y: 4}
	}
	return e, nil
}

// runMenuAction closes the menu and runs one command.
func (e FileExplorer) runMenuAction(id string) (Screen, tea.Cmd) {
	e.state.menu = nil
	switch id {
	case "open":
		return e.activate()
	case "back":
		return e.navigateHistory(-1)
	case "forward":
		return e.navigateHistory(1)
	case "up":
		if parent, ok := explorer.Parent(e.state.cwd); ok {
			return e, e.state.navigate(parent, e.state.cwd)
		}
		e.state.status = "Already at the filesystem root."
	case "refresh":
		return e, e.state.refresh()
	case "analyze":
		e.state.analysisMenu = true
		e.state.analysisCursor = 0
	case "copy_path":
		return e.copyFocused()
	case "info":
		return e.openInfo()
	case "edit":
		return e.openEditor()
	case "rename":
		return e.startSingleRename()
	case "new_folder":
		return e.startPrompt(promptNewFolder)
	case "new_file":
		return e.startPrompt(promptNewFile)
	case "delete":
		return e.openDeleteDialog()
	}
	return e, nil
}

// mouseMenuLine returns the visible menu line under the event. Unlike a
// centered popup the menu sits at the clicked cell, so the line index comes from
// the placed bounds rather than the centering math.
func mouseMenuLine(box string, rect overlay.Rect, event MouseEvent) (string, bool) {
	if !rect.Contains(event.X, event.Y) {
		return "", false
	}
	lines := strings.Split(box, "\n")
	index := event.Y - rect.Top
	if index < 0 || index >= len(lines) {
		return "", false
	}
	return ansi.Strip(lines[index]), true
}

// handleMenuMouse handles clicks and wheel movement over the open menu.
func (e FileExplorer) handleMenuMouse(styles theme.Styles, width, height int, event MouseEvent) (Screen, tea.Cmd) {
	menu := e.state.menu
	if menu == nil {
		return e, nil
	}
	if event.Wheel != 0 {
		menu.cursor = (menu.cursor + event.Wheel*mouseWheelStep(height) + len(explorerMenuItems)) % len(explorerMenuItems)
		return e, nil
	}
	if event.Button != MouseButtonLeft {
		if event.Button == MouseButtonRight {
			e.state.menu = nil
		}
		return e, nil
	}
	box := e.renderExplorerMenu(styles)
	rect := overlay.PlaceBounds(box, width, height, menu.x+1, menu.y)
	if !rect.Contains(event.X, event.Y) {
		e.state.menu = nil
		return e, nil
	}
	line, ok := mouseMenuLine(box, rect, event)
	if !ok {
		return e, nil
	}
	for index, item := range explorerMenuItems {
		if strings.Contains(line, item.label) {
			menu.cursor = index
			return e.runMenuAction(item.id)
		}
	}
	return e, nil
}

// openMenuAt opens the context menu at a content-relative cell.
func (e FileExplorer) openMenuAt(x, y int) (Screen, tea.Cmd) {
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	e.state.menu = &explorerMenu{cursor: 0, x: x, y: y}
	return e, nil
}

// explorerMenuBox places the menu at the clicked cell.
func (e FileExplorer) explorerMenuView(styles theme.Styles, base string, width, height int) string {
	menu := e.state.menu
	if menu == nil {
		return base
	}
	return overlay.Place(base, e.renderExplorerMenu(styles), width, height, menu.x+1, menu.y)
}
