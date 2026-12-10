# Build TUI shell with tab router, theme system, and keybindings

- STATUS: CLOSED
- PRIORITY: 90
- TAGS: milestone-1, ui

Implement the Bubble Tea application shell.

Acceptance criteria:
- Top tab bar navigates Explorer, Duplicates, Temp files, Statistics, Settings with Tab/Shift+Tab and number keys 1-5.
- Fixed dark theme from a palette registry that supports adding named themes later.
- Header shows version and start path; footer shows key hints; help view toggled with ?.
- Vim and arrow keymap for navigation; quit with q or Ctrl+C.
- Feature tabs show descriptive roadmap placeholders.
- Unit tests for router, help toggle, and theme registry.
