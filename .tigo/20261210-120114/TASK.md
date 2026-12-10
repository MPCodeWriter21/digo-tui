# Add per-tab help and a floating help popup

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: ui, help, ux

Give every tab its own keybind list and help page instead of one shared list.

Screens expose their bindings through an optional interface; the root help shows global shortcuts plus the active tab's shortcuts. Placeholder tabs show a short note.

Render help as a centered floating popup with a border over the current screen content, using ANSI-aware overlay compositing so the underlying view stays visible around the box. Update the help popup tests and docs.
