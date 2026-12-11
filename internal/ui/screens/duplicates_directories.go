package screens

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// nextScope cycles files, directories, both.
func nextScope(scope analyzer.DuplicateScope) analyzer.DuplicateScope {
	switch scope {
	case analyzer.DuplicateScopeFiles:
		return analyzer.DuplicateScopeDirectories
	case analyzer.DuplicateScopeDirectories:
		return analyzer.DuplicateScopeBoth
	default:
		return analyzer.DuplicateScopeFiles
	}
}

// directoryCopy returns the copy behind a directory row.
func (s *duplicateState) directoryCopy(row duplicateRow) (analyzer.DirectoryCopy, analyzer.DirectoryGroup, bool) {
	if row.dirGroup < 0 || row.dirGroup >= len(s.result.DirectoryGroups) {
		return analyzer.DirectoryCopy{}, analyzer.DirectoryGroup{}, false
	}
	group := s.result.DirectoryGroups[row.dirGroup]
	if row.dirCopy < 0 || row.dirCopy >= len(group.Copies) {
		return analyzer.DirectoryCopy{}, group, false
	}
	return group.Copies[row.dirCopy], group, true
}

// toggleDirectorySelection selects or clears one directory copy.
func (s *duplicateState) toggleDirectorySelection(row duplicateRow) {
	if row.dirEntry >= 0 {
		s.status = "Nested files are shared by the whole group; select a copy root instead."
		return
	}
	if row.dirCopy < 0 {
		s.status = "Use space on a copy root; D selects one copy per group."
		return
	}
	copyEntry, _, ok := s.directoryCopy(row)
	if !ok {
		return
	}
	if _, selected := s.selected[copyEntry.Path]; selected {
		delete(s.selected, copyEntry.Path)
		s.status = "Deselected " + copyEntry.RelPath
		return
	}
	s.selected[copyEntry.Path] = struct{}{}
	s.status = "Selected " + copyEntry.RelPath
}

// selectOneCopy selects the oldest copy of every directory group, which leaves
// at least one copy of each tree untouched.
func (s *duplicateState) selectOneCopy() (int, int64) {
	count := 0
	var bytes int64
	for _, group := range s.result.DirectoryGroups {
		if len(group.Copies) < 2 {
			continue
		}
		oldest := 0
		for index := 1; index < len(group.Copies); index++ {
			if group.Copies[index].ModTime.Before(group.Copies[oldest].ModTime) {
				oldest = index
			}
		}
		copyEntry := group.Copies[oldest]
		if _, exists := s.selected[copyEntry.Path]; exists {
			continue
		}
		s.selected[copyEntry.Path] = struct{}{}
		count++
		bytes += copyEntry.Size
	}
	if count == 0 {
		s.status = "No directory group has a removable copy."
	}
	return count, bytes
}

// selectAllButNewest selects every copy except the newest in each group.
func (s *duplicateState) selectAllButNewest() (int, int64) {
	count := 0
	var bytes int64
	for _, group := range s.result.DirectoryGroups {
		if len(group.Copies) < 2 {
			continue
		}
		newest := 0
		for index := 1; index < len(group.Copies); index++ {
			if group.Copies[index].ModTime.After(group.Copies[newest].ModTime) {
				newest = index
			}
		}
		for index, copyEntry := range group.Copies {
			if index == newest {
				continue
			}
			if _, exists := s.selected[copyEntry.Path]; exists {
				continue
			}
			s.selected[copyEntry.Path] = struct{}{}
			count++
			bytes += copyEntry.Size
		}
	}
	if count == 0 {
		s.status = "No directory group has more than one copy to compare."
	}
	return count, bytes
}

