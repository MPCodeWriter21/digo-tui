# Add directory sizes and a clearer delete popup

- STATUS: CLOSED
- PRIORITY: 68
- TAGS: ui, ux, deletion, sizes

The Explorer shows a dash for directory sizes and delete confirmations report directories as 0 B. Add internal/dirsize with a context-aware recursive walker that skips symlinks.

Add z to the Explorer to toggle directory size calculation. Sizes compute in the background so navigation stays responsive, stale results are ignored, and rows show a placeholder until a size is ready.

Turn deletion confirmation into a centered popup over the current screen instead of replacing it. Show the selected paths, separate file and directory counts, the known total, and a calculating note while directory sizes finish. Color trash confirmation with the warning palette and permanent deletion with the error palette. Show empty directories as empty rather than 0 B in the post-delete status.
