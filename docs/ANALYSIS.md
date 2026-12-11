# Analysis engine

`internal/analyzer` walks a tree and emits entries for the finders and the
statistics screen. `internal/filters` decides which entries and directories the
walk should keep.

## Walking

```go
result, err := analyzer.Walk(ctx, analyzer.Options{
	Root:        "/some/directory",
	Workers:     8,        // 0 = one per CPU, capped at 256
	MaxDepth:    0,        // 0 = unlimited
	MinFileSize: 0,        // 0 = emit every file
	Filters:     set,
	Progress:    onProgress,
	Visit: func(entry analyzer.Entry) error {
		// called from one goroutine, in arrival order
		return nil
	},
})
```

Semantics:

- `Root` must be an existing directory. The root itself is not emitted.
- `MaxDepth` counts levels below the root. `MaxDepth = 1` emits the root's
  children but does not descend into child directories.
- `MinFileSize` skips regular files below the threshold before `Visit`, so they
  are not emitted, counted in `Result.Files`, or included in `Result.Bytes`.
  Directories and symlinks are still emitted.
- Workers read directories in parallel. Entries arrive unordered; callers sort
  or group them.
- `Visit` is called serially, so it needs no locking. A visitor error stops the
  walk and is returned.
- Symlinks are emitted with `KindSymlink`, `LinkTarget`, and `LinkBroken`, and
  are not followed by default. `FollowSymlinks` resolves the target, marks
  directories by real path, and prevents loops.
- Per-path errors (permission denied, a vanished entry) are appended to
  `Result.Errors`. Only context cancellation stops the scan.
- A cancelled scan returns the partial result and the context error.
- `Result.Bytes` counts regular files only.

## Filters

Filters use doublestar globs:

| Pattern | Matches |
| --- | --- |
| `*.log` | file name in any directory |
| `deep/*.log` | relative path `deep/a.log` only |
| `**/*.log` | any depth |
| `**/*.{log,txt}` | alternatives |

A pattern without a slash is matched against the base name. Patterns with a
slash are matched against the slash-normalised path relative to the walk root.
Matching is case-sensitive unless `Set.CaseInsensitive` is true.

A rule can also require:

- `Extensions` such as `.log` or `log`.
- `MinSize` and `MaxSize` in bytes; `0` means no bound.
- `ModifiedAfter` and `ModifiedBefore` timestamps.

All conditions in one rule must match. Rules are OR-ed inside the include and
exclude lists. Any exclude match wins.

Directories:

- A directory matching an exclude rule is pruned and its contents are not
  visited. To prune `node_modules`, exclude the directory itself, for example
  `**/node_modules`; `**/node_modules/**` excludes the contents.
- An include rule hides a directory from results but does not stop the walk;
  children are still inspected so a matching file deep inside is found.
- Size and time conditions never match directories, because their size and
  timestamps are not meaningful for filtering.

The same `Set.Allows` matcher works on post-analysis candidates by constructing
a `filters.Target` for each result.

## File-type statistics

`analyzer.AnalyzeTypes` walks a tree like the duplicate finder and groups
regular files by lower-case extension. Files without an extension, including
dotfiles such as `.gitignore`, share the `(none)` type. Each type carries its
file count, byte total, and one-decimal percentages of the scanned file count
and scanned byte total. Types sort by size, count, and extension; the
Statistics screen can re-sort them by count. The same walker filters and depth
limits apply, so excluded files are not counted.

## Overview

`analyzer.AnalyzeOverview` runs the file summary, `FindDuplicates`,
`FindTempFiles`, and special-directory detection for one root. The first three
scans run concurrently under one context; the worker budget is split between
them. The file summary walk collects totals, type totals, largest files, empty
files and directories, and broken symlinks. Special-directory detection probes
each directory after the scans and sizes every match with `dirsize`.

`OverviewResult` carries the combined totals, type list, largest files,
duplicate summary, temp summary, special directories, errors, and duration.
`OverviewProgress` reports the active phase and the four-stage completion count.
A cancelled run returns the partial result with the context error. The UI
consumes this through the Overview tab; see [OVERVIEW.md](OVERVIEW.md).

