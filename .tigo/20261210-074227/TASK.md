# Implement TOML config schema and editable settings screen

- STATUS: CLOSED
- PRIORITY: 60
- TAGS: config, ui

Complete configuration support and make it editable in the TUI.

Acceptance criteria:
- TOML config loader and saver with defaults, validation, and atomic writes. (Loader and saver land with the milestone-1 skeleton.)
- Discovery order: explicit --config, then .digo.toml in the start directory, then the user config directory.
- Settings screen edits theme, start screen, duplicate strategy, sample size, worker count, temp patterns, and trash behavior.
- Filters: include and exclude rules by glob, extension, size, and age, with case-insensitivity on Windows.
- Duplicate settings cover media-name matching: fuzzy enabled, similarity threshold, extra strip tokens, and cross-extension toggle.
- Save writes back to the loaded file; reset restores defaults.
- Validation errors shown in the UI without exiting.
- Unit tests for schema validation and settings updates.

Related: Task(20261210-074209), Task(20261210-094042).
