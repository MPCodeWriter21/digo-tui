# Add Explorer file creation, single rename and external editor

- STATUS: CLOSED
- PRIORITY: 90
- TAGS: explorer, ui, v1

Explorer core operations are missing.

- F2 or R renames the focused entry with a prompt; refuse separators, empty names, and existing targets.
- N creates a folder in the current directory.
- F creates an empty file in the current directory.
- e opens the focused file in $VISUAL or $EDITOR through tea.ExecProcess so terminal editors such as nvim suspend and restore the TUI correctly.
- Reload the listing and focus the created or renamed entry.

Tests cover rename validation, creation collisions, and editor command resolution.
