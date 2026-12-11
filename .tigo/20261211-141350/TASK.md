# Fix mouse precision and add Explorer context menu

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: ui, mouse, explorer, v1

The mouse support shipped in P:54 has precision defects and missing gestures.

Problems:
- Tab hit-testing is off by one cell per tab because the styled tab cells carry one column of padding on each side and the tabs are joined by one separator cell. Clicking the word 'files' inside the 'Temp files' tab opens Statistics; clicking 'Statistics' opens Settings.
- A right click in the Explorer navigates to the parent directory. It must open a context menu instead.
- There is no mouse way to go Back; the Explorer history is keyboard-only and the mouse side back/forward buttons are ignored.
- No scan can be started with the mouse on Duplicates, Temp files, Statistics, or Overview.

Work:
- Compute tab spans from the rendered cell width (title plus padding plus separator) and hit-test the exact cell.
- Add a clickable navigation row to the Explorer in place of the blank spacer row, so the list geometry does not move: [back] [forward] [up] [reload] [analyze] [menu].
- Add a context menu that opens at the pointer on right click, with open, back, forward, parent, reload, analyze, copy path, info, edit, rename, new folder, new file, and delete. Escape or a click outside closes it, enter runs the item.
- Map the Bubble Tea mouse backward and forward buttons to the Explorer history.
- Add a clickable action row to Duplicates, Temp files, Statistics, and Overview: [scan] [cancel] plus tab-specific options, hit-tested by exact rendered cells.
- Cover the tab cell math, the action bar hit-test, the context menu, and the scan chips with tests.

Acceptance:
- Every clickable cell maps to exactly one command and the cell after it maps to none.
- The list top row stays at the same row on every screen.
- gofmt, go vet, golangci-lint, and the full test suite pass.