// renderDirectoryRow draws a directory group header, a copy root, or one
// nested file row.
func (s *duplicateState) renderDirectoryRow(styles theme.Styles, width int, row duplicateRow, cursor bool) string {
	body := styles.Body
	muted := styles.Muted
	accent := styles.Accent
	success := styles.Success
	background := lipgloss.Color("")
	if cursor {
		background = styles.Palette.Selection
	}
	copyEntry, group, ok := s.directoryCopy(row)
	selected := false
	if ok {
		_, selected = s.selected[copyEntry.Path]
		if selected && !cursor {
			background = styles.Palette.Selected
		}
	}
	if background != "" {
		body = body.Background(background)
		muted = muted.Background(background)
		accent = accent.Background(background)
		success = success.Background(background)
	}
	prefix := body.Render("  ")
	if cursor {
		prefix = accent.Render("› ")
	}

	if row.dirCopy < 0 {
		header := fmt.Sprintf("%d copies · %d files · %d dirs · %s each · %s wasted",
			len(group.Copies), group.Files, group.Directories, humanBytes(group.Size), humanBytes(group.Wasted))
		return prefix + accent.Bold(true).Render(truncatePlain("▸ "+header, maxInt(4, width-2)))
	}
	if !ok {
		return prefix + muted.Render(truncatePlain("copy unavailable", maxInt(4, width-2)))
	}
	if row.dirEntry < 0 {
		connector := "├─ "
		if row.dirCopy == len(group.Copies)-1 {
			connector = "└─ "
		}
		marker := body.Render("  ")
		if selected {
			marker = success.Render("▌ ")
		}
		name := copyEntry.RelPath
		if name == "" {
			name = copyEntry.Path
		}
		meta := fmt.Sprintf("%d files · %s", copyEntry.Files, humanBytes(copyEntry.Size))
		room := maxInt(4, width-6-lipgloss.Width(meta))
		name = truncateWidth(name, room)
		padding := maxInt(1, width-6-lipgloss.Width(name)-lipgloss.Width(meta))
		return prefix + marker + muted.Render(connector) + accent.Render(name) +
			strings.Repeat(" ", padding) + muted.Render(meta)
	}
	if row.dirEntry >= len(group.Nested) {
		return prefix
	}
	nested := group.Nested[row.dirEntry]
	connector := "├─ "
	if row.dirEntry == len(group.Nested)-1 {
		connector = "└─ "
	}
	line := connector + nested.RelPath
	meta := humanBytes(nested.Size)
	room := maxInt(4, width-6-lipgloss.Width(meta))
	line = truncateWidth(line, room)
	padding := maxInt(1, width-4-lipgloss.Width(line)-lipgloss.Width(meta))
	return prefix + body.Render("  ") + muted.Render(line) + strings.Repeat(" ", padding) + muted.Render(meta)
}

// directoryWarning reports directories that contain the scan root or the
// working directory.
func (s *duplicateState) directoryWarnings(targets []deleteTarget) []string {
	cwd, _ := os.Getwd()
	warnings := make([]string, 0)
	seen := make(map[string]struct{})
	for _, target := range targets {
		if !target.IsDir {
			continue
		}
		for _, protected := range []struct {
			path string
			what string
		}{
			{s.options.Root, "the scan root"},
			{cwd, "the current working directory"},
		} {
			if protected.path == "" || !pathContains(target.Path, protected.path) {
				continue
			}
			message := fmt.Sprintf("%s contains %s.", target.Path, protected.what)
			if _, exists := seen[message]; exists {
				continue
			}
			seen[message] = struct{}{}
			warnings = append(warnings, message)
		}
	}
	return warnings
}

// pathContains reports whether child is parent or below it.
func pathContains(parent, child string) bool {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)
	relative, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

// removeDeletedDirectories drops copies that were deleted, and groups left
// with fewer than two copies.
func removeDeletedDirectories(groups []analyzer.DirectoryGroup, removed map[string]struct{}) []analyzer.DirectoryGroup {
	if len(groups) == 0 {
		return groups
	}
	out := make([]analyzer.DirectoryGroup, 0, len(groups))
	for _, group := range groups {
		copies := make([]analyzer.DirectoryCopy, 0, len(group.Copies))
		for _, copyEntry := range group.Copies {
			if pathRemoved(copyEntry.Path, removed) {
				continue
			}
			copies = append(copies, copyEntry)
		}
		if len(copies) < 2 {
			continue
		}
		group.Copies = copies
		group.Wasted = group.Size * int64(len(copies)-1)
		out = append(out, group)
	}
	return out
}

func pathRemoved(path string, removed map[string]struct{}) bool {
	if _, ok := removed[path]; ok {
		return true
	}
	for root := range removed {
		if pathContains(root, path) {
			return true
		}
	}
	return false
}
