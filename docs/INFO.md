# File info

Press `i` in the Explorer, Duplicate finder, or Temp files screen to open the
info panel for the focused entry. `esc` or `i` closes it. `j` / `k` move to the
next or previous entry and re-probe it.

Metadata is read synchronously when the panel opens. Content probes and the
SHA-256 hash run asynchronously; their results are discarded if the panel moved
to another path. Large files are never read in full for a probe.

## Metadata

| Field | Source |
| --- | --- |
| Name, extension, size | Directory entry and `Lstat` |
| Type, permissions, read-only | File mode |
| Modified | `ModTime` on every platform |
| Accessed | `Atim` on Linux, `Atimespec` on macOS, `LastAccessTime` on Windows |
| Created | `Ctim` on Linux, `Birthtimespec` on macOS, `CreationTime` on Windows |
| Owner, group | Numeric uid and gid on Unix; not exposed by default on Windows |
| Identity | Inode on Unix; volume serial and file index on Windows |
| Hard links | Link count on every platform |
| Symlink target | `Readlink`, with a broken marker when the target is missing |

Fields that a platform does not expose are omitted rather than shown as an
error.

## Content probes

The first 64 KiB identify the format. Probes then read only the headers or
metadata boxes they need.

- **MIME** from magic bytes first, extension second.
- **Archives:** ZIP, gzip, bzip2, xz, 7-Zip, RAR, tar, and Zstandard.
- **Executables:** ELF, PE, Mach-O, Mach-O universal, WebAssembly, and Java
  class files, with architecture and class where the header carries them.
- **Images:** PNG, JPEG, GIF, BMP, WebP, and TIFF, with pixel dimensions.
- **Audio:** WAV, MP3 with ID3v2 tags, FLAC with Vorbis comments, and Ogg Vorbis
  or Opus, with duration where the container records it.
- **Video:** MP4 and QuickTime via `moov` boxes, Matroska and WebM via EBML
  headers, and AVI via RIFF chunks, with codec, dimensions, duration, and frame
  rate where available.
- **Text:** UTF-8 text is reported as such; other data is reported as binary.

Unsupported or truncated files show the fields that could be read plus a short
message. Probes use the standard library only; no external tool is required.

## Checksum

`h` computes SHA-256 for a regular file. Directories never start a hash.
Hashing streams the file in one pass and the result stays in the panel until it
moves to another path.

## Tests

Fixture files are generated in `internal/info/info_test.go`; the default suite
uses no network and no external binaries. Platform metadata code lives behind
build tags in `internal/info/stat_*.go`.
