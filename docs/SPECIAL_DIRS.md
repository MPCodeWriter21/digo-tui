# Special directories and icons

Digo labels well-known directory roles instead of showing every folder the
same way. Detection lives in `internal/special`, glyphs in `internal/icons`.

## Recognized roles

| Kind | Label | Detected from |
| --- | --- | --- |
| Git repository | `git` | A `.git` directory with `HEAD` and `objects`, or a `.git` file starting with `gitdir:`. The `.git` directory itself is also recognized. |
| Python virtual environment | `venv` | `pyvenv.cfg` in the directory. |
| Node project | `node` | `package.json` with at least one of `name`, `version`, `scripts`, `dependencies`, or `devDependencies`. |
| Node modules | `modules` | The directory name `node_modules`. |
| Go module | `go` | `go.mod` in the directory. |
| Rust project | `rust` | `Cargo.toml` in the directory. |
| VS Code configuration | `vscode` | `.vscode` with a settings, tasks, launch, extensions, or keybindings file; or a user directory with `settings.json` plus `keybindings.json` or `globalStorage`. |
| Chrome profile | `chrome` | `Preferences` plus `History`, `Bookmarks`, `Cookies`, or `Login Data`. A Chrome, Chromium, or Edge user-data root is also recognized when it has `Local State` and a `Default` directory with `Preferences`, `History`, `Bookmarks`, `Cookies`, or `Login Data`. |
| Firefox profile | `firefox` | `prefs.js` plus `places.sqlite`. |
| IPython profile | `ipython` | `.ipython` or `ipython` with `profile_default`, `ipython_config.py`, or `history.sqlite`. |
| Cargo target | `cargo target` | A `target` directory with `CACHEDIR.TAG` and a `debug` or `release` directory. |
| Cache | `cache` | `CACHEDIR.TAG` in any other directory. |

Manifest checks take priority over repository checks, so a Go module inside a
git repository shows `go`. Invalid manifests never match: a broken
`package.json` is not a Node project.

Detection reads names, checks marker files one level below the candidate, and
bounds manifest reads. It never recurses into child directories.

## Icons

With nerd fonts enabled, every listing row starts with a glyph:

- Folders use their role icon when recognized, otherwise a folder icon.
- Files use a glyph chosen by name and extension: language files, images,
  archives, media, documents, configuration, lockfiles, binaries, and common
  names such as `Dockerfile`, `go.mod`, and `Cargo.toml`.
- Unknown files keep the generic file glyph.

The Explorer, Temp files, and Duplicates screens share the same helper, so an
entry keeps its icon and label across screens. Text labels are always shown, so
recognition still works when icons are off.

## Configuration

```toml
[ui]
nerd_fonts = true
```

`ui.nerd_fonts` defaults to `true`. Set it to `false` on terminals without a
nerd font; listings then render text only. The value is read at startup, so
restart Digo after editing the file.
