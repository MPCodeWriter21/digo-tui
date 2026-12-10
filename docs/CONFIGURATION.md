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
| `start_screen` | string | `"explorer"` | Tab opened at startup: `explorer`, `duplicates`, `temp`, `stats`, `settings`. |
| `ui.show_hidden` | bool | `false` | Show hidden files in listings. |
| `ui.nerd_fonts` | bool | `true` | Render nerd font icons for entries. Set to `false` on terminals without a patched font. |
| `analysis.max_depth` | int | `0` | Directory recursion limit; `0` means unlimited. |
| `analysis.workers` | int | `0` | Scan concurrency; `0` means one worker per CPU. |
| `duplicates.strategy` | string | `"size-samples"` | `size-samples`, `full-hash`, `full-bytes`, `name`, `media-name`, or `media-name-fuzzy`. |
| `duplicates.sample_bytes` | int | `4096` | Bytes sampled from the start and end of a file. |
| `duplicates.min_size` | int | `4096` | Files smaller than this are skipped by the walker and never compared. |
| `duplicates.fuzzy_threshold` | float | `0.85` | Minimum normalized-title similarity for `media-name-fuzzy`, between `0` and `1`. |
| `duplicates.media_tokens` | string list | `[]` | Extra release tags removed when normalizing media titles. |
| `temp.use_builtin_patterns` | bool | `true` | Include the built-in temp and backup patterns. |
| `temp.patterns` | string list | `[]` | Extra glob patterns. Patterns without a slash match names; patterns with a slash match relative paths. |
| `delete.use_trash` | bool | `true` | Send deletions to the OS trash instead of deleting permanently. |

## Example

```toml
theme = "digo-dark"
start_screen = "explorer"

[ui]
show_hidden = false
nerd_fonts = true

[analysis]
max_depth = 0
workers = 0

[duplicates]
strategy = "size-samples"
sample_bytes = 4096
min_size = 4096
fuzzy_threshold = 0.85
media_tokens = ["my-release-group"]

[temp]
use_builtin_patterns = true
patterns = ["*.cache", "**/scratch/*"]

[delete]
use_trash = true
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
  empty strings) stop startup with a clear error.
- Saves are atomic. The current saver writes the typed document, so comments
  in a hand-edited file are not preserved; the settings screen milestone will
  revisit that if round-tripping comments becomes important.
- The Duplicates screen saves `duplicates.min_size` immediately when you press
  `m` and apply a value. The write targets the config file the app loaded
  (`WritePath`), creating it when it does not exist.
