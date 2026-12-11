# Themes

Digo ships a registry of named palettes. Pick one with `theme` in the config, or
open Settings, focus `Theme`, and press `enter` to browse the list. The picker
previews the highlighted palette immediately, but nothing is written until `s`
saves the configuration. `esc` cancels the preview and restores the palette that
was active before the picker opened.

An unknown theme name falls back to `digo-dark` with a footer warning.

## Built-in palettes

| Name | Description |
| --- | --- |
| `digo-dark` | Default dark palette. |
| `digo-light` | Default light palette. |
| `catppuccin-mocha` | Catppuccin Mocha (dark). |
| `catppuccin-latte` | Catppuccin Latte (light). |
| `dracula` | Dracula (dark). |
| `nord` | Nord (dark). |
| `gruvbox-dark` | Gruvbox (dark). |
| `gruvbox-light` | Gruvbox (light). |
| `solarized-dark` | Solarized (dark). |
| `solarized-light` | Solarized (light). |
| `tokyo-night` | Tokyo Night (dark). |
| `one-dark` | Atom One Dark. |
| `monokai` | Monokai (dark). |

Names are case-insensitive. The palette applies the next time the UI redraws,
so a preview needs no restart; a saved config loads the same palette at
startup.

Every line is filled with the palette background and foreground, so a light
palette stays light even when the terminal itself uses a dark background.

## Custom palettes

Put `*.toml` files in the custom theme directory. The directory is
`ui.theme_dir` when set; otherwise it is the `themes` subdirectory of the user
config directory (`~/.config/digo/themes` on Linux,
`~/Library/Application Support/digo/themes` on macOS, and
`%AppData%\digo\themes` on Windows).

Each file defines one palette:

```toml
name = "my-theme"
description = "My custom palette"

background = "#101010"
foreground = "#eeeeee"
accent = "#5cc8ff"
muted = "#888888"
border = "#333333"
selection = "#223344"
selected = "#1a2a3a"
error = "#ff5555"
success = "#55ff88"
warning = "#ffcc55"
```

- `name` must start with a letter or digit and use only letters, digits, dots,
  dashes, or underscores.
- Every color must be `#rgb` or `#rrggbb`.
- `description` is optional and defaults to `Custom theme`.
- Unknown fields are rejected.

A custom palette with the same name as a built-in one replaces it, so a file can
tune a shipped theme without touching the application. Duplicate names inside
the directory are rejected.

Invalid files are skipped and reported in the footer; the remaining palettes
still load. A missing directory is not an error.
