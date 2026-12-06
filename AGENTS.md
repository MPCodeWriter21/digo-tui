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

## Verification before a commit

```bash
...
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
  [docs/VERSIONING.md](docs/VERSIONING.md). `make version` prints the three
  version lines and the pins.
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
