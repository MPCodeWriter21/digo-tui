# Analysis engine

`internal/analyzer` walks a tree and emits entries for the finders and the
statistics screen. `internal/filters` decides which entries and directories the
walk should keep.

## Walking

```go
result, err := analyzer.Walk(ctx, analyzer.Options{
	Root:     "/some/directory",
	Workers:  8,        // 0 = one per CPU, capped at 256
	MaxDepth: 0,        // 0 = unlimited
	Filters:  set,
	Progress: onProgress,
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

## Progress

`ProgressFunc` receives snapshots at most every 100 ms or every 512 emitted
entries, plus one final snapshot. Each snapshot carries entry counts, byte
totals, the error count, and the most recent path.
