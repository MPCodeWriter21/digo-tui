# Detect duplicate directories and allow selective deletion

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: duplicates, analyzer, ui, v1

Find whole directory trees that duplicate each other, and make it easy to delete one copy.

Current limitation: the duplicate finder only groups individual files. Identical project folders, photo albums, or backups are reported as thousands of file duplicates instead of one directory-level group.

Requirements:
- Add a directory matcher that compares trees bottom-up: relative paths, entry kinds, file sizes, and file contents (size plus sample bytes by default; full hash or byte comparison selectable). Ignore mtimes. Support empty directories and symlinks with a clear policy (do not follow by default).
- Group directories that are byte-identical. Do not report nested or ancestor overlaps of an already-reported group: if a parent tree matches, do not also report its children as separate directory duplicates.
- Reuse the composable rule engine from Task(20261211-081620) where practical: file-content matching inside a tree should accept the same rule sets.
- Analysis UI: add a scope toggle for files, directories, or both. Directory groups render as a group header with the root paths and nested file rows. Provide a one-key way to select exactly one copy to delete while keeping at least one copy, plus a 'select all but newest' helper. Warn before deleting a directory that contains the current working directory or the scan root.
- Deletion goes through the existing trash flow with the confirmation dialog; permanent deletion stays opt-in. Undo is not required for deletion but the confirmation must list directory counts and total size.
- Filters, min size, depth, cancellation, progress, and worker limits apply.
- Tests: synthetic trees (identical, one changed byte, renamed file, extra file, empty dirs, symlink, nested match), grouping/overlap logic, selection helpers, and deletion guards.

Acceptance criteria:
- Identical trees produce one directory group; differing trees do not.
- A user can select one directory copy and delete it through the trash from the Duplicates screen.
- Nested matches do not inflate the results.
- Documentation (docs/ANALYSIS.md, KEYBINDINGS.md, README) and CHANGELOG updated.

Related: Task(20261211-081620), Task(20261210-074212)
