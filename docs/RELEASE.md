# Release

Releases are batched and published from `master`. The GoReleaser workflow
publishes a GitHub release when a `v*` tag is pushed. The workflow is separate
from `CI`, so it runs even while `CI` is disabled.

## Before tagging

```bash
gofmt -l .          # no output
go vet ./...
go test -count=1 ./...
golangci-lint run
```

1. Confirm `CHANGELOG.md` has the release under `## [1.0.0] - YYYY-MM-DD` and
   `## [Unreleased]` is empty above it.
2. Confirm the build stamp locally:
   `make build && ./digo --version`.
3. Commit the final changes on `master`.

## Tag and publish

```bash
git tag -a v1.0.0 -m "digo v1.0.0"
git push origin v1.0.0
```

The `Release` workflow runs GoReleaser and creates a GitHub release with:

- `digo_<version>_<os>_<arch>` archives, `.zip` on Windows and `.tar.gz`
  elsewhere, for Linux, macOS, and Windows on amd64 and arm64.
- `checksums.txt` with SHA-256 digests.
- Archives containing `README.md`, `LICENSE`, `CHANGELOG.md`, and the
  keybinding, configuration, and system docs.

The tag is annotated, so `git describe --tags` drives local build stamps.

## Verify the release

```bash
# Install from source at the tag.
go install github.com/MPCodeWriter21/digo-tui/cmd/digo@v1.0.0

# Or download an archive for the platform and run it.
tar -xzf digo_1.0.0_linux_amd64.tar.gz
./digo --version
```

`digo --version` prints the version, commit, and build date injected by
GoReleaser. Check that `checksums.txt` matches the downloaded archive.

## Local snapshot

GoReleaser is not installed in this sandbox. With the tool installed, a local
build that does not publish:

```bash
goreleaser release --snapshot --clean
```

The configuration lives in `.goreleaser.yaml`; the workflow lives in
`.github/workflows/release.yml`.
