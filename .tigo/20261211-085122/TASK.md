# Add a general directory analysis overview

- STATUS: CLOSED
- PRIORITY: 65
- TAGS: analysis, ui, v1

Add a single overview that runs every analyzer on a directory and reports the result in one place.

Current limitation: Duplicates, Temp files, Statistics, and the Explorer each run their own scan. Users who want to understand a directory must switch tabs and scan repeatedly. There is no one-shot report that says what is large, duplicated, useless, empty, or broken.

Requirements:
- Add an Overview tab to the tab bar. Its default state explains what it does and waits for a start action.
- Run the full analysis for the current start path, or the Explorer's working directory when invoked from the Explorer.
- Reuse the existing engines: analyzer.Walk, FindDuplicates, FindTemp, AnalyzeTypes, dirsize, special-directory detection, and empty/broken-symlink detection. Do not fork the scanning logic.
- Run the independent finders concurrently under one cancellation context, bounded by analysis.workers. A single progress area shows phase, entries seen, bytes, and errors. One key cancels everything.
- Overview report sections:
  - Totals: files, directories, bytes, elapsed time, scan errors.
  - Type breakdown: top file types by size with count and percentage, using the Statistics engine.
  - Largest files: top N regular files with path, size, and modification time.
  - Duplicates: group count, file count, wasted bytes, and the matching strategy.
  - Temp files: item count and reclaimable bytes, split by pattern or empty item.
  - Empty files and empty directories.
  - Broken symlinks.
  - Special directories (git repos, virtualenvs, editor and browser profiles, node_modules, caches) with their sizes.
  - Permission and vanished-path errors, grouped and capped.
- Top-N limits are configurable (default 10) and pages fit the terminal.
- Results stay in memory for the session; a refresh key reruns the analysis. Filter, depth, worker, and minimum-size settings from config apply.
- Navigation: moving in a section and pressing enter jumps to the matching detail tab (Duplicates, Temp, Stats) or opens the file info panel. The Explorer action that starts an overview switches to the Overview tab.
- Render a compact summary suitable for a narrow terminal and a detailed layout when space allows.
- Tests: aggregation math (bytes, percentages, wasted bytes), empty tree, permission-error tree, cancellation mid-scan, section navigation, and top-N limits.
- Docs: add docs/OVERVIEW.md, update docs/ANALYSIS.md, docs/KEYBINDINGS.md, README, and CHANGELOG. Add an explorer action and keymap entry for starting the overview.

Acceptance criteria:
- One action runs every analysis and produces a complete overview without visiting other tabs.
- Progress and cancellation cover the whole run, not each finder separately.
- The report identifies the largest file types and files, duplicate waste, temp files, empty items, broken symlinks, special directories, and scan errors.
- Sections with results link to the existing detail screens.
- All tests pass, including race tests for the concurrent scan.

Related: Task(20261211-081620), Task(20261211-081632)
