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

> **Status:** early development — v1 is being built now. See [Roadmap](#roadmap).

## Features (v1)

- **File explorer** — browse, sort, and inspect the filesystem inside your
  terminal.
- **Duplicate finder** — configurable strategies: size + first/last-KB
  samples (default), full hash, full-bytes comparison, name-based matching.
- **Temp/useless file finder** — built-in and custom patterns, empty files
  and directories, broken symlinks.
- **File-type statistics** — percentage breakdowns by count and size.
- **Filters** — include/exclude rules applied before *and* after analysis.
- **Safe deletion** — files go to the OS trash (Recycle Bin on Windows,
  Finder trash on macOS, freedesktop trash on Linux); permanent deletion is
  opt-in and always confirmed.

## Installation

> Binaries will be published with the v1.0.0 release.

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
digo [path]     # open the Digo TUI at <path> (default: current directory)
digo --version  # print the build stamp
```

*(Keybinding reference and screenshots will land here with the first usable build.)*

## Roadmap

- [ ] Project skeleton, build tooling, lint setup
- [ ] TUI shell — screens, theme, keybindings
- [ ] File explorer
- [ ] Analysis engine (walker + filters)
- [ ] Duplicate finder with configurable strategies
- [ ] Temp/useless-file finder
- [ ] File-type percentages
- [ ] Config file (TOML) + settings screen
- [ ] Trash-safe deletion on all platforms
- [ ] v1.0.0 release binaries (GoReleaser)

Tasks are tracked with [Tigo](https://github.com/MPCodeWriter21/tigo) in
`.tigo/` — run `tigo -c list` to see the current work items.

## Contributing

Issues and pull requests are welcome. Please follow Conventional Commits and
keep changes one logical commit each.

## License

[Distributed under the GPL-3.0 License.](LICENSE)
