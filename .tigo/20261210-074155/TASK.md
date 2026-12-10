# Implement duplicate finder strategies

- STATUS: CLOSED
- PRIORITY: 80
- TAGS: analysis, duplicates

Implement duplicate detection with selectable strategies and the Duplicates screen.

Status: complete.

Implemented:
- Default size-samples strategy: group by size, then SHA-256 the first and last 4 KiB (whole file when it is at most 8 KiB).
- Full SHA-256 hash strategy.
- Full byte-by-byte strategy.
- Exact-name strategy using the full name plus size and OS-native case sensitivity.
- Hard-link aliases are detected by device/inode (volume/file index on Windows) and count once; symlinks are skipped.
- Groups show per-file size and wasted-space totals; groups sort by wasted space.
- Duplicates screen: on-demand scan with enter/s, live throttled progress, c to cancel, group and file navigation, space selection.
- Safe deletion through the trash with a confirmation dialog; permanent deletion requires typing delete; partial failures are reported and successful removals update the groups instantly.
- Config values for strategy, sample size, minimum size, max depth, and workers are wired from the config file.

Separate follow-ups: media-title matching is Task(20261210-094042); filter editing is part of Task(20261210-074227).

Depends on Task(20261210-074153).
