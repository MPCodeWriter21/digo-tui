# Watch the Explorer directory for external changes

- STATUS: CLOSED
- PRIORITY: 72
- TAGS: ui, explorer, watcher

The Explorer keeps showing stale entries when files change on disk outside the app.

Add internal/watcher, a debounced single-directory fsnotify wrapper. Start it for the Explorer's current directory, restart it on navigation, and refresh the listing on change while preserving the cursor, selection, scroll position, cached directory sizes, and the status line. Skip refreshes during an in-flight deletion; the finished deletion already updates the listing.
