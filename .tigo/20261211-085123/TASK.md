# Add floating and split terminal sessions to the Explorer

- STATUS: CLOSED
- PRIORITY: 48
- TAGS: ui, terminal, explorer, v1

Let users run shell commands in the directory they are browsing without leaving Digo.

Current limitation: the Explorer can edit a file in $EDITOR, but it cannot open a shell. Users must quit Digo, change directory in another terminal, run the command, and restart the scan.

Requirements:
- Add an Explorer action (default key `t`) that opens a terminal session rooted at the current directory, or at the selected directory.
- Use a real pseudo-terminal with a cross-platform library so interactive programs, colors, and TUIs work: Unix ptys and Windows ConPTY. Fall back to a clear error when no pty is available.
- Shell selection: `$SHELL` on Unix, `$COMSPEC` or pwsh/PowerShell/cmd on Windows, and an optional `terminal.shell` config override. Set the working directory to the target path.
- Session UI:
  - Floating popup by default, centered over the current screen, with a title showing the shell and cwd.
  - Optional split-screen mode that docks the terminal beside or below the Explorer; the toggle is a key and a config option.
  - Multiple sessions, each with a stable number. A session switcher lists active sessions and their running command or last output line.
  - Minimize sends a session to a background dock; it keeps running and receiving output. Restore returns it to the foreground. Closing asks for confirmation when a process is still running.
  - A click on a minimized session chip or the mouse wheel over the dock restores it, matching the planned mouse support.
- Input routing: while a terminal is focused, forward all keystrokes, paste, and resize events to the pty. A dedicated detach key (default `ctrl+\`) returns focus to the Explorer without killing the shell. Keys that would normally switch tabs must reach the shell while focused.
- Rendering: maintain a bounded scrollback buffer, handle ANSI escapes (use a terminal emulator package rather than rendering raw escape codes), and resize the pty when the popup or window resizes.
- Lifecycle: close ptys on quit and on session close; collect exit status; do not leak goroutines or file descriptors.
- Tests: session creation and exit, input forwarding, resize propagation, minimize/restore, session switcher ordering, scrollback bounds, and cleanup on quit. Use a fake pty interface so tests do not depend on the host shell.
- Docs: add docs/TERMINAL.md, update docs/KEYBINDINGS.md, docs/CONFIGURATION.md, docs/ARCHITECTURE.md, README, and CHANGELOG. Add keymap actions and config fields.

Acceptance criteria:
- From the Explorer, one key opens an interactive shell in the selected directory.
- The terminal renders colors and full-screen programs correctly, and typing goes to the shell.
- Sessions keep running while minimized and can be restored from the dock or switcher.
- Split mode and floating mode both work at common terminal sizes.
- Quitting Digo terminates child processes and releases ptys.
- Tests run on Linux, macOS, and Windows CI without opening a real shell where avoidable.

Related: Task(20261211-081620), Task(20261210-074212)
