# Keys and help

Every tab has its own shortcut list. Press `?` to open a floating help popup
over the current screen; the popup shows global shortcuts and the active tab's
shortcuts in titled sections. It scrolls with `j`/`k`, the arrows, `pgup`/
`pgdown`, `home`/`end`, or the wheel. Press `?` or `esc` to close it.

## Global

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | Next / previous screen |
| `1`-`7` | Jump to Explorer, Overview, Duplicates, Temp files, Statistics, Settings, or System |
| `?` / `esc` | Open / close help |
| `q` / `ctrl+c` | Quit |

## Mouse

Mouse reporting is on by default; set `ui.mouse = false` to turn it off.

| Gesture | Action |
| --- | --- |
| Click a tab | Activate that tab. When the bar overflows, the compact tab cycles to the next tab on a click. |
| Wheel over the tab bar | Cycle tabs; wheel down goes forward. |
| Wheel over the content | Scroll the active list by a small page step. |
| Click a list row | Select it. In Settings it moves the focused field. |
| Double click a row | Run the row's primary action: open in Explorer, file info in Duplicates and Temp files, activate the field in Settings. |
| Click an action chip | Run that chip. Every tab paints one row of `[bracketed]` chips under the status line. |
| Right click in Explorer | Open the Explorer context menu at the pointer. It offers open, history, parent, reload, analyze, copy path, info, edit, rename, new folder, new file, and delete. `esc` or a click outside closes it. |
| Mouse back / forward button | Move through the Explorer history. |
| Click outside a popup | Cancel a delete, rename, or move confirmation, or close help, file info, paste, and prompts. A click outside a focused terminal detaches it. |
| Click a terminal dock chip | Restore that minimized terminal session. The wheel over the dock restores the first minimized session. |
| Click a popup action row | Run paste in the paste popup, hash in the file-info popup, or close file info. |

The action chips replace the blank spacer row above each list, so the list
geometry does not move. The Explorer row reads
`[back] [forward] [up] [reload] [analyze] [menu]`; Duplicates, Temp files, and
Statistics show `[scan] [cancel]` plus their own options; Overview shows
`[scan] [cancel]`. A chip hit-tests by its exact rendered cells, so a click on
the gap or on the last character decides correctly.

Destructive confirmation dialogs stay keyboard-confirmed: a click outside
cancels them, but no click deletes anything. Clicks on the header and footer do
nothing. The tab bar and content coordinates are recomputed from the current
terminal size on every event.

## Custom keybindings

Bindings live in the `[keys]` tables of the TOML config. Each entry replaces the
whole key list for one action; actions you omit keep their defaults.

```toml
[keys.global]
quit = ["ctrl+q"]

[keys.explorer]
move_down = ["x"]
analysis = ["w"]
```

Rules:

- Key names use the Bubble Tea form: `j`, `J`, `enter`, `esc`, `space`, `tab`,
  `shift+tab`, `up`, `delete`, `f2`, `ctrl+q`, `alt+enter`.
- A list can hold several keys for one action: `move_down = ["j", "down"]`.
- Invalid names, empty lists, duplicate keys, conflicts inside one screen, and
  keys reserved by the global router are rejected at startup with a clear
  error. A screen cannot use `1`-`9` (tab jumps) or a key already bound in
  `[keys.global]`.
- The same key may appear in different screens.
- `ctrl+c` always quits, even when `quit` is rebound.
- Omitted actions keep the built-in keys; `?` shows the effective bindings for
  the active tab. The Settings screen shows the keymap read-only with the path
  of the loaded config file.

Action names by screen:

| Screen | Actions |
| --- | --- |
| `global` | `next_screen`, `previous_screen`, `help`, `quit` |
| `explorer` | `move_down`, `move_up`, `first`, `last`, `open`, `enter_dir`, `parent`, `select`, `select_all`, `invert`, `clear`, `filter`, `find_name`, `find_content`, `jump`, `sizes`, `copy_path`, `copy_selected`, `reveal`, `analysis`, `overview`, `delete`, `rename`, `move`, `undo`, `rename_file`, `new_folder`, `new_file`, `edit`, `info`, `copy_files`, `cut_files`, `paste`, `history_back`, `history_forward`, `home`, `hidden`, `sort`, `reverse`, `refresh`, `extend_up`, `extend_down`, `extend_home`, `extend_end`, `terminal`, `terminal_focus`, `terminal_switch`, `terminal_minimize`, `terminal_close`, `terminal_split` |
| `overview` | `scan`, `cancel`, `refresh`, `activate`, `move_down`, `move_up`, `first`, `last` |
| `duplicates` | `scan`, `cancel`, `min_size`, `rules`, `scope`, `select_one_copy`, `select_all_but_newest`, `move_down`, `move_up`, `first`, `last`, `select`, `select_all`, `clear`, `copy_path`, `copy_selected`, `reveal`, `info`, `next_group`, `previous_group`, `delete`, `rename`, `move`, `undo` |
| `temp` | `scan`, `cancel`, `move_down`, `move_up`, `first`, `last`, `select`, `select_all`, `clear`, `copy_path`, `copy_selected`, `reveal`, `info`, `next_group`, `previous_group`, `delete`, `rename`, `move`, `undo` |
| `stats` | `scan`, `cancel`, `toggle_tree`, `sort_by`, `move_down`, `move_up`, `first`, `last` |
| `settings` | `move_down`, `move_up`, `first`, `last`, `activate`, `toggle`, `decrease`, `increase`, `save`, `defaults`, `revert`, `edit_file` |
| `system` | `refresh`, `move_down`, `move_up`, `first`, `last`, `page_down`, `page_up` |

