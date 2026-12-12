# Configuration

Digo reads TOML. Configuration is optional: missing files fall back to the
built-in defaults, which are also the values shown below.

## Discovery order

1. The path passed with `--config`.
2. `.digo.toml` in the start directory.
3. `config.toml` inside the OS user-config directory under `digo/`:
   - Linux: usually `~/.config/digo/config.toml`
   - macOS: usually `~/Library/Application Support/digo/config.toml`
   - Windows: usually `%AppData%\digo\config.toml`

The first existing file is loaded. `--config` may point to a missing file; Digo
then uses defaults and reports it, and a later save creates that file. The
project-local file wins over the user file.

## Schema

| Key | Type | Default | Meaning |
| --- | --- | --- | --- |
| `theme` | string | `"digo-dark"` | Named palette. Unknown names fall back to the default with a warning. |
| `start_screen` | string | `"explorer"` | Tab opened at startup: `explorer`, `overview`, `duplicates`, `temp`, `stats`, `settings`, `system`. |
| `ui.show_hidden` | bool | `false` | Show hidden files in listings. |
| `ui.nerd_fonts` | bool | `true` | Render nerd font icons for entries. Set to `false` on terminals without a patched font. |
| `ui.mouse` | bool | `true` | Enable cell-motion mouse reporting. Set to `false` on terminals that mis-handle mouse reports; this restores keyboard-only behaviour. |
| `ui.theme_dir` | string | user config `themes/` | Directory of custom palette TOML files. See [THEMES.md](THEMES.md). |
| `analysis.max_depth` | int | `0` | Directory recursion limit; `0` means unlimited. |
| `analysis.workers` | int | `0` | Scan concurrency; `0` means one worker per CPU. |
| `analysis.overview_top` | int | `10` | Rows shown for file types, largest files, and special directories in the Overview. `0` uses 10. |
| `duplicates.strategy` | string | `"size-samples"` | `size-samples`, `full-hash`, `full-bytes`, `name`, `media-name`, or `media-name-fuzzy`. Ignored when `duplicates.rules` is set. |
| `duplicates.scope` | string | `"files"` | `files`, `directories`, or `both`. The Duplicates tab toggles it at runtime with `T`. |
| `duplicates.sample_bytes` | int | `4096` | Bytes sampled from the start and end of a file. |
| `duplicates.min_size` | int | `4096` | Files smaller than this are skipped by the walker and never compared. |
| `duplicates.fuzzy_threshold` | float | `0.85` | Minimum normalized-title similarity for `media-name-fuzzy`, between `0` and `1`. |
| `duplicates.media_fuzzy` | bool | `false` | Treat `media-name` as `media-name-fuzzy`. |
| `duplicates.cross_extension` | bool | `true` | Group media titles across container extensions. `false` requires the same extension. |
| `duplicates.media_tokens` | string list | `[]` | Extra release tags removed when normalizing media titles. |
| `duplicates.rules` | array of groups | `[]` | Composable duplicate rules. Each group holds an array of clauses; clauses inside a group are AND-ed, groups are OR-ed. Empty falls back to `duplicates.strategy`. |
| `duplicates.rules[].clauses[].type` | string | required | Clause type: `size`, `size-samples`, `full-hash`, `full-bytes`, `name`, `media-name`, or `media-name-fuzzy`. A type may appear once per group. |
| `duplicates.rules[].clauses[].sample_bytes` | int | `0` | Sample size for a `size-samples` clause. Zero uses `duplicates.sample_bytes`. |
| `duplicates.rules[].clauses[].fuzzy_threshold` | float | `0` | Similarity for a `media-name-fuzzy` clause, between `0` and `1`. Zero uses `duplicates.fuzzy_threshold`. |
| `filters.case_insensitive` | bool | `false` | Match rule globs and extensions without case. Always on for Windows. |
| `filters.includes` | rule list | `[]` | Only entries matching at least one rule are emitted. Empty keeps everything. |
| `filters.excludes` | rule list | `[]` | Matching entries are hidden; matching directories are pruned. |
| `temp.use_builtin_patterns` | bool | `true` | Include the built-in temp and backup patterns. |
| `temp.patterns` | string list | `[]` | Extra glob patterns. Patterns without a slash match names; patterns with a slash match relative paths. |
| `delete.use_trash` | bool | `true` | Send deletions to the OS trash instead of deleting permanently. |
| `terminal.shell` | string | `""` | Shell executable for `t`. Empty uses `$SHELL`, then `%COMSPEC%` or the PowerShell/cmd fallback. See [TERMINAL.md](TERMINAL.md). |
| `terminal.mode` | string | `"floating"` | Where a new terminal docks: `floating`, `bottom`, or `right`. `|` cycles it at runtime. |
| `terminal.scrollback` | int | `2000` | Lines kept above the visible terminal screen. `0` uses 2000. |
| `keys.<screen>.<action>` | string list | built-in | Replace one action's keys. Omitted actions keep their defaults. See [KEYBINDINGS.md](KEYBINDINGS.md) for screen and action names. |

