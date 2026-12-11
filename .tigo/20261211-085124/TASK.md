# Open the TOML config in the default editor from Settings

- STATUS: CLOSED
- PRIORITY: 40
- TAGS: config, settings, ui, v1

Add a Settings action that opens the loaded configuration file in the user's editor.

Current limitation: the Settings screen edits common values but cannot reach `[keys]`, filters, or comments. The read-only Keybindings row tells users to edit the file, then makes them find the path and leave the TUI manually.

Requirements:
- Add a configurable Settings action (default key `E`) that opens the loaded config file in `$VISUAL`, then `$EDITOR`, with the same fallback rules as the Explorer editor (`notepad` on Windows, `vi` when available). Reject with a clear status when no editor exists.
- Use the resolved write path, not the read path. When the file does not exist, create it with the current form values first (or from defaults when the form is untouched) before launching the editor, so edits are not lost.
- Suspend the TUI with tea.ExecProcess; restore the alternate screen and redraw afterwards.
- After the editor exits successfully, reload the file and apply changes that can be applied live: keybindings, theme, and the Settings form values. Keep the active screen and unsaved UI state safe; if the file is invalid, keep the current config, show the parse error, and do not overwrite the file.
- If the Settings form has unsaved edits, warn before opening the editor, because saving the form afterwards would overwrite external changes. Offer to save first or cancel; keep the flow simple and keyboard-driven.
- Show the full config path in the Settings footer/hint next to the Keybindings row.
- Tests: editor command resolution order, missing-file creation, invalid TOML keeps the old config and reports the error, successful reload refreshes keys and theme, unsaved-form guard, and editor failure status.
- Docs: add the key to docs/KEYBINDINGS.md, mention the reload behaviour in docs/CONFIGURATION.md, and update README and CHANGELOG.

Acceptance criteria:
- `E` on Settings opens the config file in the user's editor and returns to the same screen.
- A missing config file is created before editing.
- Valid edits reload without restarting; invalid edits leave the running config untouched.
- Unsaved form values are never silently lost.
- Tests cover the editor loop without launching a real editor.

Related: Task(20261210-074211), Task(20261210-074209)
