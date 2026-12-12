# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Embedded terminal sessions: `t` in the Explorer starts a real shell in the
  focused directory through a unix pty or Windows ConPTY. Sessions render
  through a terminal emulator with bounded scrollback, dock as a floating
  popup, a bottom split, or a right split (`|`), run in parallel with numbered
  IDs, switch from a session list that shows the shell, state, directory, and
  last output line, and keep running while minimized into footer chips. Split
  modes shrink the listing to the free space instead of painting over it. A
  focused session receives every key, including `q`, `tab`, digits, and plain
  letters such as `T` and `D`; `ctrl+\` detaches and focuses it again.
  ``alt+` `` minimizes or restores it without detaching, in both the focused
  and detached states. A shell that exits after `exit` closes its pane
  automatically instead of leaving a dead screen. Closing a running session
  asks first, and every pty and process is killed on exit.
  `terminal.shell`, `terminal.mode`, and `terminal.scrollback` configure it.
  See [docs/TERMINAL.md](docs/TERMINAL.md).
- The help popup splits shortcuts into titled sections and scrolls with `j`/
  `k`, arrows, `pgup`/`pgdown`, `home`/`end`, and the wheel, so the full list
  stays readable in small terminals.
- Settings opens the loaded TOML file in `$VISUAL`, then `$EDITOR`, with `E`
  (configurable as `settings.edit_file`). A missing file is created from the
  form first, the TUI suspends while the editor runs, and a successful exit
  reloads the file so keybindings, theme, and screen options apply without a
  restart. An invalid file keeps the running configuration and reports the
  parse error. If the form has unsaved edits, the first press asks for
  confirmation and the second saves the form before opening the file.
- Overview tab that runs the file summary, duplicate finder, temp finder, and
  special-directory detection on one directory, then reports totals, top file
  types, largest files, duplicate waste, temp items, empty entries, broken
  symlinks, special directories, and scan errors. Section rows open the matching
  detail tab or the file info panel; `analysis.overview_top` sets the row limit.
  The Explorer opens it with `O` or from the analysis menu.
- Composable duplicate rules: `duplicates.rules` holds rule groups whose
  clauses are AND-ed while the groups are OR-ed. Each former strategy is a
  clause type with its own parameters, and a rule editor in the Duplicates tab
  (`R`) builds, validates, saves, and scans with any combination without
  editing TOML. Clauses run cheapest first and hashes or byte comparisons are
  cached once per file and shared by every group. Existing `duplicates.strategy`
  values keep their behavior.
- Mouse support across the TUI: cell-motion reporting is on by default and
  `ui.mouse = false` restores keyboard-only control. Tabs, list rows, settings
  fields, and theme rows respond to clicks; wheel scrolls the active list;
  double click opens, inspects, or activates. Destructive dialogs still require
  keyboard confirmation and a click outside cancels them.
- Whole-directory duplicate detection: `duplicates.scope` selects files,
  directories, or both. Trees are compared bottom-up by relative paths, entry
  kinds, sizes, symlink targets, and the file rules; a matching parent
  suppresses its nested matches. The Duplicates tab renders directory groups
  with copy roots and a shared nested file list, `D` selects one copy per
  group, `N` selects all but the newest, and deletion uses the trash dialog
  with a warning when a directory contains the scan root or the working
  directory.
- Named theme registry with 13 palettes: the Digo dark and light defaults,
  Catppuccin Mocha and Latte, Dracula, Nord, Gruvbox dark and light, Solarized
  dark and light, Tokyo Night, Atom One Dark, and Monokai.
- Scrollable theme picker in Settings. Moving the cursor previews the palette
  live; enter chooses it for the form, esc cancels the preview, and only `s`
  saves the configuration.
- Custom palettes from `*.toml` files in `ui.theme_dir` or the user config
  `themes/` directory. Files are validated, duplicates and unknown fields are
  rejected, and invalid files are reported without hiding the rest.

### Changed

- Every tab paints a clickable action row in place of the old blank spacer:
  `[back] [forward] [up] [reload] [analyze] [menu]` in Explorer and
  `[scan] [cancel]` plus tab options in Duplicates, Temp files, Statistics, and
  Overview. The list geometry does not move.
- The Duplicates list shows duplicate directories before exact file groups and
  fuzzy title groups, with colored section headers, tree connectors, and a size
  column. Moving up out of the file list no longer sticks on the section
  divider.
- Directory-copy members are removed from the file and fuzzy duplicate groups,
  so the same bytes are not reported and deleted twice.

### Fixed

- Light themes now paint the full screen background instead of leaving the
  terminal's dark background visible behind the text.
- The theme picker keeps its border and rows inside small terminals and no
  longer cuts styled row text mid-sequence.
- Tab clicks hit the exact rendered cell. Each tab now counts its styled padding
  and the one-cell separator, so clicking the `files` in `Temp files` no longer
  opens Statistics.
