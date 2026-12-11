# Deletion

Deletion lives in `internal/trash`. The package is headless; screens own
selection and confirmation.

## Modes

| Mode | Behaviour |
| --- | --- |
| `ModeTrash` | Move items to the operating system trash. |
| `ModePermanent` | Remove items immediately. Cannot be undone. |

Trash is the default in the UI. Permanent deletion requires typing `delete` in
the confirmation dialog. The dialog is a centered popup over the listing, so the
current selection stays visible around it. It lists every selected path and
separates the file count from the directory count.

The size line reports known file sizes immediately. Directory sizes are walked
in the background and fill in when ready; while they are pending the popup says
so instead of reporting a misleading `0 B`. Sizes that cannot be read are
reported as unavailable. Trash confirmation uses the warning palette; permanent
deletion uses the error palette and a red border.

Directory copies selected from the Duplicates tab are deleted with the same
flow. Their sizes are already known from the scan, so the dialog lists the
directory count and total size at once. The dialog warns when a selected
directory contains the scan root or the current working directory; it never
skips the confirmation for that case.

## API

```go
result, err := trash.Delete(ctx, paths, trash.ModeTrash)
for _, failure := range result.Failed {
    // report per item; the batch continues
}
```

- Paths are made absolute, cleaned, and de-duplicated.
- Filesystem roots and empty paths are rejected with `ErrInvalidPath`.
- Missing paths are reported as failures.
- One failure never stops the rest of the batch.
- A cancelled context returns the partial result and the context error.
- Existing symlinks are removed, never their targets.

`Result.Succeeded` holds absolute paths. Screens use it to drop deleted files
from their result lists.

## Platform backends

### Linux

Follows the freedesktop.org Trash specification:

- Home-volume files go to `$XDG_DATA_HOME/Trash` (`~/.local/share/Trash` by
  default), with `files/` and `info/` directories created with mode `0700`.
- Files on other volumes use `<mount>/.Trash/<uid>` when the shared `.Trash`
  directory is sticky and owned by the user or root; otherwise they use
  `<mount>/.Trash-<uid>`.
- Each move writes `info/<name>.trashinfo`:

  ```ini
  [Trash Info]
  Path=/absolute/escaped/path
  DeletionDate=2026-12-10T13:45:01
  ```

- `Path` is percent-encoded while slashes stay as separators.
- Name collisions get `.1`, `.2`, and so on, checked against both `files/` and
  `info/`.
- The spec metadata lets desktop file managers restore the original path.

### macOS

- Home-volume files move to `~/.Trash`, which Finder shows.
- Files on other volumes try `<mount>/.Trashes/<uid>` and then fall back to
  `~/.Trash`.
- Cross-volume fallback copies and removes the original.

### Windows

- Uses `SHFileOperationW` from `shell32.dll` with `FOF_ALLOWUNDO`, so items go to
  the Recycle Bin with their original location metadata.
- The shell handles files, directories, and cross-volume moves.
- Confirmation and error dialogs are suppressed; the TUI owns confirmation and
  reporting.

### Other platforms

Trash mode returns `ErrUnsupported`. Permanent deletion still works.

## Cross-filesystem trash

When a rename into the trash fails with a cross-device error, the package:

1. Copies the file or directory tree into the trash directory.
2. Verifies type, symlink target, size, and full file content.
3. Removes the original only after verification succeeds.

If any step fails, the partial trash copy is removed and the original stays in
place.

## Smoke tests

The default suite never touches the real trash. Run the platform smoke test
explicitly:

```bash
DIGO_TRASH_SMOKE=1 go test ./internal/trash -run TestDeleteToTrashSmoke -v
```

On Linux, the freedesktop layout test runs in the normal suite:

```bash
go test ./internal/trash -run TestLinuxTrashSpec -v
```

Manual checks:

1. Start `digo`, open Duplicates, scan, select a file, press `d`, confirm.
2. Verify the item appears in the OS trash and can be restored.
3. Verify the group list drops the removed file.
4. Try permanent deletion: press `d`, then `p`, confirm the dialog rejects
   anything other than the exact word `delete`.
5. Trigger a partial failure by deleting a file you no longer own and confirm
   the other selected files are still removed.