Each filter rule accepts these optional fields; an empty rule matches nothing:

| Field | Type | Meaning |
| --- | --- | --- |
| `pattern` | string | Doublestar glob matched against the full path and the relative path. |
| `extensions` | string list | Extensions with or without the dot. |
| `min_size` / `max_size` | int | Byte bounds; files only. |
| `modified_after` / `modified_before` | string | RFC 3339 timestamps; files only. |

## Example

```toml
theme = "digo-dark"
start_screen = "explorer"

[analysis]
overview_top = 10

[ui]
show_hidden = false
nerd_fonts = true
mouse = true
theme_dir = "~/palettes"

[analysis]
max_depth = 0
workers = 0

[duplicates]
strategy = "size-samples"
scope = "files"
sample_bytes = 4096
min_size = 4096
fuzzy_threshold = 0.85
media_fuzzy = false
cross_extension = true
media_tokens = ["my-release-group"]

# Optional: composable rules replace `strategy`. A group needs every clause;
# any group may match. Here a file group is either the same name and size or
# byte-identical.
[[duplicates.rules]]
[[duplicates.rules.clauses]]
type = "size"

[[duplicates.rules.clauses]]
type = "name"

[[duplicates.rules]]
[[duplicates.rules.clauses]]
type = "full-bytes"

[filters]
case_insensitive = false

[[filters.includes]]
pattern = "**/*.go"

[[filters.excludes]]
extensions = ["tmp"]

[temp]
use_builtin_patterns = true
patterns = ["*.cache", "**/scratch/*"]

[delete]
use_trash = true

[terminal]
# shell = "/bin/zsh"
mode = "floating"
scrollback = 2000

[keys.global]
quit = ["ctrl+q"]

[keys.explorer]
move_down = ["x"]
analysis = ["w"]
```

## Behaviour

- Unknown keys are rejected so typos do not silently fall back to defaults.
- A partial file only overrides the keys it contains; the rest keep their
  defaults.
- Values owned by the UI (`theme`, `start_screen`) fall back to the default
  with a footer warning instead of refusing to start.
- The media strategies read nothing: they group by file name only. Use
  `media-name` for the same movie across containers and qualities, and
  `media-name-fuzzy` when titles contain typos or extra words. Fuzzy groups are
  never selected automatically.
- Invalid values owned by config (`duplicates.strategy`, negative numbers,
  empty strings) stop startup with a clear error. Duplicate rules are checked
  too: every group needs a clause, every clause type must be known, and a type
  may not repeat inside one group.
- Saves are atomic. The current saver writes the typed document, so comments
  in a hand-edited file are not preserved.
- The Settings screen edits these values in place. `s` validates and saves to
  the loaded file, `r` loads defaults without saving, and `esc` reverts to the
  last saved configuration. Validation errors stay on screen; they never exit
  the app. Theme and start-screen changes take effect on the next start.
- `E` on Settings opens the loaded file in `$VISUAL`, then `$EDITOR`, falling
  back to `notepad` on Windows and `vi` when it exists. The file is created from
  the form when missing, and the TUI resumes on the same screen. A successful
  exit reloads the file: the keymap, theme, and screen options apply live, while
  the scan roots and filter sets keep their session values. An invalid file
  keeps the running configuration and reports the parse error. Unsaved form
  edits require a second `E`; the form is saved first. Comments in a
  hand-edited file are not preserved by a later in-app save.
- The Overview runs the file summary, duplicate finder, and temp finder
  concurrently and splits `analysis.workers` between them. See
  [OVERVIEW.md](OVERVIEW.md).
- `[keys]` entries replace the whole key list for one action; omitted actions
  keep their defaults. Invalid names, duplicate keys, conflicts inside a
  screen, and keys reserved by the global router stop startup with an error.
  `ctrl+c` always quits. The Settings screen shows the keymap as read-only with
  the config path, and `?` shows the effective bindings. The `edit_file` action
  (default `E`) opens that file in `$VISUAL`/`$EDITOR`.
- The Duplicates screen saves `duplicates.min_size` immediately when you press
  `m` and apply a value. The same write targets the config file the app loaded
  (`WritePath`), creating it when it does not exist. Its rule editor (`R`)
  validates and saves `duplicates.rules` before it starts a scan. The Settings
  screen shows the persisted rules read-only.
