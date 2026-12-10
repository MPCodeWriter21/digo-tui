# Fix Explorer row alignment and help popup background

- STATUS: CLOSED
- PRIORITY: 72
- TAGS: ui, bug, alignment

Explorer rows overflow when nerd fonts are enabled because the icon and its trailing space are not subtracted from the name column width. The last characters of the modified time are cut off, for example 2026-11-09 09:4. Name padding also uses rune counts instead of display width, so wide characters shift every later column.

Subtract the icon width from the row budget and measure names with display width. Keep size, type, and modified columns stable for small and large sizes, long and wide names, nerd-font and plain rows. Add rendering tests that assert every row fits the screen width and that the full timestamp survives.

The help popup also paints a different background behind shortcut descriptions because popup text styles reset the terminal background. Remove the popup-only background so it matches the rest of the screen.
