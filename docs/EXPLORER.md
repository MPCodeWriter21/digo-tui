# Explorer

The Explorer lists one directory at a time. Listing logic lives in
`internal/explorer`; the Bubble Tea screen is `internal/ui/screens/explorer.go`.

## Listing

Each row shows:

- A selection marker and the entry name. Directories end with `/`.
- Size. Directories show `-` until sizes are enabled, then a placeholder and
  their total size.
- Modified time when the terminal is wide enough.
- A type label: `dir`, `file`, `link`, `link!` for broken links, or the
  upper-case extension.

Directories stay grouped before files. Within each group, the active sort field
applies. Ties fall back to a case-insensitive name comparison.

Symlinks are not followed. A symlink is shown as `link`, or `link!` when its
target is missing.

## Icons and special directories

When `ui.nerd_fonts` is enabled, each row starts with a file or folder glyph.
Recognized directories keep a role icon and show a short text label such as
`git`, `venv`, `node`, or `chrome`. The icons come from `internal/icons`; the
roles and marker rules are documented in [SPECIAL_DIRS.md](SPECIAL_DIRS.md).

## Keys

| Key | Action |
| --- | --- |
| `j` / `down` | Move down |
| `k` / `up` | Move up |
| `g` / `home` | First entry |
| `G` / `end` | Last entry |
| `enter` | Enter a directory or open a file |
| `l` / `right` | Enter the selected directory |
| `h` / `left` / `backspace` | Go to the parent directory; the cursor lands on the directory you left |
| `space` | Toggle selection |
| `shift+up` / `shift+down` | Extend the selection by one row |
| `shift+home` / `shift+end` | Extend the selection to the first / last row |
| `A` / `I` / `esc` | Select all / invert the visible selection / clear the selection |
| `y` / `Y` | Copy the focused path / selected paths |
| `C` / `X` / `P` | Copy / cut / paste files |
| `R` / `f2` | Rename the focused entry |
| `N` / `F` | Create a folder / empty file |
| `e` | Edit the focused file in `$VISUAL` or `$EDITOR` |
| `i` | Open the file info panel |
| `t` | Start a shell in the focused directory |
| `ctrl+\` | Focus or detach the terminal |
| `M` / ``ctrl+` `` | Minimize the terminal, or restore it |
| `T` / `D` | Terminal session list / close |
| `|` | Cycle the terminal docking mode |
| `o` | Reveal the focused entry in the file manager |
| `/` | Filter the current listing by name |
| `f` | Search names recursively below the current directory |
| `c` | Search names and file contents recursively |
| `J` | Jump to a full or relative path |
| `[` / `]` | Go back / forward in the directory history |
| `~` | Jump to the home directory |
| `z` | Show or hide directory sizes |
| `a` | Open the analysis menu |
| `n` / `v` | Batch rename / move selected entries, or the cursor entry |
| `u` | Undo the last batch rename or move |
| `d` / `delete` | Delete selected entries, or the cursor entry |
| `.` / `H` | Toggle hidden entries and save `ui.show_hidden` |
| `s` | Cycle sort: name, size, modified |
| `S` | Toggle ascending and descending |
| `r` | Reload the current directory |

## Creating, renaming, and editing

`R` opens a rename prompt prefilled with the focused name. `N` creates a folder
and `F` creates an empty file in the current directory. Names cannot contain
path separators, edge spaces, or the Windows-reserved characters; an existing
target is refused rather than overwritten. After the operation the listing
reloads and focuses the new entry.

`e` opens the focused file in `$VISUAL`, then `$EDITOR`, and falls back to
`notepad` on Windows or `vi` elsewhere. The editor takes over the terminal
through Bubble Tea's process suspension, so full-screen editors such as `nvim`
run normally and the TUI redraws when they exit.

## File info

`i` opens a centered panel with the path, type, size, permissions, timestamps,
owner, identity, and symlink target. Content probes add MIME type, archive or
executable format, image dimensions, audio tags, and video details. `h`
computes SHA-256 on demand, and `j` / `k` move through entries while the panel
stays open. Probes run asynchronously and stale results are dropped when the
selection moves. See [INFO.md](INFO.md).

## Copying, cutting, and pasting

`C` copies the marked entries, or the focused entry when nothing is marked,
into an in-app clipboard. `X` cuts the same targets. `P` pastes into the
current directory and opens a preview that lists every source and final
destination.

Paste collisions use the same `abort`, `skip`, `auto-suffix`, and `overwrite`
policies as batch moves. `overwrite` requires a second confirmation. The new
entry is staged beside the destination first, so a failed copy leaves the old
entry intact. Pasting a folder into itself is refused, and two sources that
resolve to one destination are always conflicts.

Copy handles files, directories, and symlinks and preserves permission bits and
modification times. Cut renames when possible and otherwise copies, verifies
the copied tree, and only then removes the source. A cut clears the clipboard
after a full success; a copy keeps it for repeated pastes.

## Selection and history

`shift+up` and `shift+down` extend a range from the anchor row, and
`shift+home` and `shift+end` select to the edge of the listing. `I` inverts the
selection of the visible entries.

