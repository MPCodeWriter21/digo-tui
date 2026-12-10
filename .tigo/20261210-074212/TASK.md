# Set up GoReleaser and publish v1.0.0 binaries

- STATUS: OPEN
- PRIORITY: 50
- TAGS: release

Prepare release automation and ship v1.0.0.

Acceptance criteria:
- GoReleaser config for Linux, macOS, and Windows on amd64 and arm64.
- Archives include README, LICENSE, and CHANGELOG; checksums published.
- ldflags inject version, commit, and build date.
- Release workflow triggers on v* tags.
- CHANGELOG.md finalised for v1.0.0 and the tag created on master.
- Verify installs with go install and from release archives.
r count, temp patterns, and trash behavior.
- Save writes back to the loaded file; reset restores defaults.
- Validation errors shown in the UI without exiting.
- Unit tests for schema validation and settings updates.

Related: Task(THEMES-TASK).