## Progress

`ProgressFunc` receives snapshots at most every 100 ms or every 512 emitted
entries, plus one final snapshot. Each snapshot carries entry counts, byte
totals, the error count, and the most recent path.

## File info

Results in the Duplicate finder and Temp files screens open the same file info
panel as the Explorer. Press `i` on a file or item to inspect its metadata and
content probes; see [INFO.md](INFO.md).

## Duplicate finding

`analyzer.FindDuplicates` walks the root and groups files with these strategies:

| Strategy | Key | Reads |
| --- | --- | --- |
| `size-samples` (default) | size + SHA-256 of the first and last sample bytes | yes |
| `full-hash` | size + SHA-256 of the whole file | yes |
| `full-bytes` | size + byte-by-byte equality | yes |
| `name` | full name + size | no |
| `media-name` | media class + normalized title | no |
| `media-name-fuzzy` | `media-name` plus similar titles per media class | no |

### Composable rules

The single strategy is a shortcut for one rule group. `duplicates.rules`
replaces it with an ordered list of groups in disjunctive normal form: clauses
inside one group are AND-ed and the groups themselves are OR-ed. Each existing
strategy is available as a clause:

| Clause | Matches |
| --- | --- |
| `size` | the same size |
| `size-samples` | the same size and the same sample SHA-256 |
| `full-hash` | the same size and the same full SHA-256 |
| `full-bytes` | the same size and byte-identical contents |
| `name` | the same full name (plus the size when combined with `size`) |
| `media-name` | the same media class and normalized title |
| `media-name-fuzzy` | `media-name` plus similar titles per media class |

`size-samples` accepts `sample_bytes` and `media-name-fuzzy` accepts
`fuzzy_threshold`; zero falls back to the matching `duplicates.*` default.
Clauses run from cheapest to most expensive, and hashes or byte comparisons are
cached once per file per run and shared by every group. A group that matches
only `name` reads nothing. Groups that share a file are merged into one result
group.

Press `R` in the Duplicates tab to edit the rules: add or remove clauses and
groups, cycle clause types, edit parameters, and toggle AND/OR between a clause
and its predecessor. `s` validates the set, writes it to the config file, and
starts a scan. The Settings tab lists the persisted rules read-only; edit them
with `R` or in the TOML file. See [KEYBINDINGS.md](KEYBINDINGS.md).

Size-samples reads the whole file when it is at most twice the sample size, so
small files never produce false matches from an overlapping or missing sample.
The default sample is 4 KiB per end and the default minimum file size is 4 KiB.
Files below the minimum are skipped by the walker, so they are not counted,
hashed, or compared. `min_size = 0` includes empty files, which all match each
other by content.

Rules that apply to every strategy:

- Only regular files are considered. Symlinks are never followed or counted.
- Hard-link aliases are detected by device and inode (volume and file index on
  Windows) and count once, so aliasing does not inflate wasted space.
- Groups need at least two files. Content and name groups share a size, so
  `Wasted` is `size * (files - 1)`. Media groups treat the largest file as the
  copy to keep, so `Wasted` is the total size minus the largest file.
- Groups sort by wasted space, then size, then the first relative path. Files
  inside a group sort by relative path.
- Name matching compares the full name including the extension and the file
  size. Case is sensitive on Linux and insensitive on Windows and macOS.
- Media matching only covers known video (`mkv`, `mp4`, `avi`, `webm`, and
  similar) and audio (`flac`, `mp3`, `m4a`, and similar) containers. Files in
  the same media class with the same normalized title form an exact group
  regardless of extension. Video and audio never group together.
  `duplicates.cross_extension = false` requires the same extension.
  `duplicates.media_fuzzy = true` runs the fuzzy strategy when the configured
  strategy is `media-name`.
