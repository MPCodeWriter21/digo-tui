# Implement batch move with ordered rules and destination templates

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: v1, files, ui, batch

Move many files by matching them against ordered rules and expanding a destination template.

Rules:
- Each rule matches by glob or regex against the file name or relative path.
- The first matching rule wins; rules are reorderable in the UI.
- Destination templates expand tokens such as ${name}, ${ext}, ${1} capture groups, and date fields. The example workflow: 1_* moves to ./1/, 2_* moves to ./2/, everything else stays.
- A rule can create missing destination directories.

Acceptance criteria:
- Preview groups matched files by rule and shows the final destination path.
- Dry run reports unmatched files, invalid destinations, and collisions.
- Collision policy: abort, skip, rename with a suffix, or overwrite only after explicit confirmation.
- Cross-device moves fall back to copy plus verified delete.
- Session undo moves files back after a successful or partial run.
- Unit tests cover rule priority, glob and regex matching, template expansion, collisions, and rollback.

Depends on Task(20261210-074151) for selection and Task(20261210-074227) for configurable defaults.
