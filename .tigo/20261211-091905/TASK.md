# Fix light theme backgrounds and theme picker borders

- STATUS: CLOSED
- PRIORITY: 70
- TAGS: ui, theme, bug

Light palettes only recolored text; the terminal's dark background stayed visible behind the whole UI. Paint every view line with the palette background and foreground, restoring those colors after each nested style reset. The theme picker also overflowed small terminals and truncated rows that already contained ANSI escapes, which broke the border and row text. Size the popup from the real frame, drop the hint and footer on short terminals before cutting rows, and truncate plain text before styling it.