- Right click in Explorer opens a context menu instead of navigating to the
  parent; the mouse back and forward buttons follow the Explorer history.

## [1.0.0] - 2026-12-11

### Added

- GoReleaser configuration and a tag-triggered release workflow. Builds cover
  Linux, macOS, and Windows on amd64 and arm64, with SHA-256 checksums,
  archives that include the README, license, changelog, and key docs, and
  version, commit, and build date injected with `-ldflags`.
- Project skeleton: Go module, `cmd/digo` entry point, and the `internal/`
  package layout.
- TUI shell with a top tab bar for Explorer, Duplicates, Temp files,
  Statistics, and Settings, plus descriptive roadmap placeholders.
- Fixed dark theme with a palette registry ready for named themes.
- Keyboard navigation with Tab/Shift+Tab, number keys, a help view, and
  `q`/Ctrl+C to quit.
- User-configurable keymap: override the global router and per-screen actions
  under `[keys]` in the TOML config. Invalid names, duplicate keys, conflicts
  inside one screen, and keys reserved by the global router fail startup with a
  clear error. The help popup renders the effective keys, and Settings shows
  the keymap read-only with the config path.
- TOML configuration loading with defaults, validation, atomic saves, and
  project-local (`.digo.toml`) and user-config discovery.
- Parallel analysis walker with configurable workers, depth limits,
  cancellation, throttled progress, collected path errors, and symlink
  recording with optional loop-safe following.
- Reusable include/exclude filter engine with doublestar globs, extension,
  size, and age rules for pre- and post-analysis filtering.
- Duplicate finder with size-sample, full-hash, full-bytes, and name
  strategies, hard-link alias handling, grouped wasted-space totals, and
  cancellable scans with throttled progress.
- Batch rename from the Explorer with regex or literal find/replace, prefix and
  suffix transforms, and sequential numbering. A preview table reports
  conflicts and invalid names; abort, skip, and auto-suffix policies never
  overwrite silently. `u` undoes the last successful or partial run for the
  rest of the session.
- Deep file info panel in the Explorer, Duplicate finder, and Temp files
  screens. It reports metadata, platform identity fields, symlink targets, MIME
  type, archive and executable formats, image dimensions, audio tags and
  duration, video codecs and dimensions, and an on-demand SHA-256. Probes are
  pure Go, run asynchronously, and stale results are discarded when the
  selection moves.
- Hardware inventory tab (key `6`). It reports the host, CPU, memory, GPUs,
  mounted and logical disks, and network interfaces. Collection runs
  asynchronously with a refresh action, and sections degrade independently on
  platforms that do not expose a field. Linux reads sysfs and `/proc`; macOS
  uses sysctl, `df`, and `system_profiler`; Windows uses one PowerShell/WMI
  call. Temperatures and SMART health are shown only when exposed without
  extra privileges.
- Explorer file operations: rename the focused entry, create folders and empty
  files, copy, cut, and paste whole files and directory trees. Paste reports
  collisions and supports abort, skip, auto-suffix, and explicitly confirmed
  overwrite; overwrite stages the new entry first so a failure keeps the old
  one. Cut copies, verifies, and then deletes when a rename crosses devices.
  A range selection, selection inversion, directory history, home jump, and
  `$VISUAL`/`$EDITOR` integration accompany the operations. External editors
  suspend the TUI so full-screen editors run normally.
- Batch move with ordered glob or regex rules and destination templates.
  The first matching rule wins; the preview groups changes by rule and lists
  unmatched entries. Rules can be added, removed, and reordered in the popup.
  Abort, skip, auto-suffix, and explicitly confirmed overwrite policies cover
  collisions. Cross-device moves copy, verify, and then delete the source; `u`
  restores the completed moves.
- Editable Settings screen with theme and start-screen choices, scan depth and
  worker limits, duplicate and media options, temp patterns, trash behaviour,
  save validation that stays in the UI, defaults reset, and revert. Saving
  writes the loaded TOML file atomically.
- TOML filter rules for includes and excludes by glob, extension, size, and
  age. Case-insensitive matching is always on for Windows and configurable
  elsewhere; the Duplicates, Temp files, and Statistics screens apply them.
- Media-title duplicate strategies: `media-name` groups video or audio files
  with the same normalized title across container extensions, and
  `media-name-fuzzy` adds similar-title groups within one media class with a
  configurable threshold. Normalization strips quality, source, codec, HDR,
  audio, language, edition, and release-group tags. Fuzzy groups are listed in
  a separate section, show their similarity, and are never selected by
  select-all. New `duplicates.fuzzy_threshold` and `duplicates.media_tokens`
  settings extend the matcher.
- Duplicates screen with on-demand scans, live progress, group navigation, and
  selection. Press `m` to change the minimum file size; the value is saved to
  the config file and filters current groups immediately.
