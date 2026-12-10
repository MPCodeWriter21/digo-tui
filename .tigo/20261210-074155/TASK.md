# Implement duplicate finder strategies

- STATUS: OPEN
- PRIORITY: 80
- TAGS: analysis, duplicates

Implement duplicate detection with selectable strategies.

Acceptance criteria:
- Default strategy: group by size, then compare first and last sample bytes (default 4 KiB each).
- Full SHA-256 hash strategy.
- Full byte-by-byte comparison strategy.
- Exact-name matching strategy.
- Media-aware normalized and fuzzy name matching is covered by Task(20261210-094042).
- Configurable sample size and minimum file size.
- Group results shown with wasted-space totals; select and safely delete duplicates.
- Unit tests for each strategy and its edge cases.

Depends on Task(20261210-074153).
