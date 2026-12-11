package screens

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
)

func directoryResult(root string) analyzer.DuplicateResult {
	old := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := old.Add(48 * time.Hour)
	return analyzer.DuplicateResult{
		DirectoryGroups: []analyzer.DirectoryGroup{{
			Size:  30,
			Files: 2,
			Copies: []analyzer.DirectoryCopy{
				{Path: filepath.Join(root, "keep"), RelPath: "keep", ModTime: recent, Size: 30, Files: 2},
				{Path: filepath.Join(root, "old"), RelPath: "old", ModTime: old, Size: 30, Files: 2},
				{Path: filepath.Join(root, "mid"), RelPath: "mid", ModTime: old.Add(time.Hour), Size: 30, Files: 2},
			},
			Wasted: 60,
			Nested: []analyzer.DirectoryFile{
				{RelPath: "src/main.go", Size: 20},
				{RelPath: "README", Size: 10},
			},
		}},
	}
}

func directoryFinder(root string) DuplicateFinder {
	screen := NewDuplicates(DuplicateOptions{
		Root:     root,
		Strategy: analyzer.DuplicateBySizeSamples,
		Scope:    analyzer.DuplicateScopeDirectories,
	})
	finder := screen.(DuplicateFinder)
	finder.state.result = directoryResult(root)
	finder.state.rows = flattenGroups(finder.state.result)
	return finder
}

func TestSelectOneCopyKeepsOnePerGroup(t *testing.T) {
	finder := directoryFinder("/tree")
	count, bytes := finder.state.selectOneCopy()
	if count != 1 || bytes != 30 {
		t.Fatalf("selected %d copies, %d bytes", count, bytes)
	}
	if _, ok := finder.state.selected[filepath.Join("/tree", "old")]; !ok {
		t.Fatalf("oldest copy not selected: %v", finder.state.selected)
	}
	if len(finder.state.selected) != 1 {
		t.Fatalf("selected %v", finder.state.selected)
	}
}

func TestSelectAllButNewest(t *testing.T) {
	finder := directoryFinder("/tree")
	count, bytes := finder.state.selectAllButNewest()
	if count != 2 || bytes != 60 {
		t.Fatalf("selected %d copies, %d bytes", count, bytes)
	}
	if _, ok := finder.state.selected[filepath.Join("/tree", "keep")]; ok {
		t.Fatal("newest copy was selected")
	}
	if _, ok := finder.state.selected[filepath.Join("/tree", "old")]; !ok {
		t.Fatal("old copy was not selected")
	}
	if _, ok := finder.state.selected[filepath.Join("/tree", "mid")]; !ok {
		t.Fatal("middle copy was not selected")
	}
}

func TestToggleDirectorySelection(t *testing.T) {
	finder := directoryFinder("/tree")
	cursor := -1
	for index, row := range finder.state.rows {
		if row.dirGroup == 0 && row.dirCopy == 1 && row.dirEntry < 0 {
			cursor = index
			break
		}
	}
	if cursor < 0 {
		t.Fatal("copy row missing")
	}
	finder.state.cursor = cursor
	finder.state.toggleSelection()
	if _, ok := finder.state.selected[filepath.Join("/tree", "old")]; !ok {
		t.Fatal("space did not select the copy root")
	}
	finder.state.toggleSelection()
	if _, ok := finder.state.selected[filepath.Join("/tree", "old")]; ok {
		t.Fatal("space did not clear the copy selection")
	}

	// Nested rows explain instead of selecting.
	for index, row := range finder.state.rows {
		if row.dirGroup == 0 && row.dirEntry >= 0 {
			finder.state.cursor = index
			break
		}
	}
	finder.state.status = ""
	finder.state.toggleSelection()
	if len(finder.state.selected) != 0 {
		t.Fatalf("nested row selected files: %v", finder.state.selected)
	}
	if !strings.Contains(finder.state.status, "copy root") {
		t.Fatalf("status = %q", finder.state.status)
	}
}

func TestDeleteTargetsMarkDirectories(t *testing.T) {
	finder := directoryFinder("/tree")
	wantPath := filepath.Join("/tree", "old")
	finder.state.selected[wantPath] = struct{}{}
	targets := finder.state.deleteTargets()
	if len(targets) != 1 {
		t.Fatalf("targets = %+v", targets)
	}
	target := targets[0]
	if !target.IsDir || target.Path != wantPath || !target.SizeKnown || target.Size != 30 {
		t.Fatalf("target = %+v", target)
	}
}

