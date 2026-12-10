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

Batch move is tracked as a separate task.
