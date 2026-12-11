# Add multiple named themes

- STATUS: CLOSED
- PRIORITY: 30
- TAGS: enhancement, ui

Extend the single fixed dark theme into a named theme collection.

Acceptance criteria:
- Theme registry supports multiple palettes selectable by name in config and settings. (famous and well-known colorschemes must be present)
- Ship at least one light palette and one alternative dark palette.
- Unknown theme names fall back to the default with a visible warning.
- Tests cover registry lookup and fallback.
- Document theme names and preview in docs.
- Adding custom themes to the custom theme-files directory must be an option
