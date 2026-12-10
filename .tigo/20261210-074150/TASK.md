# Bootstrap project skeleton, build tooling, and CI

- STATUS: CLOSED
- PRIORITY: 95
- TAGS: milestone-1, infra

Create the Go module and repository scaffolding for Digo.

Acceptance criteria:
- go.mod pins Go 1.27.x and module path github.com/MPCodeWriter21/digo-tui.
- cmd/digo entry point with path argument, --version, and --config.
- Internal package layout matches AGENTS.md.
- Makefile targets: build, test, fmt, vet, lint, run, clean.
- GitHub Actions CI runs gofmt, go vet, go test -race, and builds on Linux, macOS, Windows.
- Build stamp injected via ldflags (version, commit, date).
- CHANGELOG.md started.
