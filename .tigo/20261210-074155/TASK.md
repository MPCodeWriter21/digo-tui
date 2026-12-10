# Implement duplicate finder strategies

- STATUS: OPEN
- PRIORITY: 80
- TAGS: analysis, duplicates

Implement duplicate detection with selectable strategies and the Duplicates screen.

Status: the detection engine and screen are implemented. Safe deletion remains open until Task(20261210-074210) lands, so the delete action stays disabled.

Implemented:
- Default size-samples strategy: group by size, then SHA-256 the first and last 4 KiB (whole file when it is at most 8 KiB).
- Full SHA-256 hash strategy.
- Full byte-by-byte strategy.
- Exact-name strategy using the full name plus size and OS-native case sensitivity.
- Hard-link aliases are detected by device/inode (volume/file index on Windows) and count once; symlinks are skipped.
- Groups show per-file size and wasted-space totals; groups sort by wasted space.
- Duplicates screen: on-demand scan with enter/s, live throttled progress, c to cancel, group and file navigation, space selection, delete disabled with a clear status.
- Config values for strategy, sample size, minimum size, max depth, and workers are wired from the config file.

Remaining acceptance criteria:
- Wire safe deletion of selected duplicates after the trash backends land.
- Add media-title normalized and fuzzy name matching in Task(20261210-094042).
- Add filter editing in the settings screen.
- Unit tests for each strategy and its edge cases. (Done.)

Depends on Task(20261210-074153).
