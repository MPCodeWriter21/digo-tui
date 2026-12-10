# Implement trash-safe deletion across platforms

- STATUS: CLOSED
- PRIORITY: 70
- TAGS: deletion, platform

Implement the internal trash and permanent-delete backends.

Acceptance criteria:
- Linux: freedesktop.org Trash specification with .trashinfo files and restore metadata.
- macOS: move to Finder trash.
- Windows: Recycle Bin through the Windows API.
- Permanent deletion is opt-in and always requires explicit confirmation.
- Deletion reports partial failures without losing track of remaining items.
- Unit tests for path encoding and confirmation gating; platform integration smoke tests documented.

Depends on Task(20261210-074151) for the selection flow.