func TestDirectoryWarningsProtectScanRootAndCwd(t *testing.T) {
	root := t.TempDir()
	finder := directoryFinder(root)
	finder.state.options.Root = filepath.Join(root, "keep", "nested")
	targets := []deleteTarget{
		{Path: filepath.Join(root, "keep"), IsDir: true},
		{Path: filepath.Join(root, "old"), IsDir: true},
	}
	warnings := finder.state.directoryWarnings(targets)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "scan root") {
		t.Fatalf("warnings = %v", warnings)
	}

	if err := os.MkdirAll(filepath.Join(root, "keep"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(filepath.Join(root, "keep"))
	warnings = finder.state.directoryWarnings(targets)
	foundCwd := false
	for _, warning := range warnings {
		if strings.Contains(warning, "current working directory") {
			foundCwd = true
		}
	}
	if !foundCwd {
		t.Fatalf("cwd warning missing: %v", warnings)
	}
}

func TestRemoveDeletedDirectories(t *testing.T) {
	result := directoryResult("/tree")
	removed := map[string]struct{}{"/tree/old": {}}
	groups := removeDeletedDirectories(result.DirectoryGroups, removed)
	if len(groups) != 1 || len(groups[0].Copies) != 2 || groups[0].Wasted != 30 {
		t.Fatalf("groups after delete = %+v", groups)
	}
	if groups[0].Copies[0].RelPath == "old" {
		t.Fatal("deleted copy survived")
	}

	removed["/tree/mid"] = struct{}{}
	if groups := removeDeletedDirectories(result.DirectoryGroups, removed); len(groups) != 0 {
		t.Fatalf("group with one copy survived: %+v", groups)
	}

	// A deleted parent removes copies below it.
	result = directoryResult("/tree")
	removed = map[string]struct{}{"/tree": {}}
	if groups := removeDeletedDirectories(result.DirectoryGroups, removed); len(groups) != 0 {
		t.Fatalf("nested copies survived a parent delete: %+v", groups)
	}
}

func TestDirectoryRowsRenderAndFit(t *testing.T) {
	finder := directoryFinder("/tree")
	view := finder.View(testStyles(), 80, 24)
	plain := ansi.Strip(view)
	for _, want := range []string{"Duplicate directories", "3 copies", "keep", "src/main.go"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("view lost %q:\n%s", want, plain)
		}
	}
	lines := strings.Split(view, "\n")
	if len(lines) > 24 {
		t.Fatalf("view has %d lines", len(lines))
	}
}

func TestFlattenGroupsPutsDirectoriesFirst(t *testing.T) {
	result := directoryResult("/tree")
	result.Groups = []analyzer.DuplicateGroup{{
		Size:   10,
		Wasted: 10,
		Files: []analyzer.DuplicateFile{
			{Path: "/tree/a.bin", RelPath: "a.bin"},
			{Path: "/tree/b.bin", RelPath: "b.bin"},
		},
	}}
	rows := flattenGroups(result)
	if len(rows) < 5 {
		t.Fatalf("rows = %d", len(rows))
	}
	if !strings.Contains(rows[0].section, "Duplicate directories") {
		t.Fatalf("first row = %+v, want the directory section", rows[0])
	}
	fileSection := -1
	for index, row := range rows {
		if strings.Contains(row.section, "Duplicate files") {
			fileSection = index
			break
		}
	}
	if fileSection <= 0 {
		t.Fatalf("files section at %d", fileSection)
	}
	for index := 0; index < fileSection; index++ {
		if rows[index].dirGroup < 0 && rows[index].section == "" {
			t.Fatalf("file row %d appeared before the files section", index)
		}
	}
}

func TestMoveUpLeavesFileSection(t *testing.T) {
	result := directoryResult("/tree")
	result.Groups = []analyzer.DuplicateGroup{{
		Size:   10,
		Wasted: 10,
		Files: []analyzer.DuplicateFile{
			{Path: "/tree/a.bin", RelPath: "a.bin"},
			{Path: "/tree/b.bin", RelPath: "b.bin"},
		},
	}}
	finder := NewDuplicates(DuplicateOptions{Root: "/tree"}).(DuplicateFinder)
	finder.state.result = result
	finder.state.rows = flattenGroups(result)

	fileSection := -1
	for index, row := range finder.state.rows {
		if strings.Contains(row.section, "Duplicate files") {
			fileSection = index
			break
		}
	}
	if fileSection < 0 {
		t.Fatal("no files section")
	}
	finder.state.cursor = fileSection + 1
	finder.state.move(-1)
	if finder.state.cursor >= fileSection {
		t.Fatalf("cursor stuck at %d, section at %d", finder.state.cursor, fileSection)
	}
	if finder.state.rows[finder.state.cursor].section != "" {
		t.Fatalf("cursor landed on a section: %+v", finder.state.rows[finder.state.cursor])
	}
	if finder.state.rows[finder.state.cursor].dirGroup < 0 {
		t.Fatalf("cursor did not reach the last directory row: %+v", finder.state.rows[finder.state.cursor])
	}

	finder.state.move(1)
	if finder.state.cursor != fileSection+1 {
		t.Fatalf("moving down returned to %d, want %d", finder.state.cursor, fileSection+1)
	}
}

func TestScopeToggleCyclesAndClearsResults(t *testing.T) {
	root := t.TempDir()
	screen := NewDuplicates(DuplicateOptions{
		Root:     root,
		Strategy: analyzer.DuplicateByFullHash,
	})
	finder := screen.(DuplicateFinder)
	finder.state.result = directoryResult(root)
	finder.state.rows = flattenGroups(finder.state.result)

	want := []analyzer.DuplicateScope{
		analyzer.DuplicateScopeDirectories,
		analyzer.DuplicateScopeBoth,
		analyzer.DuplicateScopeFiles,
	}
	for _, scope := range want {
		screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'T'}})
		finder = screen.(DuplicateFinder)
		if finder.state.options.Scope != scope {
			t.Fatalf("scope = %q, want %q", finder.state.options.Scope, scope)
		}
		if len(finder.state.rows) != 0 {
			t.Fatalf("scope change kept %d rows", len(finder.state.rows))
		}
	}
}
