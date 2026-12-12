# Architecture

Digo is a Bubble Tea application with a small, explicit layer between the CLI,
the configuration, and the screens.

## Startup flow

1. `cmd/digo` parses `digo [path]`, `--version`, and `--config` with Cobra.
2. `internal/app` resolves the start path and configuration, validates the
   values, and selects a palette and start screen.
3. `internal/ui` builds the root model and the screen router.
4. The Bubble Tea program runs in the alternate screen.

`internal/app` is the only package that knows about all the layers. The UI does
not read configuration files, and the config package does not import the UI.

## Terminal sessions

`internal/app` creates one `terminal.Manager` for the process and passes it to
the Explorer. A session owns a pty from `internal/pty`, a `cvt` emulator that
renders its output, and a bounded scrollback buffer. Two goroutines per session
pump pty output into the emulator and the emulator's encoded input back into
the pty. The Explorer reads snapshots and forwards keys; it never starts a
process itself. `Manager.CloseAll` runs on exit and kills every shell.


## Packages

| Package | Responsibility |
| --- | --- |
| `cmd/digo` | CLI surface and process exit codes. |
| `internal/app` | Wiring: path resolution, config, palette, start screen. |
| `internal/ui` | Root model, tab router, header, footer, help popup. |
| `internal/ui/screens` | Tab catalogue, the `Screen` interface, and analysis requests. |
| `internal/ui/overlay` | ANSI-aware centering of popups over screen content. |
| `internal/ui/theme` | Named palettes and the styles derived from them. |
| `internal/config` | TOML schema, defaults, validation, discovery, save. |
| `internal/analyzer` | Parallel walker, duplicate and temp finders, progress, and results. |
| `internal/explorer` | Directory listing, sorting, type labels, and parent navigation. |
| `internal/fileops` | Recursive copy, cross-device move, and unique destination names. |
| `internal/info` | File metadata, content probes, and on-demand SHA-256. |
| `internal/keymap` | Built-in key bindings, user overrides, and conflict checks. |
| `internal/ui/screens/overview.go` | Combined summary over every analyzer. |
| `internal/system` | Read-only hardware, disk, and network inventory. |
| `internal/special` | Directory role detection from names and marker files. |
| `internal/icons` | Nerd font glyphs for files, folders, and special directories. |
| `internal/clipboard` | Platform clipboard backends with fallback and clear errors. |
| `internal/dirsize` | Context-aware recursive directory size walker. |
| `internal/watcher` | Debounced single-directory filesystem watcher built on fsnotify. |
| `internal/search` | Recursive name and content search below a root. |
| `internal/reveal` | Reveal a path in the desktop file manager. |
| `internal/filters` | Include/exclude rules by glob, extension, size, and age. |
| `internal/trash` | OS trash backends, permanent deletion, and cross-volume moves. |
| `internal/pty` | Pseudo-terminal backends: unix ptys and Windows ConPTY. |
| `internal/terminal` | Shell session manager, emulator rendering, scrollback, and cleanup. |
| `internal/pty/ptyfake` | In-memory pty used by manager and UI tests. |
| `internal/platform` | OS path helpers (`~` expansion, user config dir). |
| `internal/version` | Build-stamp formatting. |

Every tab implements the same `Screen` interface. `internal/analyzer`,
`internal/explorer`, `internal/filters`, and `internal/trash` are headless and
feed those screens.

The analysis engine and its filter semantics are documented in
[ANALYSIS.md](ANALYSIS.md). The Explorer is documented in
[EXPLORER.md](EXPLORER.md), the temp finder in [TEMP_FILES.md](TEMP_FILES.md),
special directories and icons in [SPECIAL_DIRS.md](SPECIAL_DIRS.md), and
deletion modes and platform behaviour in [DELETION.md](DELETION.md).

## Screen router

Every tab implements:

```go
type Screen interface {
	Init() tea.Cmd
	Update(tea.Msg) (Screen, tea.Cmd)
	View(styles theme.Styles, width, height int) string
}
```

The catalogue in `internal/ui/screens/catalog.go` fixes the tab order and maps
each screen ID to the `start_screen` config value. The root model owns one
screen instance per tab and delegates messages to the active one. Global keys
(tab switching, help, quit) are handled before delegation.

A screen can implement `screens.AnalysisRunner` to accept a directory chosen
elsewhere. The Explorer returns a `screens.AnalysisRequest`; the router switches
to the target tab and forwards the root to its `Analyze` method.

A screen can also implement `screens.HelpProvider` to list its shortcuts. The
help popup combines that list with the global bindings and overlays it on the
current screen. `internal/ui/overlay` centers the bordered box and cuts the
base by visible width, so ANSI colors and wide characters do not break the
layout. Keyboard reference: [KEYBINDINGS.md](KEYBINDINGS.md).

Unimplemented tabs use `screens.Placeholder`, which renders the descriptor's
description and roadmap. Replacing a placeholder means returning a real
`Screen` from the router's construction path.

## Theme registry

`internal/ui/theme` keeps an ordered slice of `Palette` values. `Default`,
`Get`, `List`, and `Names` are the only lookup entry points; styles are rebuilt
from a palette with `NewStyles`. `Register` appends a palette or replaces one
with the same name. `LoadDir` reads custom `*.toml` palettes, skips invalid
files with a per-file error, and the app registers them before resolving the
configured theme.

The Settings theme picker previews by sending a `screens.ThemePreview` message;
the router rebuilds its styles without touching the configuration. Only `s`
writes the form, so browsing themes never saves.

## Configuration

`config.Locator` resolves an explicit `--config` path, then `.digo.toml` in the
start directory, then the user config directory. `Load` decodes on top of the
defaults and rejects unknown keys. `Save` writes atomically through a temporary
file in the destination directory.

The configuration schema and precedence are documented in
[CONFIGURATION.md](CONFIGURATION.md).

## Build stamp

`internal/version` holds three variables replaced at link time:

```text
internal/version.Version
internal/version.Commit
internal/version.Date
```

The Makefile fills them from `git describe`, the short commit, and the commit
date. `go run` and plain `go build` keep the `dev` defaults.

## Testing

The unit tests cover config discovery, overlay, validation, and round trips;
path expansion; version formatting; theme lookup; screen parsing; the tab
router, help toggle, and view sizing; parallel walking, depth limits,
cancellation, symlinks, progress, and filter matching. Rendering snapshots are
intentionally omitted until the feature screens settle.
