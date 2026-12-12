<div align="center">

# digo

```
 |      .-. _                |
 |      : ::_;               |
 |    .-' :.-. .--.  .--.    |
 |   ' .; :: :' .; :' .; :   |
 |   `.__.':_;`._. ;`.__.'   |
 |             .-. :         |
 |             `._.'         |
```

**Analyze and manage the files on your disk — from the terminal.**

Digo is a TUI app written in Golang for analyzing and managing the files on the
disk. It can find duplicate files, useless/temp files, show percentages of
different types of files, apply different filters before and after analysis,
and even function as a file explorer.

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go)](https://go.dev)
![Platforms](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey)

</div>

> **Status:** early development — the project skeleton and TUI shell are in
> place; feature screens are being built now. See [Roadmap](#roadmap).

## Features (v1)

- **File explorer** — browse, sort, and inspect the filesystem inside your
  terminal, measure directory sizes, filter and search names or contents,
  refresh automatically when the directory changes, jump to paths, copy paths,
  reveal entries in the OS file manager, and launch duplicate or temp-file
  analyses on any directory.
- **Duplicate finder** — composable AND/OR rules built from size,
  first/last-KB samples (default), full hash, full-bytes comparison,
  exact-name, and media-title clauses (normalized, optional fuzzy) for the
  same video or audio at different qualities or encodings. It can compare
  whole directory trees as well as single files, and an in-app editor builds,
  previews, saves, and runs rule sets. A minimum file size skips tiny files
  before they are scanned.
- **Temp/useless file finder** — built-in and custom patterns, empty files
  and directories, broken symlinks.
- **Terminal sessions** — press `t` in the Explorer to run a real shell in
  the focused directory with a pty and terminal emulator. Sessions float or
  split below/right, multiply, switch from a session list, minimize into a
  footer dock that keeps them running, and close every process on exit. See
  [docs/TERMINAL.md](docs/TERMINAL.md).
- **Mouse support** — click tabs and rows, double click to open or inspect,
  wheel to scroll, right click to go up. Set `ui.mouse = false` to restore
  keyboard-only control.
- **File-type statistics** — percentage breakdowns by count and size, with
  whole-tree and current-directory scopes.
- **Overview** — one scan for totals, top file types, largest files,
  duplicate waste, temp items, special directories, and errors, with section
  links into the detail tabs.
- **Filters** — include/exclude rules by glob, extension, size, and age,
  applied before *and* after analysis.
- **Batch rename and move** — regex or literal rename transforms, prefix and
  suffix rules, sequential numbering, ordered move rules with destination
  templates, previews, collision policies, and session undo.
- **File operations** — create folders and files, rename in place, copy, cut,
  and paste with collision policies, range selection, directory history, and
  editing in `$VISUAL` or `$EDITOR`.
- **Settings screen** — edit theme, start screen, scan depth and workers,
  duplicate and media options, temp patterns, filters, and trash behaviour.
  Saves validate first and write to the loaded TOML file. `E` opens that file in
  `$VISUAL`/`$EDITOR` and applies the result without a restart.
- **Configurable keymap** — rebind the global router and every screen action
  from `[keys]` TOML tables. Startup rejects invalid names and conflicts, and
  the help popup shows the effective keys.
- **Named themes** — 13 built-in palettes (Digo dark/light, Catppuccin,
  Dracula, Nord, Gruvbox, Solarized, Tokyo Night, One Dark, Monokai) with a
  scrollable live-preview picker and custom palette files.
- **File info panel** — metadata, MIME and format sniffing, archive and
  executable detection, image dimensions, audio tags, video details, and
  on-demand SHA-256, with asynchronous probes.
- **Hardware inventory** — host, CPU, memory, GPUs, disks and volumes, and
  network interfaces, with temperatures and SMART health when the OS exposes
  them without extra privileges.
- **Safe deletion** — files go to the OS trash (Recycle Bin on Windows,
  Finder trash on macOS, freedesktop trash on Linux); permanent deletion is
  opt-in and always confirmed.

## Installation

**With Go (1.27+):**

```bash
go install github.com/MPCodeWriter21/digo-tui/cmd/digo@latest
```

**From source:**

```bash
git clone https://github.com/MPCodeWriter21/digo-tui
cd digo-tui
make build   # or: go build -o digo ./cmd/digo
```

**Prebuilt binaries:** download an archive with checksums from
[Releases](https://github.com/MPCodeWriter21/digo-tui/releases) — Linux, macOS,
and Windows on amd64 and arm64.

## Usage

```
digo [path]              # open the Digo TUI at <path> (default: current directory)
digo --config <file>     # use a specific TOML config file
digo --version           # print the build stamp
```

### Keys

| Key | Action |
| --- | --- |
| `tab` / `shift+tab` | next / previous screen |
| `1`–`6` | jump to a screen |
| `?` / `esc` | open / close the floating help popup |
| `q` / `ctrl+c` | quit |

Feature screens add vim-style movement: `j` / `k` and the arrow keys move,
`enter` opens or confirms, and `h` / `l` go back or forward. The help popup
shows the shortcuts for the active tab. See
[docs/KEYBINDINGS.md](docs/KEYBINDINGS.md) for the full per-tab list.

### Configuration

Digo looks for `--config`, then `.digo.toml` in the start directory, then the
user config directory. The schema, defaults, and precedence are documented in
[docs/CONFIGURATION.md](docs/CONFIGURATION.md). Theme names and custom palette
files are documented in [docs/THEMES.md](docs/THEMES.md).

```toml
start_screen = "explorer"

[duplicates]
strategy = "size-samples"
scope = "files"
sample_bytes = 4096
min_size = 4096
fuzzy_threshold = 0.85

[filters]
case_insensitive = false

[[filters.excludes]]
extensions = ["tmp"]
```

## Roadmap

- [x] Project skeleton, build tooling, lint setup
- [x] TUI shell — screens, theme, keybindings
- [x] File explorer
- [x] Analysis engine (walker + filters)
- [x] Duplicate finder with configurable strategies
- [x] Composable AND/OR duplicate rules with an in-app editor
- [x] Whole-directory duplicate detection with one-key copy selection
- [x] Media-title duplicate matching (normalized + optional fuzzy)
- [x] Temp/useless-file finder
- [x] Special-directory recognition (git, venvs, editor and browser profiles)
- [x] Nerd font icons with a config toggle
- [x] File-type percentages
- [x] One-shot overview across every analyzer
- [x] Config file (TOML) + settings screen
- [x] Batch rename and move with pattern rules
- [x] Deep file info panel
- [x] Full hardware inventory screen
- [x] User-configurable keymap per screen
- [x] Named themes with a live-preview picker and custom palettes
- [x] Trash-safe deletion on all platforms
- [x] Embedded terminal sessions with pty, docking, and scrollback
- [ ] v1.0.0 release binaries (GoReleaser)

Tasks are tracked with [Tigo](https://github.com/MPCodeWriter21/tigo) in
`.tigo/` — run `tigo -c list` to see the current work items.

## Development

```bash
make build   # build ./digo
make test    # go test -count=1 ./...
make fmt     # gofmt -w .
make vet     # go vet ./...
make lint    # golangci-lint run
make ci      # format check, vet, test, build
```

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the package layout and the
screen router, and [docs/RELEASE.md](docs/RELEASE.md) for the release steps.

## Contributing

Issues and pull requests are welcome. Please follow Conventional Commits and
keep changes one logical commit each.

## License

[Distributed under the GPL-3.0 License.](LICENSE)