Modal editing keys (typing a name, a path, or a filter) are fixed and are not
configurable.

## Explorer

| Key | Action |
| --- | --- |
| `enter` / `l` | Open a directory or file |
| `h` / `left` / `backspace` | Go to the parent directory |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last entry |
| `space` | Select the focused entry |
| `shift+up` / `shift+down` | Extend the selection by one row |
| `shift+home` / `shift+end` | Extend the selection to the first / last row |
| `A` / `I` / `esc` | Select all / invert / clear the selection |
| `y` | Copy the focused path |
| `Y` | Copy the selected paths, one per line; falls back to the focused path |
| `C` / `X` / `P` | Copy / cut / paste files |
| `R` / `f2` | Rename the focused entry |
| `N` / `F` | Create a folder / empty file |
| `e` | Edit the focused file in `$VISUAL` or `$EDITOR` |
| `i` | Open the file info panel |
| `t` | Start a shell in the focused directory |
| `ctrl+\` | Focus or detach the terminal |
| ``alt+` `` | Minimize the terminal, or restore it |
| `T` / `D` | Session list / close the terminal |
| `|` | Cycle the terminal docking mode |
| `o` | Reveal the focused entry in the file manager |
| `/` | Filter the current listing by name |
| `f` / `c` | Search names / names and contents recursively |
| `J` | Jump to a full or relative path |
| `[` / `]` | Previous / next directory in history |
| `~` | Home directory |
| `z` | Show or hide directory sizes |
| `a` | Open the analysis menu |
| `O` | Open the full Overview tab and scan the focused directory |
| `n` / `v` | Batch rename / move selected entries or the cursor entry |
| `u` | Undo the last batch rename or move |
| `d` / `delete` | Delete selected entries |
| `.` / `H` | Toggle hidden entries |
| `s` / `S` | Cycle sort / reverse order |
| `r` | Reload the directory |

The listing refreshes automatically when the watched directory changes on
disk; `r` is still the explicit reload.

`t` opens a real shell session in the focused directory. While a terminal is
focused every key goes to the shell, including `q`, `tab`, digits, and the
plain-key terminal actions such as `T` and `D`; `ctrl+\` detaches. The
``alt+` `` chord minimizes or restores the pane without detaching, even while
the shell has the keyboard. See [TERMINAL.md](TERMINAL.md) for sessions,
docking, the session list, the minimize dock, and cleanup.

`z` starts background walks for every directory in the listing. Rows show a
placeholder until a size is ready. Finished sizes are cached, so navigation,
hidden-file changes, and toggling `z` reuse them; only `r` reloads and
recomputes them. Sorting by size uses the measured directory sizes.

The analysis menu runs the full overview, the duplicate finder, the temp-file
finder, or the file-type statistics on a directory without leaving the Explorer.
The target is the focused directory, or the Explorer's current directory when
the cursor is on a file. Choosing an entry switches to that tab and starts the
scan immediately. `O` skips the menu and starts the overview directly.

## Overview

| Key | Action |
| --- | --- |
| `enter` | Start the analysis, or open the focused section link |
| `s` / `r` | Start or rerun the analysis |
| `c` | Cancel the running analysis |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last row |

Section links open Statistics, the Duplicate finder, Temp files, or the file
info panel. See [OVERVIEW.md](OVERVIEW.md).

## Duplicates

| Key | Action |
| --- | --- |
| `enter` / `s` | Start a duplicate scan |
| `c` | Cancel a running scan |
| `m` | Set the minimum file size |
| `R` | Open the duplicate rule editor |
| `T` | Cycle the scan scope: files, directories, both |
| `D` | Select the oldest copy of every directory group |
| `N` | Select every directory copy except the newest |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last row |
| `space` | Select a file or group |
| `y` / `Y` | Copy the focused path or the selected paths |
| `A` / `esc` | Select all exact groups / clear the selection (fuzzy groups are skipped) |
| `J` / `K` | Next / previous group |
| `o` / `i` | Reveal the focused file / open file info |
| `n` / `v` | Batch rename / move selected files, or the focused group |
| `u` | Undo the last batch rename or move |
| `d` / `delete` | Delete selected files |

The rule editor keys are fixed:

