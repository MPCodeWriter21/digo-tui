# Overview

The Overview tab runs every analyzer on one directory and reports the result in
one place. Use it when you want to understand what a tree contains before
opening the detail tabs.

Start it with `enter` or `s` on an empty Overview tab. From the Explorer, `O`
opens the Overview tab and scans the focused directory immediately, or `a` then
`Full overview` does the same from the analysis menu.

## Report

The report contains:

- Totals: regular files, directories, bytes, elapsed time, and scan errors.
- File types: the largest types by size with counts and both percentages.
- Largest files: the biggest regular files with size and modification time.
- Duplicates: group count, file count, wasted bytes, and the active strategy.
- Temp and useless files: item count and bytes, split into pattern matches,
  empty files, empty directories, and broken symlinks.
- Special directories: recognised projects and caches with their total size.
- Errors: permission and vanished-path problems, capped at 25 rows.

The number of rows in the type, largest-file, and special-directory sections is
`analysis.overview_top`; `0` means 10.

## Navigation

| Key | Action |
| --- | --- |
| `enter` | Start the analysis, or open the focused section link |
| `s` | Start or rerun the analysis |
| `r` | Rerun the analysis |
| `c` | Cancel the running analysis |
| `j` / `k` | Move down / up |
| `g` / `G` | First / last row |

Section links switch to the matching detail tab and run its analysis on the
same root:

- File types and the type rows open Statistics.
- The duplicates summary opens the Duplicate finder.
- The temp summary opens Temp files.
- A largest file or special directory opens the file info panel.

All bindings are configurable under `[keys.overview]`; see
[KEYBINDINGS.md](KEYBINDINGS.md).

## How it runs

The overview starts the file summary, duplicate finder, and temp finder
concurrently. The configured worker count is split between them so the total
stays near `analysis.workers`. Special-directory detection and sizing runs after
the scans, using the same worker budget; it probes marker files and totals each
match separately.

One cancel action stops every stage. A cancelled run keeps the partial report
and marks it as cancelled. Filters, depth limits, the duplicate minimum size,
and the configured duplicate strategy apply exactly as they do in the detail
tabs.
