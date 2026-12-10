package version

import "testing"

func TestString(t *testing.T) {
	originalVersion, originalCommit, originalDate := Version, Commit, Date
	t.Cleanup(func() {
		Version, Commit, Date = originalVersion, originalCommit, originalDate
	})

	tests := []struct {
		name    string
		version string
		commit  string
		date    string
		want    string
	}{
		{name: "defaults", version: "dev", commit: "none", date: "unknown", want: "digo dev"},
		{name: "release", version: "v1.0.0", commit: "abc1234", date: "2026-12-10T00:00:00Z", want: "digo v1.0.0 (commit abc1234, built 2026-12-10T00:00:00Z)"},
		{name: "commit only", version: "dev", commit: "abc1234", date: "unknown", want: "digo dev (commit abc1234)"},
		{name: "empty version", version: "", commit: "", date: "", want: "digo dev"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			Version, Commit, Date = test.version, test.commit, test.date
			if got := String(); got != test.want {
				t.Fatalf("String() = %q, want %q", got, test.want)
			}
		})
	}
}
