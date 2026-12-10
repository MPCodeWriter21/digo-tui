// Package version formats the build stamp injected at link time.
package version

import "strings"

// These values are overridden with -ldflags at build time. The defaults keep
// `go run` and test builds working without a stamp.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// String returns the one-line build stamp printed by `digo --version`.
func String() string {
	name := strings.TrimSpace(Version)
	if name == "" {
		name = "dev"
	}

	details := make([]string, 0, 2)
	if commit := strings.TrimSpace(Commit); commit != "" && commit != "none" {
		details = append(details, "commit "+commit)
	}
	if date := strings.TrimSpace(Date); date != "" && date != "unknown" {
		details = append(details, "built "+date)
	}

	stamp := "digo " + name
	if len(details) > 0 {
		stamp += " (" + strings.Join(details, ", ") + ")"
	}
	return stamp
}
