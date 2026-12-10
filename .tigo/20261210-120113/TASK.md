# Launch analyses from the Explorer

- STATUS: CLOSED
- PRIORITY: 60
- TAGS: ui, explorer, ux

Let the Explorer start duplicate, temp, and future analyses on a directory without leaving the tab.

Press a to open a small menu of available analyses. The target is the focused directory when the cursor is on one, otherwise the Explorer's current directory. Choosing an entry switches to that tab and starts the scan immediately.

Add an analysis request message and a runner interface in the screens package so the router can hand the path to the target screen. Cover the menu, the router handoff, and a second scan requested while one is already running.
