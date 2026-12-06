# AGENTS.md

## What this repository is

...

## Stack

- **Golang 1.27.0** with ...
- ...

## Commands

```bash
go vet ./...
# ...
```

## Layout

```
src/...
```

## Versioning

Semantic Versioning, tags `vMAJOR.MINOR.PATCH` on `master`.

- `CHANGELOG.md` follows Keep a Changelog; update it in the same commit as the
  change.
- The build stamp is `git describe --tags --always --dirty` from the
  superproject scripts.

## Tasks

Tasks are tracked with [Tigo](https://github.com/MPCodeWriter21/tigo) in
`.tigo/`.
Use `tigo -c <subcommand>` (bare `tigo` opens the TUI). Task text is English.

```bash
tigo -c list
tigo -c create "Title" --priority 80 --tags "design,frontend" --description "..."
tigo -c close <id>
```

## Verification before a commit

```bash
...
```

Docs live in `docs/`; keep them true to the code. Do not commit secrets,
dist files, and temp files.
