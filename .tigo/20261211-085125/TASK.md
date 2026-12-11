# Add mouse support across the TUI

- STATUS: CLOSED
- PRIORITY: 54
- TAGS: ui, mouse, v1

Make Digo usable with a mouse without removing or weakening keyboard control.

Current limitation: the Bubble Tea program starts without mouse reporting. Everything needs a keyboard, which makes tab switching, list navigation, scrolling, and help dismissal awkward for users who expect a mouse.

Requirements:
- Start the program with cell-motion mouse reporting (not all-motion; hover events are unnecessary) and add a ui.mouse boolean config (default true) so users on terminals that mis-handle mouse reports can turn it off.
- Central hit-testing in the UI router:
  - Click a tab in the top bar to activate it, including the compact tab layout used when the bar overflows.
  - Wheel over the content scrolls the active list by a small page step.
  - Wheel over the tab bar cycles tabs only if it does not conflict with content scrolling; document the chosen behaviour.
  - Clicking the header or footer does nothing.
- Add an optional MouseHandler interface for screens so the router forwards content-relative coordinates after subtracting the header, tab bar, and separators. Screens that do not implement it ignore the mouse.
- Explorer: click selects a row; double click opens a directory or edits a file; wheel scrolls; right click goes to the parent directory. Clicking below the last row keeps the cursor valid.
- Duplicates, Temp files, Stats, and System: click selects a row or group, wheel scrolls, and double click opens the same action as enter (info or toggle).
- Settings: click selects a field, double click activates it, wheel scrolls, and clicking the theme picker rows previews them.
- Popups: help closes on a click outside its box. Delete and rename/move confirmation dialogs remain keyboard-confirmed for safety; clicks outside a destructive dialog cancel it. Paste and info popups support clicking their action rows.
- Mouse coordinates must remain correct after resizes and after overlays change the layout. Keep all coordinate math in one tested helper instead of ad-hoc offsets per screen.
- Tests: tab hit-testing for the full and compact bars, row hit-testing with an offset list, wheel scroll clamping, double-click detection, disabled-mouse behaviour, and clicks with overlays open.
- Docs: document mouse gestures in docs/KEYBINDINGS.md and the ui.mouse option in docs/CONFIGURATION.md; update README and CHANGELOG.

Acceptance criteria:
- Tabs, lists, settings, and overlays respond to the mouse as described.
- Keyboard shortcuts keep working unchanged.
- `ui.mouse = false` restores the previous terminal behaviour.
- Destructive confirmations still require an explicit keyboard confirmation.
- Tests cover the coordinate mapping, and no screen duplicates the hit-test math.

Related: Task(20261211-081620), Task(20261211-081632)
