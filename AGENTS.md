# AGENTS.md

## What this repository is

Digo (`digo`) is a cross-platform terminal UI application for analyzing and
managing the files on a disk, written in Go. Version 1 ships:

- A **file explorer** — navigate, sort, inspect, and search the filesystem.
- A **duplicate finder** — configurable strategies (size → first/last-KB samples
  by default; full hash, full-bytes comparison, and name-based modes selectable).
- A **temp/useless-file finder** — built-in and user-defined patterns, empty
  files/directories, broken symlinks.
- **File-type statistics** — percentages by count and size.
- **Filters** — include/exclude rules applied before and after analysis.
- **Safe deletion** — trash by default; permanent deletion behind explicit
  confirmation.

The Go module is `github.com/MPCodeWriter21/digo-tui`; the binary is `digo`.

## Stack

- **Go 1.27.x** (toolchain pinned in `go.mod`), pure Go — no cgo; the release
  builds cross-compile with `GOOS`/`GOARCH` for Linux, macOS, and Windows
  (amd64 + arm64).
- **TUI:** [Bubble Tea](https://github.com/charmbracelet/bubbletea)
  (Elm-architecture model/update/view) with
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) styling and
  [Bubbles](https://github.com/charmbracelet/bubbles) components.
- **CLI entry:** [Cobra](https://github.com/spf13/cobra) — `digo [path]` opens
  the TUI; `--version` prints the build stamp.
- **Config:** TOML via [go-toml/v2](https://github.com/pelletier/go-toml/v2),
  stored under the OS user-config dir, editable in the in-app settings screen.
- **Trash/delete:** `internal/trash` — freedesktop.org Trash spec on Linux,
  Finder trash on macOS, Recycle Bin on Windows; permanent delete is opt-in and
  always confirmed.
- **Lint:** golangci-lint.

## Commands

This sandbox ships no Go toolchain; bootstrap it and always run go through the
wrapper (see [docs/GO_IN_SANDBOX.md](docs/GO_IN_SANDBOX.md)):

```bash
bash scripts/go-sandbox/setup.sh              # once per sandbox, ~1 min
bash scripts/go-sandbox/with-go.sh go build ./...
bash scripts/go-sandbox/with-go.sh go vet ./...
bash scripts/go-sandbox/with-go.sh go test -count=1 ./...
bash scripts/go-sandbox/with-go.sh gofmt -l . # no output = clean
```

On a machine with Go installed, the same commands run without the wrapper.
A Makefile wraps them: `make build`, `make test`, `make fmt`, `make lint`,
`make clean`.

## Layout

```
cmd/digo/            entry point (main.go)
internal/app/        application wiring, screen router
internal/ui/         Bubble Tea models, views, Lip Gloss theming
internal/explorer/   file explorer: listing, navigation, sorting
internal/analyzer/   analysis engine: walker, duplicate finder,
                     temp-file finder, type statistics
internal/filters/    include/exclude filter engine (pre + post analysis)
internal/trash/      cross-platform trash/delete backends
internal/config/     TOML config load/save, defaults
internal/platform/   OS-specific path/platform helpers
docs/                documentation
scripts/go-sandbox/  Go toolchain bootstrap for this sandbox
skills/              agent skill docs (Tigo)
.tigo/               Tigo task store
tmp/                 scratch (gitignored)
```

## Versioning

Semantic Versioning, tags `vMAJOR.MINOR.PATCH` on `master`.

- `CHANGELOG.md` follows Keep a Changelog; update it in the same commit as the
  change.
- The build stamp is `git describe --tags --always --dirty` injected via
  `-ldflags` at build time.

## Verification before a commit

```bash
bash scripts/go-sandbox/with-go.sh gofmt -l .          # must be empty
bash scripts/go-sandbox/with-go.sh go vet ./...
bash scripts/go-sandbox/with-go.sh go test -count=1 ./...
golangci-lint run                                      # when a binary is available
```

Docs live in `docs/`; keep them true to the code. Do not commit secrets,
dist files, and temp files.

## Task Management (Tigo)

Tasks are tracked with [Tigo](https://gitlab.com/CodeWriter21/tigo) in `.tigo/`.
See `skills/TIGO_SKILL.md` for the full command reference and pitfalls (always
use `tigo -c <subcommand>`; bare `tigo` opens the TUI).
Tasks are proper issues/tickets with well explained descriptions.
Tasks can be referenced in other tasks' description with this syntax: `Task(TASK_ID)`
Tasks (titles and descriptions) are written in English.
A commit convention is to include a Task-ID if the commit is related to a
specific task and to use `tigo(TASK-ID): ...` messages if a commit is only about
creating or modifying tasks; if it does more, choose the proper prefix.
Tasks should be committed after their creation and they should be closed and committed
in the same commit that completes them.

```bash
# List open tasks (sorted by priority)
tigo -c list

# Show task details
tigo -c show <id>

# Create a task
tigo -c create "Title" --priority 80 --tags "tag1,tag2" --description "Description"

# Close/opens a task
tigo -c close <id>
tigo -c open <id>

# Edit a task
tigo -c edit <id> --priority 90 --status closed

# Search tasks
tigo -c search <query>

# Filter by tag
tigo -c list --tag phase1
```

You may use the Tigo skill: `skills/TIGO_SKILL.md`

## Conventions

- Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`...), one
  logical change per commit.
- [CHANGELOG.md](CHANGELOG.md) follows Keep a Changelog 1.1.0; update
  it in the same commit as the change it describes.
- Releases are **batched, not per change**: tag only a meaningful batch (a
  completed feature, a contract/schema change, a security fix) or when asked.
  Small fixes, docs and pin bumps accumulate under `[Unreleased]` and deploy
  from the branch; the stamp shows the commit sha until the next release.
- Docs live in `docs/`; keep them concise and non-duplicative — link to
  the other docs instead of copying them.
- Never commit secrets.
- Temp/scratch files go in `tmp/` (gitignored).
- Always make sure the docs stay up to date with the codebase.
- The agent may always consult the user for decisions and ask to add more
  suggested changes to make the more improvement; no matter how little the
  improvement might be.
- Prefer separate commits to one commit jammed with different changes.
- If formatting changes unrelated files to the commit, do not worry about it
  and commit them all. Do not revert files just because the formatter formatted
  them.
