# Implement batch rename with regex and simple transforms

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: v1, files, ui, batch

Rename many selected files from the explorer and analysis result screens.

Modes:
- Regular expression plus replacement template with capture groups, for example ^(\d+)_(.*)$ -> ${1}-${2}.
- Prefix, suffix, and find/replace transforms.
- Sequential numbering with start, step, zero padding, and position in the name.

Acceptance criteria:
- Preview table shows every old and new name before applying.
- Dry run reports conflicts, invalid names, and reserved or too-long names.
- Collision policy: abort, skip, or auto-suffix; never overwrite silently.
- Session undo restores the original names after a successful or partial run.
- Works on files and directories; refuses paths outside the selected roots.
- Unit tests cover transforms, capture groups, numbering, conflicts, and undo.

Depends on Task(20261210-074151) for selection and Task(20261210-074227) for configurable defaults.
