# Implement analysis engine walker and filters

- STATUS: OPEN
- PRIORITY: 80
- TAGS: analysis, core

Build the shared analysis engine used by the finders and statistics.

Acceptance criteria:
- Concurrent directory walker with configurable worker count and depth limit.
- Cancelable scans with progress reporting.
- Pre-analysis include and exclude filters by glob, extension, size, and age.
- Post-analysis filters by result kind and path.
- Context and permission errors surfaced without aborting the whole scan.
- Unit tests for walker ordering, cancellation, and filter matching.

This task blocks the duplicate, temp, and statistics finders.
