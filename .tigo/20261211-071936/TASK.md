# Add range selection and navigation history to Explorer

- STATUS: CLOSED
- PRIORITY: 85
- TAGS: explorer, ui, v1

Explorer supports only single-item toggles and select-all.

- shift+up/down and shift+home/end extend a selection range from an anchor.
- I inverts the selection for the visible entries.
- [ and ] walk the directory history; navigating to a new directory pushes the previous one.
- ~ jumps to the user home directory.
- The footer and help list show the new keys.

Tests cover range selection, inversion, back/forward traversal, and the home jump.
