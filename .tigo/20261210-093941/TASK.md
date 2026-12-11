# Implement deep file info panel

- STATUS: CLOSED
- PRIORITY: 50
- TAGS: v1, ui, info

Show extensive information about a file and its type from the explorer and analysis result screens.

Metadata:
- Path, name, extension, size in bytes and human units.
- Created, modified, and accessed times.
- Permissions, read-only flag, owner and group where the OS exposes them.
- Inode and hard-link count on Unix; equivalent identity fields on Windows.
- Symlink target and whether the target exists.

Content probes:
- MIME type from magic bytes plus extension.
- Archive format detection.
- Executable format detection (ELF, PE, Mach-O).
- Image dimensions and format.
- Audio tags, duration, bitrate, and codec.
- Video container, duration, resolution, and codecs.
- On-demand SHA-256 hash; never computed automatically for large trees.

Acceptance criteria:
- Pressing i on a selected entry opens the panel; esc or i closes it.
- Probes run asynchronously and are cancelled when the selection moves.
- The UI never blocks on a slow or large file.
- Unsupported or unreadable formats show partial metadata and a clear message.
- Probes use pure-Go decoders where possible; any external tool is feature-detected, never required.
- Tests use fixture files for every probe; no network or external binaries in the default suite.

Depends on Task(20261210-074151) for selection.
