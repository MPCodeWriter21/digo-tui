# Implement analysis engine walker and filters

- STATUS: CLOSED
- PRIORITY: 80
- TAGS: analysis, core

Build the shared analysis engine used by the finders and statistics.

Design decisions:
- Parallel directory walker with a bounded worker pool; results are unordered and callers sort or group as needed.
- Filters use doublestar glob patterns on slash-normalised relative paths; patterns without a slash match the file name.
- Per-path errors are collected in the result and scanning continues; only context cancellation stops the walk.
- Progress is reported through an optional callback throttled to about 100 ms or every 512 entries.
- Symlinks are recorded with their target and never followed by default; an option can enable following with real-path loop detection.

Acceptance criteria:
- Concurrent walker with configurable worker count and depth limit.
- Cancelable scans with progress reporting.
- Pre-analysis include and exclude filters by glob, extension, size, and age.
- Reusable filter matcher for post-analysis candidates.
- Context and permission errors surfaced without aborting the whole scan.
- Unit tests for entry collection, depth limits, cancellation, symlink handling, progress, and filter matching.

This task blocks the duplicate, temp, and statistics finders.
