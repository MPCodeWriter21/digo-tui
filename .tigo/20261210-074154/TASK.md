# Implement temp and useless-file finder

- STATUS: CLOSED
- PRIORITY: 70
- TAGS: analysis, temp

Implement detection of temp and useless files.

Acceptance criteria:
- Built-in patterns for common temp, backup, and editor files.
- User-defined include patterns from config.
- Detect empty files and empty directories.
- Detect broken symlinks on platforms that support them.
- Results grouped by category with safe bulk deletion.
- Unit tests for pattern matching and each category.

Depends on Task(20261210-074153).
