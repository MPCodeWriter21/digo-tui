# Add copy, cut and paste of files to Explorer

- STATUS: CLOSED
- PRIORITY: 90
- TAGS: explorer, ui, v1

Explorer only copies path text today.

- C copies the selected entries or the focused entry into an in-app clipboard.
- X cuts the same targets.
- P pastes into the current directory.
- Collisions offer abort, skip, auto-suffix, and confirmed overwrite.
- Copy is recursive, preserves modes and modification times, and supports symlinks.
- Cut falls back to copy plus verified tree comparison before deleting the source, so cross-device moves work.
- Pasting a directory into itself is refused.
- A paste event reports done and failed entries, reloads the listing, and keeps the clipboard for repeated pastes unless the operation was a cut.

Tests cover file and directory copy, symlinks, suffix naming, self-paste refusal, and cross-device fallback.
