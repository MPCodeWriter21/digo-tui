# Make keybindings user-configurable

- STATUS: CLOSED
- PRIORITY: 35
- TAGS: ui, config, enhancement

Allow users to override keybindings from TOML config.

Acceptance criteria:
- Keymap schema for global navigation and per-screen actions.
- Defaults match the built-in vim plus arrow scheme.
- Conflicts and invalid key names are rejected with clear errors.
- Help view reflects the effective keymap.
- Settings screen shows the keymap read-only with a path hint for editing.
- Unit tests for parsing, conflict detection, and help rendering.
