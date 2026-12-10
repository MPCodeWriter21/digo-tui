# Refine selection and focus styling in listings

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: ui, explorer, ux

Replace the four-character [ ] selection marker with a compact gutter and give focused and selected rows distinct visual states across Explorer, Temp files, and Duplicates.

Focused row uses a background highlight and a cursor glyph. Selected rows use a compact success-colored gutter marker plus a subtle background. Unselected rows keep the plain layout.

Explorer parent navigation must place the cursor on the directory that was just left instead of resetting to the first entry. Update tests and docs for the new visuals.