`[` and `]` walk the visited-directory history and focus the directory that
was left. Navigating to a new directory truncates the forward history. `~`
jumps to the user home directory.

## Filtering and searching

`/` opens a live name filter over the current directory. The listing narrows on
every keystroke; `enter` keeps the filter and `esc` clears it. The header shows
the active filter, and `esc` while the listing is filtered clears it before it
clears the selection.

`f` searches every name below the current directory. `c` also looks inside
regular files, case-insensitively, and reports the first matching line with a
snippet. Both searches run in the background; `esc` closes the results and
cancels a running search. `j` / `k` move through the matches and `enter` jumps
to the entry: a directory opens, a file opens its parent with the file focused.
Hidden directories, `node_modules`, symlinked directories, binary files, and
files above 2 MiB are skipped, and results stop at 500 matches.

`J` opens a path prompt. Full paths, paths relative to the current directory,
and `~` paths are accepted, so pasting a path jumps straight to it.

## Directory sizes

Directory sizes are opt-in because walking a large tree can take time. Press
`z` to start a background walk for every directory in the listing. Rows show
`…` while a size is pending, the total when it finishes, and `?` when the walk
fails. Press `z` again to hide sizes and stop the walks.

The Explorer watches its current directory with
[fsnotify](https://github.com/fsnotify/fsnotify). External changes (a file
created, renamed, modified, or removed) refresh the listing after a short
debounce. The cursor, selection, and scroll position stay on the same entries,
finished directory sizes are reused, and the status line is not overwritten. A
watch failure disables automatic refresh without affecting browsing.

Finished sizes are cached for the session. Navigating back, toggling hidden
files, or toggling `z` off and on reuses them and only walks directories that
were never measured. Press `r` to reload the listing and recompute sizes after
files change. Sorting by size (`s`) uses the measured directory sizes and is
reapplied as each walk finishes.

## Copying and revealing

`y` copies the focused path. `Y` copies every selected path, one per line, and
falls back to the focused path when nothing is selected. On an empty directory
`y` copies the current directory path. Copying happens in the background and
the status line reports the path or the number of copied paths.

`o` reveals the focused entry in the OS file manager. See
[KEYBINDINGS.md](KEYBINDINGS.md) for the platform details.

## Starting an analysis

Press `a` to open the analysis menu. It offers the duplicate finder and the
temp-file finder. The target is the focused directory, or the current directory
when the cursor is on a file. Selecting an analysis switches to that tab and
starts the scan immediately; the Explorer stays at its current position.

The menu uses `j` / `k` or the arrow keys to move, `enter` to run, and `esc` to
cancel. Help is available on every tab with `?`; see
[KEYBINDINGS.md](KEYBINDINGS.md).

## Opening files

`enter` on a file calls the desktop default handler:

- Windows: `cmd /c start "" <path>`
- macOS: `open <path>`
- Linux and other Unix: `xdg-open <path>`

The process is started without waiting for it to finish. A missing handler is
reported in the status line.

## Deletion

`space` marks entries. The focused row uses an accent background and a `›`
cursor. Marked rows use a subtle background and a `▌` gutter mark, so focus and
selection stay distinct even on the same row. `d` deletes every marked entry,
or the entry under the cursor when nothing is marked.

Deletion opens a centered popup over the listing. It lists the affected paths,
separates file and directory counts, and shows the total size while directory
walks finish. Trash confirmation uses the warning color; permanent deletion
uses the error color.

- `enter` or `y` moves the entries to the OS trash.
- `p` switches to permanent deletion, which then requires typing `delete`.

Successful removals disappear from the listing. Per-item failures are reported
while the rest of the batch continues. See [DELETION.md](DELETION.md).

## Batch rename

`n` opens a preview dialog over the listing. It renames the marked entries, or
the cursor entry when nothing is marked, with regex or literal find/replace,
prefix, suffix, and optional sequential numbering. The preview flags conflicts
and invalid names before anything runs. See [BATCH.md](BATCH.md).

`v` opens the same preview pattern for an ordered batch move with destination
templates. Rules can be added, removed, and reordered in the popup.

`u` restores the original names or paths from the last successful or partial
batch operation for the rest of the session.

## Terminal sessions

`t` starts a real shell in the focused directory. Sessions dock as a floating
popup, a bottom split, or a right split; `|` cycles the mode, and split modes
shrink the listing to the free space instead of covering it. While a terminal
is focused every key goes to the shell, including `q`, `tab`, and digits;
`ctrl+\` detaches and focuses it again. `M` or ``ctrl+` `` minimizes into a footer dock
that keeps the shell running, and clicking a chip or scrolling over the dock
restores it. `T` lists sessions with their shell, state, directory, and last
output line. `D` closes the session after a confirmation while its process
runs, and a shell that exits closes its pane automatically. See
[TERMINAL.md](TERMINAL.md).

## Errors

A directory that cannot be read leaves the previous listing and current
position in place, then reports the error in the status line. This covers
permission failures and directories that vanished during navigation.
