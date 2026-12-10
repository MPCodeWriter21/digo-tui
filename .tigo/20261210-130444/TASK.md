# Refine directory sizes: status, sort, cache

- STATUS: CLOSED
- PRIORITY: 70
- TAGS: ui, ux, sizes

Directory-size progress text replaced useful status lines such as the entry count. Size sorting ignored computed directory sizes. Directory walks restarted after hidden-file toggles even when sizes were already known.

Keep low-priority size feedback out of the status line. Sort by size with the measured directory sizes and reapply the sort as walks finish. Cache finished sizes so navigation, hidden-file changes, and z toggles reuse them; only r recomputes.
