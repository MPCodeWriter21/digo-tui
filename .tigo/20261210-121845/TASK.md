# Copy listing paths to the system clipboard

- STATUS: CLOSED
- PRIORITY: 65
- TAGS: ui, ux, clipboard

Add y to copy the focused path and Y to copy every selected path, one per line, in the Explorer, Duplicates, and Temp files screens. Fall back to the focused path when nothing is selected. Show a status message with the path or the number of copied paths.

Add internal/clipboard with Windows, macOS, and Linux backends (PowerShell or clip, pbcopy, wl-copy/xclip/xsel) and a clear error when no backend works. Cover command selection, fallback, and the copy event handling.