- A cancelled scan returns the partial result and the context error.
- Files that cannot be read are reported in `Result.Errors` and skipped.
- `DuplicateProgress` phases are `scanning`, `preparing`, `comparing`, and
  `done`. Scanning counts emitted entries; preparing removes hard-link aliases;
  comparing hashes or compares candidates.
- Preparing and comparing report processed file counts and processed bytes,
  throttled like walk progress. The Duplicates screen renders these counts with
  a spinner, a determinate progress bar, and for scanning an animated
  indeterminate bar.

### Media titles

Media normalization lowercases the name, drops the extension, turns separators
and punctuation into spaces, collapses whitespace, and removes known release
tags: resolution, source, codec, HDR, audio, language, edition, and common
release-group markers. Years, seasons (`S01E02`), and episode numbers survive.
`duplicates.media_tokens` extends the built-in dictionary.

`media-name-fuzzy` additionally compares normalized titles within one media
class with a character-bigram similarity score. Titles at or above
`duplicates.fuzzy_threshold` (default `0.85`) are grouped. Fuzzy groups are
returned separately in `DuplicateResult.FuzzyGroups` with their similarity
score, and the Duplicates screen lists them under a divider. Select-all never
selects a fuzzy group; selecting one takes an explicit key press.

### Duplicate directories

Set `duplicates.scope = "directories"` or `"both"`, or press `T` in the
Duplicates tab to cycle files, directories, and both. With a directory scope,
the matcher walks the tree bottom-up and builds one signature per directory
from the sorted child names, entry kinds, sizes, file content keys, and
symlink targets; modification times are ignored. File content keys come from
the same rule engine as the file matcher, so `full-hash` or `full-bytes` gives
a byte-identical comparison while the default samples only the first and last
4 KiB. Symlinks are never followed: a link is compared by its stored target,
and a broken link is distinct from a working one. Empty directories compare as
empty.

Files below `duplicates.min_size` still take part in directory comparison;
the minimum only filters the file list. Filters and `analysis.max_depth` prune
the walk first, so a pruned entry is absent from every tree. Hard-link aliases
borrow the content key of the file they alias.

Every directory with at least two identical trees becomes a group. Groups sort
parents first, and a group whose copies sit inside an already reported tree is
dropped, so an identical parent does not flood the result with its children.
`DirectoryResult.DirectoryGroups` carries one shared nested file list per
group; `Wasted` is the copy size times the extra copies.

Directory rows render the group header, one row per copy root, and the shared
nested file list. `D` selects the oldest copy of every group, keeping at least
one copy; `N` selects all but the newest copy. Space toggles one copy root.
Deleting a directory uses the same trash confirmation as files and lists the
directory count and total size; the dialog warns when a selected directory
contains the scan root or the current working directory.

The Duplicates list orders duplicate directories first, then exact file
groups, then fuzzy title groups. A file that sits inside a reported directory
copy is left out of the file and fuzzy groups, because that tree already
counts its bytes; the surviving file groups are re-pruned below two files.
Without this the same bytes appeared as two independent sets and a delete
action could remove them twice.

The Explorer can start a duplicate or temp-file scan on a directory with `a`;
the router switches to the target tab and calls its `Analyze` method. Scans
started that way replace any scan already running on that tab. Each analysis
carries a run number, so late progress or results from the replaced scan are
ignored.

The Duplicates screen starts scans on demand (`enter` or `s`), shows live
progress, lists groups, and tracks selections. Press `m` to change the minimum
size; accepted forms include bytes, `4k`, `1.5 MiB`, and `2G`. The change is
saved to the loaded config file and filters the current groups immediately.
Files below the minimum are skipped by the walker on the next scan. Selected
files can be moved to the OS trash or permanently deleted through the
confirmation dialog; see [DELETION.md](DELETION.md).

## Temp and useless files

`analyzer.FindTempFiles` uses the same walker and filter set. It collects
pattern matches, empty files, empty directories, and broken symlinks, then
groups them by category. Pattern matching and category rules are documented in
[TEMP_FILES.md](TEMP_FILES.md).
