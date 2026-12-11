# Batch operations

Batch rename runs from the Explorer over the marked entries, or over the
cursor entry when nothing is marked. The Duplicates and Temp files screens
offer the same dialog for their selected or focused files. It never leaves the
directory that owns each entry.

## Rename

Press `n` in the Explorer to open the Batch rename popup. The popup previews
every old and new name before anything changes.

### Transforms

| Field | Behaviour |
| --- | --- |
| Mode | `find` swaps literal text; `regex` uses a Go regular expression. |
| Find / regex | Text or pattern matched against the full base name, extension included. |
| Replacement | Replacement text. Regex mode accepts capture groups such as `${1}`. |
| Prefix | Text added at the start. |
| Suffix | Text added before the extension of a file; after a directory name. |
| Numbering | Adds a sequence to every name. |
| Start / step / padding | First number, increment, and zero-pad width. |
| Position | `prefix` or `suffix`; a suffix goes before a file extension. |
| Collision | `abort`, `skip`, or `auto-suffix`. |

Transforms run in this order: find/replace or regex, numbering, prefix, suffix.
An empty regex or find field leaves the name unchanged.

### Preview and conflicts

Every row carries a status:

- `✓` the rename is ready.
- `·` the name did not change.
- `!` the name is invalid or conflicts with an existing path.
- `skip` the conflict is ignored by the skip policy.

Names are invalid when they are empty, contain a path separator, end with a
space or dot, exceed 255 bytes, or use a reserved Windows device name.
Conflicts cover a target that exists, another marked entry uses the same
target, or the target is another marked entry. No policy overwrites silently.

`abort` stops the whole batch. `skip` renames the clean rows only.
`auto-suffix` appends ` (2)`, ` (3)`, and so on until the target is free.

Press `a` to apply. The popup closes and the listing or scan reloads. Press
`u` to undo the last batch rename for the rest of the session. A partial run
can be undone as well; entries that were never renamed are unaffected.

## Move

Press `v` in the Explorer, Duplicates, or Temp files screen to open the Batch
move popup for the marked entries or the focused file or group.

### Rules

Rules are ordered. The first rule that matches wins. A glob rule without a
slash matches the file name; a glob with a slash matches the path relative to
the scan root. A regex rule tries the relative path first, then the file name.
Rule patterns follow the same doublestar syntax as filters.

Each rule carries a destination template. A template that ends with `/` keeps
the original name inside that directory; any other template is the full
destination path. Relative destinations start at the scan root; destinations
outside the root are refused.

| Token | Value |
| --- | --- |
| `${name}` / `${stem}` | Base name without the extension |
| `${base}` | Full base name |
| `${ext}` | Extension with the leading dot |
| `${rel}` | Source path relative to the root |
| `${dir}` | Relative directory of the source |
| `${1}` … | Regex capture group |
| `${date}` | Modification date as `YYYY-MM-DD` |
| `${year}` / `${month}` / `${day}` | Modification date fields |

A rule with `mkdir` creates missing destination directories. Without it, a
missing destination directory makes the change invalid.

### Preview and collisions

The preview groups changes by rule and shows the final destination. Entries
that no rule matched stay in place and are listed under `Unmatched`.

Collision policies are `abort`, `skip`, `auto-suffix`, and `overwrite`.
`overwrite` needs a second `m` press, and the popup counts the affected files
before it runs. Destinations shared by selected entries are always refused, so
two sources never land on one path by accident.

`m` applies the plan. After a successful or partial move the screen reloads,
and `u` moves the completed entries back for the rest of the session. A
cross-device move falls back to a copy, verifies the copied tree, and only then
removes the source.