- File explorer with size, modified time, and type columns, name/size/modified
  sorting, hidden-file toggle saved to the config, parent navigation, external
  file opening, selection, and confirmed trash/permanent deletion.
- Temp and useless-file finder with broad built-in patterns, user patterns from
  `temp.patterns`, empty files, empty directories, broken symlinks, live scan
  progress, grouped selection, and bulk deletion.
- Statistics screen with per-extension file counts, byte totals, count and
  size percentages, and size bars. It supports whole-tree and single-directory
  scopes, sorts by size or count, and uses the shared filters and depth limits.
- Special-directory recognition for git repositories, Python virtual
  environments, Node and Go and Rust projects, `node_modules`, VS Code
  configuration, Chrome and Firefox profiles, IPython profiles, Cargo target
  directories, and cache directories. Explorer and Temp files rows show a short
  role label.
- Nerd font icons for files, folders, and recognized directories in the
  Explorer, Temp files, and Duplicates listings, controlled by the new
  `ui.nerd_fonts` setting (default `true`).
- Explorer analysis menu: `a` runs the duplicate finder or temp-file finder on
  the focused directory, or the Explorer's current directory when the cursor
  is on a file. Choosing an entry switches tabs and starts the scan.
- Per-tab help pages with a floating, bordered popup centered over the current
  screen. Screens expose their own shortcut lists through `HelpProvider`.
- Chrome, Chromium, and Edge user-data roots (`Local State` plus a `Default`
  profile directory) are recognized as Chrome profiles, so they keep the
  browser icon and label.
- Path copying in the Explorer, Duplicates, and Temp files screens: `y` copies
  the focused path, `Y` copies selected paths, and the status line reports the
  result. Clipboard backends cover Windows, macOS, and Linux.
- `A` selects all rows and `esc` clears the selection in the Explorer,
  Duplicates, and Temp files screens.
- `J` / `K` jump between duplicate groups and temp categories, and `o` reveals
  the focused entry in the desktop file manager.
- `z` toggles background directory sizes in the Explorer. Sizes fill in as they
  finish and are cached for the session, so navigation, hidden-file changes, and
  toggling `z` reuse them; `r` recomputes them.
- The Explorer watches its current directory and refreshes the listing when
  files are created, renamed, modified, or removed, keeping the cursor,
  selection, scroll position, and cached sizes.
- Explorer search: `/` filters the current listing by name, `f` searches names
  recursively, and `c` searches names and file contents. Results support
  keyboard navigation and jump to the matched entry.
- `J` jumps to a typed or pasted full or relative path.
- Trash package: freedesktop.org trash on Linux, Finder trash on macOS, and the
  Recycle Bin on Windows, with a verified copy fallback across filesystems.
- Deletion from the Duplicates screen: trash by default, permanent deletion
  behind a typed confirmation, and per-item failure reporting.
- `digo [path]`, `--version` build stamp, and `--config` override.
- Makefile targets and GitHub Actions CI for formatting, vetting, tests, and
  cross-platform builds.

### Changed

- Delete confirmation is now a centered popup over the current screen. It lists
  the selected paths, separates files from directories, fills in directory
  sizes in the background, uses the warning palette for trash, and uses the
  error palette for permanent deletion.
- Help now shows global shortcuts plus the active tab's shortcuts instead of a
  single shared list, and it overlays the current screen rather than replacing
  it.
- Listings now show focus with an accent background and selected rows with a
  compact gutter mark and subtle background, replacing the four-character
  `[ ]` marker. Explorer parent navigation focuses the directory that was just
  left.
- The default duplicate minimum file size is now 4 KiB. The walker skips
  smaller files entirely, and the Duplicates screen can change the value with
  `m` without editing the config by hand.
- Duplicate scans now report preparation and comparison progress with processed
  file counts, processed bytes, a spinner, and progress bars. The static
  scanning notice no longer replaces live status.

### Fixed

- Number keys and other printable keys now reach an open input dialog instead
  of switching tabs.
- Size sorting in the Explorer now uses the computed directory sizes instead of
  treating every directory as zero.
- Directory-size progress no longer replaces the entry count in the Explorer
  status line.
- The Explorer keeps a separator between the directory kind tag and the size
  column, so labels such as `node` no longer touch the byte count.
- Deleting a directory no longer reports `0 B`. The confirmation uses the
  computed directory size and the final status says `empty` when the removed
  tree had no bytes.
- Explorer rows keep the full modified time when nerd fonts are enabled, and
  the size, type, and time columns stay aligned for long names, wide
  characters, and sizes from bytes to gibibytes.
- The help popup no longer paints a different background behind shortcut
  descriptions.

[Unreleased]: https://github.com/MPCodeWriter21/digo-tui/compare/v1.0.0...HEAD
[1.0.0]: https://github.com/MPCodeWriter21/digo-tui/releases/tag/v1.0.0
