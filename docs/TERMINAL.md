# Terminal sessions

The Explorer can run real interactive shells next to the file listing. A shell
runs in a pseudo-terminal, so prompts, colors, cursor keys, and full-screen
programs work as they do in a normal terminal emulator.

Press `t` in the Explorer to start a shell. The shell opens in the focused
directory, or in the Explorer's current directory when the cursor is on a file.
Every session gets a number and keeps running when you leave the Explorer tab.

## Keys while a terminal is focused

While a terminal is focused, every key goes to the shell — including `q`,
`tab`, the digits `1`-`9`, and `ctrl+c`. The router does not treat them as tab
or quit shortcuts. The keys below are handled by Digo before the shell sees
them.

| Key | Action |
| --- | --- |
| `ctrl+\` (configurable as `explorer.terminal_focus`) | Detach from the shell and return the keyboard to the Explorer |
| `M` or ``ctrl+` `` | Minimize the session into the dock, or restore it |
| `|` | Cycle the docking mode: floating, bottom, right |
| `D` | Close the session; a running process asks for confirmation first |
| `T` | Open the session list |

Press `y` or `enter` to close a running session, and `n` or `esc` to keep it.

## Keys while the terminal is detached

The terminal keeps running and repaints in the background while detached.

| Key | Action |
| --- | --- |
| `t` | Start another shell |
| `ctrl+\` | Focus the active session again |
| `T` | Open the session list |
| `M` or ``ctrl+` `` | Minimize the active session, or restore a minimized one |
| `|` | Cycle the docking mode |
| `D` | Close the active session |

## Docking modes

- `floating` — a centered popup over the listing.
- `bottom` — a horizontal split below the listing.
- `right` — a vertical split on the right side.

The two split modes shrink the listing to the free space instead of painting
over it, so rows, action chips, and footers reflow at every size. `|` cycles
the three modes. When the window is too small for a readable split, the
terminal falls back to the floating popup.

`terminal.mode` sets the initial mode. `|` cycles it at runtime. A reloaded
configuration applies the new mode to the open view.

## Session list

`T` lists every session in ID order with its shell name, running state, working
directory, and the last output line. `enter` focuses the selected session, `m`
minimizes it, `d` closes it, and `esc` closes the list. The list stays in the
Explorer, so it also opens while another screen is visible only after switching
back.

## Dock and mouse

Minimized sessions appear as chips on the footer row, such as `[1 bash]`. A
click on a chip restores that session. The wheel over the dock restores the
first minimized session. A click inside an unfocused terminal focuses it; a
click outside a focused terminal detaches it. Clicks inside the terminal frame
are consumed so the listing below does not move.

## Scrollback and resizing

Each session keeps a bounded scrollback buffer (`terminal.scrollback`, default
`2000` lines) and renders it through a terminal emulator, so ANSI colors and
cursor movement survive. The active session's pty and emulator resize with the
window and with the docking mode.

## Shell selection

`terminal.shell` sets the shell executable. When it is empty, Digo uses:

- Unix: `$SHELL`, then `/bin/sh`.
- Windows: `%COMSPEC%`, then `pwsh`, `powershell`, or `cmd`.

The shell starts in the target directory with `TERM=xterm-256color`. A changed
shell applies to new sessions; existing sessions keep their process.

## Cleanup

A shell that exits on its own — for example after `exit` — closes its session
automatically. The pane disappears, the session leaves the dock and the
session list, and the status line reports the exit. No dead pane stays behind.

Digo closes every pty and shell process when it exits, including minimized
sessions. Closing a session kills its process, removes it from the list, and
wakes any blocked session list. There is no background process left behind.
