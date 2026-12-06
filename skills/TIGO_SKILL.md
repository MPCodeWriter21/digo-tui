# Tigo task tracker — command reference

Practical reference for using [Tigo](https://github.com/MPCodeWriter21/tigo).
Every command shown here was verified against the latest tigo binary
with `tigo -c help <subcommand>`.

## 1. What Tigo is, and where tasks live

Tigo is the issue tracker for this project. A task is a real ticket with a title,
priority, tags and a prose description — not a TODO comment.

Tasks live in **`.tigo/`:

```
.tigo/
  config.yaml            # repo defaults
  20261021-130121/       # task id == directory name
    TASK.md              # the task itself
```

### On-disk format (`.tigo/<id>/TASK.md`)

```markdown
# Admin toast notifications render behind the sidebar (stacking/z-index)

- STATUS: CLOSED
- PRIORITY: 70
- TAGS: bug, ui

User report: toast/snackbar notifications in the admin panel render BELOW/BEHIND
the side bar ...

Acceptance criteria:
- Every admin-panel toast renders above the persistent sidebar ...
```

- Line 1 — the title as an H1.
- Then the metadata block: `- STATUS:`, `- PRIORITY:`, `- TAGS:` (one line each).
- Then a blank line and the free-form description (markdown, multi-paragraph).

## 2. The ONE canonical invocation form

> **Always `tigo -c <subcommand>`.**

`-c` is Tigo's non-interactive CLI mode. Running **bare `tigo`** starts the **TUI**,
which grabs the terminal and blocks an agent or a script until you quit it with `q`.
There is no flag that makes the TUI non-blocking.

```bash
tigo -c list          # correct
tigo                  # WRONG - interactive TUI, hangs automation
```

To read the CLI's own help, use `tigo -c help` / `tigo -c help <subcommand>`.
**Never** `tigo -c create --help` — see [Pitfalls](#8-pitfalls).

Also: **run tigo from the repository root** (where `.tigo/` exists). Started from a
directory without a `.tigo/` folder, tigo silently falls back to the user's main
store — the task is created there, never appears in `.tigo/`, and is lost.

## 3. Command cheat sheet

Flags below are transcribed from the real `tigo -c help <subcommand>` output.

| Command | Purpose | Flags |
| --- | --- | --- |
| `tigo -c help [cmd]` | Show help (top level or per command) | — |
| `tigo -c create <title>` | Create a new task | `--priority <n>`, `--tags <t1,t2>`, `--due <date>`, `--description <text>` |
| `tigo -c show <id>` | Full details of one task | — |
| `tigo -c list` | List tasks | `--status <status>`, `--tag <tag>`, `--priority-min <n>`, `--priority-max <n>`, `--sort <field>`, `--limit <n>` |
| `tigo -c edit <id>` | Change fields of a task | `--title <t>`, `--priority <n>`, `--tags <t1,t2>`, `--due <date>`, `--description <text>`, `--status <open\|closed>` |
| `tigo -c close <id>` | Set status to `CLOSED` | — |
| `tigo -c open <id>` | Set status to `OPEN` | — |
| `tigo -c delete <id>` | Permanently delete a task | — |
| `tigo -c search <query>` | Search title / description / tags | `--status <status>`, `--limit <n>` |
| `tigo -c tags` | Task counts per tag | `--status <status>`, `--sort <name\|count>` |
| `tigo -c top <n>` | Top n tasks by priority | `--status <status>` |
| `tigo -c next` | Next task due | `--status <status>` |
| `tigo -c overdue` | Overdue tasks | `--status <status>` |
| `tigo -c stats` | Totals (total / open / closed / overdue) | — |

Common details:

- `--status` accepts `open`, `closed`, `*`, or a comma-separated list
  (e.g. `--status open,closed`). **Default is `open`.**
- `list --sort` accepts `id`, `priority`, `due-date`, `title`; the default comes
  from `config.yaml` (`priority`).
- `--due` accepts free text (`tomorrow`, `next week`) or `YYYY-MM-DD`.
- `--tags` is a comma-separated list and **replaces** the whole tag set on `edit`.
- `--priority` is an integer (0–100); the repo default is `50`.

### Verified help output

`tigo -c help`:

```
  help [cmd]              Show help for a command
  create <title>          Create a new task
  list                    List tasks
  show <id>               Show task details
  edit <id>               Edit a task
  delete <id>             Delete a task
  open <id>               Set a task's status to OPEN
  close <id>              Set a task's status to CLOSED
  tags                    Show task counts per tag
  top <n>                 Show top n tasks by priority
  next                    Show the next task due
  overdue                 Show overdue tasks
  search <query>          Search tasks by title/description/tags
  stats                   Show task statistics

Use 'help <cmd>' for detailed usage of a specific command.
```

`tigo -c help create`:

```
Usage: create <title> [--priority <n>] [--tags <t1,t2>] [--due <date>] [--description <text>]
  Create a new task with the given title and optional attributes.

Examples:
  tigo -c create "Fix login bug"
  tigo -c create "Write docs" --priority 80 --tags documentation,urgent
  tigo -c create "Buy groceries" --due tomorrow --priority 30
  tigo -c create "Release v2.0" --priority 100 --due 2026-12-31 --tags release
```

`tigo -c help list`:

```
Usage: list [--status <status>] [--tag <tag>] [--priority-min <n>] [--priority-max <n>] [--sort <field>] [--limit <n>]
  List tasks, optionally filtered and sorted.
  --status: open, closed, *, or comma-separated (default: open)
  --sort: id, priority, due-date, title (default: from config)

Examples:
  tigo -c list
  tigo -c list --status open
  tigo -c list --status *
  tigo -c list --status open,closed
  tigo -c list --tag urgent --priority-min 50
  tigo -c list --sort priority --limit 5
```

`tigo -c help edit`:

```
Usage: edit <id> [--title <t>] [--priority <n>] [--tags <t1,t2>] [--due <date>] [--description <text>] [--status <open|closed>]
  Edit an existing task. Only provided fields are changed.

Examples:
  tigo -c edit 20260630-123456 --priority 90 --status closed
  tigo -c edit 20260630-123456 --title "New title" --tags bug,frontend
  tigo -c edit 20260630-123456 --due "next week" --description "Updated description"
```

`tigo -c help search`:

```
Usage: search <query> [--status <status>] [--limit <n>]
  Search tasks by title, description, or tags.
  --status: open, closed, *, or comma-separated (default: open)

Examples:
  tigo -c search database
  tigo -c search urgent --status open --limit 5
  tigo -c search bug --status open,closed
```

`tigo -c help delete`:

```
Usage: delete <id>
  Permanently delete a task.

Examples:
  tigo -c delete 20260630-123456
```

`tigo -c help show` / `close` / `open`:

```
Usage: show <id>
  Show the full details of a task.

Usage: close <id>
  Set the task's status to CLOSED.

Usage: open <id>
  Set a task's status to OPEN.
```

### Output shapes

Mutating commands print a one-line confirmation — capture the id from `create`:

```
Created task 20261021-130121: Admin toast notifications render behind the sidebar (stacking/z-index)
Updated task 20261021-130121
Closed task 20261021-130121
Opened task 20261021-130121
Deleted task 20261021-130121
```

`tigo -c list` prints one line per task:

```
20261014-070813 OPEN P:85 Parent: post-launch audit sweep ... [audit, tracking]
20261021-130121 CLOSED P:70 Admin toast notifications ... [bug, ui]
```

i.e. `<id> <STATUS> P:<priority> <title> [<tags>]`, with `DUE:<when>` appended when a
due date is set. Default sort is priority descending.

`tigo -c show <id>` prints a fielded block:

```
ID:          20261021-130121
Title:       Admin toast notifications render behind the sidebar (stacking/z-index)
Status:      CLOSED
Priority:    70
Tags:        bug, ui
Description:
  ...
```

## 4. Task ids and cross-references

- Id format: `<YYYYMMDD-HHMMSS>` — a creation timestamp, e.g. `20261021-130121`.
  It is also the task's directory name under `.tigo/`.
- Ids are **generated by Tigo**. Never hand-write an id or hand-edit a `.tigo/`
  directory name; find the real id with `tigo -c list` / `tigo -c search`.
- To reference another task from inside a description, use the syntax
  `Task(TASK_ID)`:

  ```
  Depends on Task(20261014-002428)
  ```

  This is what the task bodies in `.tigo/` actually use, and it is the way to
  express dependencies between tickets.

## 5. House conventions

**Language.** Task titles and descriptions are written in **English**.

**Descriptions are real tickets.** State the problem (user report), the expected
behaviour, where the code is (concrete paths/functions), and **acceptance criteria**
plus the tests you will write. "Fix the bug" is not an acceptable description.

**Commit convention.** Conventional Commits, one logical change per commit.

| Change | Commit message |
| --- | --- |
| Only creating/modifying tasks | `tigo(<TASK-ID>): create task "..."` |
| Only closing a task | `tigo(<TASK-ID>): close task (<short summary>)` |
| Code change that implements a task | regular prefix + the Task-ID, e.g. `docs: ... (Task 20261021-130128)` |

**Task lifecycle.** A task must be **committed right after it is created**, and it
must be **closed and committed in the same commit that completes the work**.

**Never commit secrets.** keep real keys/tokens out of task descriptions too (they are committed
with the ticket).

## 6. Recipes

### Create a task and commit it

```bash
tigo -c create "Admin toast notifications render behind the sidebar" --priority 70 --tags "bug,ui" --description "User report: toasts render behind the sidebar. Find the toast mechanism, compare the stacking context with the Sidebar drawer z-index, fix so toasts render above the sidebar and modals in LTR and RTL. Acceptance criteria: regression test added."
git add .tigo/<NEW-ID>
git commit -m "tigo(<NEW-ID>): create task \"Admin toast notifications render behind the sidebar\""
```

(Replace `<NEW-ID>` with the id printed by `create`. On PowerShell, keep the command
on one line — `\` is not a line continuation there, the backtick is.)

A `--description` may span several lines; they are stored verbatim as paragraphs in
`TASK.md`, so `-` bullets and `Task(<id>)` references survive. On PowerShell, put a
long description in a file (e.g. `tmp/description.md`, which is gitignored) and pass
it as one argument: `--description (Get-Content -Raw tmp/description.md)`.

### Close a task and commit the close

```bash
tigo -c close 20261021-130121
git add .tigo/20261021-130121
git commit -m "tigo(20261021-130121): close task (toasts above sidebar bc02848)"
```

### List open tasks, filter by tag

```bash
tigo -c list                       # all open tasks, priority desc
tigo -c list --tag landing         # only tasks tagged landing
tigo -c list --tag bug --priority-min 50
tigo -c list --sort priority --limit 5
tigo -c tags --sort count          # how many open tasks per tag
```

### Search

```bash
tigo -c search "toast"
tigo -c search "release" --status open,closed --limit 20
```

### Delete a junk task (cleanup path)

```bash
tigo -c list                       # 1. find the id of the junk task
tigo -c delete 20261021-143338     # 2. permanently remove it (and its .tigo/<id>/ dir)
git add -A .tigo && git commit -m "chore(tigo): remove accidental task"
```

`delete` is permanent — there is no undelete. Use it only for tasks you created by
mistake (e.g. a `--help` junk task), never for real work.

### Recover from the TUI mistake

```bash
# 1. If you ran bare `tigo`, quit the TUI by pressing q (Ctrl+C also exits).
# 2. Check whether anything was created by accident:
tigo -c list
tigo -c list --status *            # includes closed ones
tigo -c search "help"              # look for a task titled --help
# 3. Remove any junk:
tigo -c delete <junk-id>
```

## 7. Typical task lifecycle

1. `tigo -c create ...` → capture the id → `git add .tigo/<id>` → commit
   `tigo(<id>): create task "..."`.
2. Implement the change (usually in a submodule branch).
3. Merge the submodule branch into its mainline, pin the submodule in the
   superproject.
4. `tigo -c close <id>` → `git add .tigo/<id>` → commit
   `tigo(<id>): close task (...)` — the same commit that completes the work.
5. Mention the Task-ID in the code commit message (e.g. `fix: ... (Task <id>)`).

## 8. Pitfalls

| Pitfall | What happens | What to do |
| --- | --- | --- |
| **Bare `tigo`** | Opens the interactive TUI, which blocks the agent/script | Always `tigo -c <subcommand>` |
| **`tigo -c create --help`** | Tigo swallows the unknown flag into the title and **creates a junk task titled `--help`** | Read help with `tigo -c help create`; delete the junk with `tigo -c delete <id>` |
| **Running tigo outside the repo root** | Tigo falls back to a scratch/demo store under the OS temp dir; the task never lands in `.tigo/` | `cd` to the repo root (where `.tigo/` lives) first |
| **Inventing ids / hand-editing `.tigo/` paths** | Broken links, task not found | Ids are auto-generated; look them up with `tigo -c list` |
| **`tigo -c list` shows open tasks only** | Closed tasks look "missing" (`show_closed: false` in `config.yaml`, and `--status` defaults to `open`) | Use `tigo -c list --status closed` or `--status *` |
| **Closing a task before the work is merged** | The ticket says done while the fix is not in mainline | Close it in the superproject only after the submodule branch is merged |
| **`--tags` on `edit` replaces the set** | Existing tags silently dropped | Always pass the full intended tag list |
| **No locking between agents** | Two agents can create/edit/delete at the same time | Re-read `tigo -c list` before acting; never close or delete a task you did not create |
| **Leaking secrets into a description** | Keys/tokens get committed with the ticket | Redact; refer to the env var name only |

## 9. Quick reference

```bash
tigo -c list                                  # open tasks, priority desc
tigo -c list --tag <tag>                      # open tasks with a tag
tigo -c list --status closed                  # closed tasks
tigo -c list --status *                       # everything
tigo -c show <id>                             # one task in detail
tigo -c search <query>                        # full-text search
tigo -c create "<title>" --priority <n> --tags "a,b" --description "<text>"
tigo -c edit <id> --priority <n> --status closed
tigo -c close <id>                            # mark done
tigo -c open <id>                             # reopen
tigo -c delete <id>                           # permanently remove
tigo -c help [cmd]                            # help (never `create --help`)
```
