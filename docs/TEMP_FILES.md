# Temp and useless files

`analyzer.FindTempFiles` scans a tree and groups matches into four categories.
The Temp files screen wraps it with live progress, selection, and bulk deletion.

## Categories

| Category | Detection |
| --- | --- |
| Temp and backup files | Built-in and user glob patterns. |
| Empty files | Zero-byte regular files that do not match a pattern. |
| Empty directories | Directories with no entries, including hidden entries. |
| Broken symlinks | Symlinks whose target does not resolve. |

A file matching a pattern is reported only in the pattern category. Empty files
that match a pattern stay in the pattern category.

The empty-directory check reads the directory again after the walk, so a
directory containing only filtered-out entries is still non-empty on disk.

## Patterns

`temp.use_builtin_patterns` controls the built-in set. `temp.patterns` adds user
patterns. A pattern without a slash matches the base name; a pattern with a
slash matches the path relative to the scan root, using doublestar globs.

Built-in patterns:

```text
*.tmp  *.temp  *.bak  *.backup  *.old  *.orig  *.rej
*~  *.swp  *.swo  *.swn  .#*  #*#
*.part  *.partial  *.crdownload  *.download
~$*  .~lock.*#  .DS_Store  Thumbs.db  desktop.ini
```

Matching is case-insensitive on Windows and macOS, and case-sensitive on Linux.

## Engine API

```go
result, err := analyzer.FindTempFiles(ctx, analyzer.TempOptions{
	Root:               "/some/directory",
	Workers:            8,
	UseBuiltinPatterns: true,
	Patterns:           []string{"*.cache"},
	Progress:           onProgress,
})

for _, group := range result.Groups {
	// group.Category, group.Items, group.Bytes
}
```

Progress phases are `scanning` while the tree is walked and `checking` while
empty directories are verified. Snapshots carry scanned entries, pattern
matches, and the latest path. The screen also ticks a spinner independently, so
the display keeps moving between snapshots.

Invalid glob patterns are rejected before the scan starts.

## Screen keys

The temp-finder tab can also be started from the Explorer with `a`. The
Explorer uses the focused directory, or its current directory when the cursor
is on a file. See [KEYBINDINGS.md](KEYBINDINGS.md).

| Key | Action |
| --- | --- |
| `enter` / `s` | Start a scan |
| `c` | Cancel a running scan |
| `j` / `k` | Move |
| `g` / `G` | First or last row |
| `space` | Select an item or a whole category |
| `y` / `Y` | Copy the focused path / selected paths |
| `A` / `esc` | Select all / clear the selection |
| `J` / `K` | Next / previous category |
| `o` | Reveal the focused item in the file manager |
| `d` / `delete` | Delete selected items |

With `ui.nerd_fonts` enabled, rows also show file or folder glyphs. A
recognized directory keeps its role icon and a short label such as `cache`.
See [SPECIAL_DIRS.md](SPECIAL_DIRS.md).

The focused row uses an accent background and a `›` cursor, and selected rows
use a subtle background with a `▌` gutter mark.

Deletion uses the shared confirmation dialog: trash by default, permanent
deletion only after typing `delete`. See [DELETION.md](DELETION.md).