| Key | Action |
| --- | --- |
| `j` / `k` | Move between clauses |
| `a` / `A` | Add a clause to the current group / add a group |
| `x` / `delete` | Remove the selected clause or an empty group |
| `h` / `l` | Cycle the clause type backwards / forwards |
| `o` | Toggle AND/OR: split the clause into a new group or merge it into the previous one |
| `enter` | Edit the clause parameter (`sample_bytes` or `fuzzy_threshold`) |
| `s` | Validate, save the rules, and start a scan |
| `r` | Reset the editor to the active rules |
| `esc` | Close without changes |

## Statistics

| Key | Action |
| --- | --- |
| `enter` / `s` | Scan file types |
| `c` | Cancel a running scan |
| `t` | Toggle whole-tree and current-directory scope |
| `b` | Sort by total size or file count |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last row |

## Temp files

| Key | Action |
| --- | --- |
| `enter` / `s` | Start a temp-file scan |
| `c` | Cancel a running scan |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last row |
| `space` | Select an item or category |
| `y` / `Y` | Copy the focused path or the selected paths |
| `A` / `esc` | Select all / clear the selection |
| `J` / `K` | Next / previous category |
| `o` / `i` | Reveal the focused item / open file info |
| `n` / `v` | Batch rename / move selected items, or the focused category |
| `u` | Undo the last batch rename or move |
| `d` / `delete` | Delete selected items |

## Settings

| Key | Action |
| --- | --- |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last field |
| `enter` | Edit a value, open the theme picker, cycle a choice, or toggle a boolean |
| `space` | Toggle a boolean |
| `left` / `right` | Cycle a choice or adjust a number |
| `s` | Validate and save to the loaded config file |
| `r` | Load defaults without saving |
| `esc` | Revert to the last saved configuration |
| `E` | Open the loaded config file in `$VISUAL`/`$EDITOR`, then reload it |

The `Keybindings` row is read-only. It reports how many actions are overridden
and points at the loaded config file; see [Custom keybindings](#custom-keybindings).

`E` opens the file at the resolved write path, creating it from the form values
when it does not exist yet. The TUI suspends while the editor runs. When the
editor exits, the file is parsed again and the keybindings, theme, and form
values are applied without a restart; an invalid file leaves the running
configuration untouched and shows the parse error. If the form holds unsaved
edits, the first `E` asks for confirmation and the second one saves the form
first, so the external changes are never silently overwritten.

### Theme picker

The picker opens on the `Theme` row. Moving the cursor previews the palette
immediately without saving; `enter` chooses it for the form, `esc` cancels and
restores the previous palette, and `s` still saves.

| Key | Action |
| --- | --- |
| `j` / `k` | Preview next / previous theme |
| `g` / `G` | First / last theme |
| `pgup` / `pgdown` | Scroll a page |
| `enter` | Choose the highlighted theme |
| `esc` | Cancel the preview |

See [THEMES.md](THEMES.md) for the palette list and the custom theme format.

## Create, rename, and paste prompts

`R`, `N`, `F`, and `P` open centered popups. `enter` applies the typed name or
the paste plan and `esc` cancels. The paste popup cycles the collision policy
with `p`; `overwrite` needs a second `enter` or `m`.

## Delete confirmation

`d` opens a centered confirmation popup over the current screen. It lists the
selected paths, separates file and directory counts, and shows the total size.
Directory sizes may finish after the popup opens; the size line updates when
they do.

| Key | Action |
| --- | --- |
| `enter` / `y` | Move the selected items to the trash |
| `p` | Switch to permanent deletion |
| `esc` | Cancel |

Permanent deletion uses an error-colored border and requires typing `delete`
before `enter` confirms.

## Copying paths

`y` copies the path under the cursor. On a group or category header it copies
every path in that group or category. `Y` copies every selected path, one per
line, and falls back to the focused path when nothing is selected.

The clipboard uses the platform command-line tool:

- Windows: PowerShell `Set-Clipboard`, with `clip.exe` as a fallback.
- macOS: `pbcopy`.
- Linux and other Unix: `wl-copy`, `xclip`, or `xsel`.

If no backend is available, the status line says so and suggests the Linux
packages.

## Revealing files

`o` reveals the focused entry in the desktop file manager: Explorer selects the
entry on Windows, `open -R` on macOS, and `xdg-open` opens the parent directory
on Linux.

## File info

`i` opens the file info popup from the Explorer, Duplicate finder, or Temp
files screen.

| Key | Action |
| --- | --- |
| `j` / `k` | Inspect the next / previous entry |
| `h` | Compute SHA-256 for the focused file |
| `esc` / `i` | Close the panel |

## System

| Key | Action |
| --- | --- |
| `r` | Refresh the hardware inventory |
| `j` / `k` | Scroll down / up |
| `g` / `G` | Jump to the top / bottom |
| `pgup` / `pgdown` | Scroll by ten lines |

Collection runs in the background. Sections that the platform cannot report
show a note; see [SYSTEM.md](SYSTEM.md) for the per-platform fields.

## Statistics and Settings

The Statistics, Settings, and System tabs keep their own shortcut lists in the
tables above.
