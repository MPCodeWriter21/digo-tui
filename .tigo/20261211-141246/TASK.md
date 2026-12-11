# Improve Duplicate Finder ordering, navigation, and clarity

- STATUS: CLOSED
- PRIORITY: 55
- TAGS: ui, duplicates, v1

The Duplicates list mixes the file and directory sections badly and shows overlapping data.

Problems:
- Duplicate directories appear last, after exact file groups and fuzzy title groups. Directory groups are the larger and safer win, so they must come first.
- Navigation is broken around the section dividers. After entering the directories section, pressing k cannot return to the single-file selection: the cursor moves forward onto the divider, then forward again onto the row below it.
- A file that is part of a duplicate directory group also appears in the single-file exact or fuzzy group. The same bytes are reported twice and a delete action could remove them twice.

Work:
- Order the flattened rows: duplicate directories first, then exact file groups, then fuzzy title groups. Give each section a header with its group count and wasted size.
- Add distinct visuals: a colored section header per group kind, tree connectors for copies and files, a selected-row gutter marker, and a right-aligned size column.
- Step the cursor past section dividers in the direction of travel so k and j leave the section they entered, and keep jumpGroup and the mouse path consistent with the same rule.
- In the analyzer, drop files that sit inside a reported directory copy from the file and fuzzy groups, then re-prune groups below two files.
- Update the analyzer scope test, the duplicates rendering/navigation tests, and the docs.

Acceptance:
- k from the first file row of the file section reaches the last directory row in one press.
- No path appears in both a directory group and a file group.
- gofmt, go vet, golangci-lint, and the full test suite pass.
