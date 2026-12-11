package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeTempFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestDefaults(t *testing.T) {
	cfg := Defaults()
	if cfg.Theme != defaultTheme {
		t.Fatalf("theme = %q, want %q", cfg.Theme, defaultTheme)
	}
	if cfg.StartScreen != defaultStartScreen {
		t.Fatalf("start screen = %q, want %q", cfg.StartScreen, defaultStartScreen)
	}
	if cfg.Duplicates.Strategy != StrategySizeSamples {
		t.Fatalf("strategy = %q, want %q", cfg.Duplicates.Strategy, StrategySizeSamples)
	}
	if cfg.Duplicates.SampleBytes != defaultSampleBytes {
		t.Fatalf("sample bytes = %d, want %d", cfg.Duplicates.SampleBytes, defaultSampleBytes)
	}
	if cfg.Duplicates.MinSize != defaultMinBytes {
		t.Fatalf("min size = %d, want %d", cfg.Duplicates.MinSize, defaultMinBytes)
	}
	if cfg.Duplicates.FuzzyThreshold != defaultFuzzyThreshold {
		t.Fatalf("fuzzy threshold = %f, want %f", cfg.Duplicates.FuzzyThreshold, defaultFuzzyThreshold)
	}
	if cfg.Analysis.OverviewTop != 10 {
		t.Fatalf("overview rows = %d, want 10", cfg.Analysis.OverviewTop)
	}
	if !cfg.Temp.UseBuiltinPatterns {
		t.Fatal("builtin temp patterns should default to true")
	}
	if !cfg.UI.NerdFonts {
		t.Fatal("nerd fonts should default to true")
	}
	if !cfg.UI.Mouse {
		t.Fatal("mouse support should default to true")
	}
	if !cfg.Delete.UseTrash {
		t.Fatal("trash deletion should default to true")
	}
}

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(cfg, Defaults()) {
		t.Fatalf("cfg = %#v, want defaults", cfg)
	}
}

func TestLoadOverlaysDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeTempFile(t, path, `
theme = "digo-dark"
start_screen = "stats"

[ui]
nerd_fonts = false

[analysis]
workers = 8

[duplicates]
strategy = "full-hash"
sample_bytes = 1024

[temp]
patterns = ["*.foo", "**/cache.tmp"]
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.StartScreen != "stats" {
		t.Fatalf("start screen = %q", cfg.StartScreen)
	}
	if cfg.UI.NerdFonts {
		t.Fatal("ui.nerd_fonts = false was lost")
	}
	if cfg.Analysis.Workers != 8 {
		t.Fatalf("workers = %d", cfg.Analysis.Workers)
	}
	if cfg.Duplicates.Strategy != StrategyFullHash {
		t.Fatalf("strategy = %q", cfg.Duplicates.Strategy)
	}
	if cfg.Duplicates.SampleBytes != 1024 {
		t.Fatalf("sample bytes = %d", cfg.Duplicates.SampleBytes)
	}
	if cfg.Duplicates.MinSize != Defaults().Duplicates.MinSize {
		t.Fatalf("min size lost default: %d", cfg.Duplicates.MinSize)
	}
	if strings.Join(cfg.Temp.Patterns, ",") != "*.foo,**/cache.tmp" {
		t.Fatalf("temp patterns = %v", cfg.Temp.Patterns)
	}
	if !cfg.Delete.UseTrash {
		t.Fatal("delete defaults should survive a partial file")
	}
}

func TestLoadRejectsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeTempFile(t, path, "theme = \"digo-dark\"\nunknown_key = true\n")

	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted an unknown key")
	}
}

func TestLoadKeymapOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeTempFile(t, path, `
[keys.explorer]
move_down = ["x"]
analysis = ["w"]

[keys.global]
quit = ["ctrl+q"]
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := map[string]map[string][]string{
		"explorer": {"move_down": {"x"}, "analysis": {"w"}},
		"global":   {"quit": {"ctrl+q"}},
	}
	if !reflect.DeepEqual(cfg.Keys, want) {
		t.Fatalf("keys = %#v, want %#v", cfg.Keys, want)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{name: "ok", mutate: func(*Config) {}},
		{name: "empty theme", mutate: func(c *Config) { c.Theme = " " }, want: "theme"},
		{name: "empty screen", mutate: func(c *Config) { c.StartScreen = "" }, want: "start_screen"},
		{name: "negative depth", mutate: func(c *Config) { c.Analysis.MaxDepth = -1 }, want: "max_depth"},
		{name: "negative workers", mutate: func(c *Config) { c.Analysis.Workers = -1 }, want: "workers"},
		{name: "negative overview rows", mutate: func(c *Config) { c.Analysis.OverviewTop = -1 }, want: "overview_top"},
		{name: "bad strategy", mutate: func(c *Config) { c.Duplicates.Strategy = "magic" }, want: "duplicates.strategy"},
		{name: "negative sample", mutate: func(c *Config) { c.Duplicates.SampleBytes = -1 }, want: "sample_bytes"},
		{name: "negative min size", mutate: func(c *Config) { c.Duplicates.MinSize = -1 }, want: "min_size"},
		{name: "negative fuzzy threshold", mutate: func(c *Config) { c.Duplicates.FuzzyThreshold = -0.1 }, want: "fuzzy_threshold"},
		{name: "fuzzy threshold above one", mutate: func(c *Config) { c.Duplicates.FuzzyThreshold = 1.1 }, want: "fuzzy_threshold"},
		{name: "empty rule group", mutate: func(c *Config) {
			c.Duplicates.Rules = []RuleGroup{{}}
		}, want: "at least one clause"},
		{name: "unknown rule clause", mutate: func(c *Config) {
			c.Duplicates.Rules = []RuleGroup{{Clauses: []RuleClause{{Type: "magic"}}}}
		}, want: "not a known clause"},
		{name: "duplicate rule clause", mutate: func(c *Config) {
			c.Duplicates.Rules = []RuleGroup{{Clauses: []RuleClause{{Type: "size"}, {Type: "size"}}}}
		}, want: "repeats clause"},
		{name: "negative rule sample", mutate: func(c *Config) {
			c.Duplicates.Rules = []RuleGroup{{Clauses: []RuleClause{{Type: "size-samples", SampleBytes: -1}}}}
		}, want: "sample_bytes"},
		{name: "bad rule fuzzy", mutate: func(c *Config) {
			c.Duplicates.Rules = []RuleGroup{{Clauses: []RuleClause{{Type: "media-name-fuzzy", FuzzyThreshold: 2}}}}
		}, want: "fuzzy_threshold"},
		{name: "invalid temp pattern", mutate: func(c *Config) { c.Temp.Patterns = []string{"["} }, want: "temp.patterns"},
		{name: "empty temp pattern", mutate: func(c *Config) { c.Temp.Patterns = []string{" "} }, want: "temp.patterns"},
		{name: "unknown keymap screen", mutate: func(c *Config) {
			c.Keys = map[string]map[string][]string{"browser": {"move_down": {"x"}}}
		}, want: "keys.browser"},
		{name: "conflicting keymap", mutate: func(c *Config) {
			c.Keys = map[string]map[string][]string{"explorer": {"move_down": {"k"}}}
		}, want: "conflicts"},
		{name: "invalid keymap key", mutate: func(c *Config) {
			c.Keys = map[string]map[string][]string{"explorer": {"move_down": {"nope"}}}
		}, want: "not a valid key name"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Defaults()
			test.mutate(&cfg)
			err := cfg.Validate()
			if test.want == "" {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate = %v, want error containing %q", err, test.want)
			}
		})
	}
}

func TestSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.toml")
	want := Defaults()
	want.StartScreen = "duplicates"
	want.Analysis.Workers = 4
	want.Analysis.OverviewTop = 5
	want.Duplicates.SampleBytes = 8192
	want.UI.ShowHidden = true
	want.UI.ThemeDir = "~/palettes"

	if err := Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip = %#v, want %#v", got, want)
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, entry := range entries {
		if entry.Name() != filepath.Base(path) {
			t.Fatalf("leftover temp file %q", entry.Name())
		}
	}
}

func TestSaveOverwritesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	first := Defaults()
	first.StartScreen = "stats"
	if err := Save(path, first); err != nil {
		t.Fatalf("first Save: %v", err)
	}

	second := Defaults()
	second.StartScreen = "settings"
	if err := Save(path, second); err != nil {
		t.Fatalf("second Save: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.StartScreen != "settings" {
		t.Fatalf("start screen = %q, want settings", got.StartScreen)
	}
}

func TestSaveRejectsEmptyPath(t *testing.T) {
	if err := Save(" ", Defaults()); err == nil {
		t.Fatal("Save accepted an empty path")
	}
}

func TestLocatorProjectWinsOverUser(t *testing.T) {
	startDir := t.TempDir()
	userDir := t.TempDir()
	projectPath := filepath.Join(startDir, ProjectFileName)
	writeTempFile(t, projectPath, "theme = \"digo-dark\"\n")
	writeTempFile(t, filepath.Join(userDir, UserFileName), "theme = \"digo-dark\"\n")

	location, err := (Locator{UserConfigDir: userDir}).Resolve(startDir, "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if location.ReadPath != projectPath || location.WritePath != projectPath {
		t.Fatalf("location = %#v, want project path", location)
	}
	if !location.Found {
		t.Fatal("project config should be found")
	}
}

func TestLocatorFallsBackToUserConfig(t *testing.T) {
	startDir := t.TempDir()
	userDir := t.TempDir()
	userPath := filepath.Join(userDir, UserFileName)
	writeTempFile(t, userPath, "theme = \"digo-dark\"\n")

	location, err := (Locator{UserConfigDir: userDir}).Resolve(startDir, "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if location.ReadPath != userPath || location.WritePath != userPath {
		t.Fatalf("location = %#v, want user path", location)
	}
}

func TestLocatorMissingUserConfigUsesWritePath(t *testing.T) {
	startDir := t.TempDir()
	userDir := t.TempDir()

	location, err := (Locator{UserConfigDir: userDir}).Resolve(startDir, "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	want := filepath.Join(userDir, UserFileName)
	if location.ReadPath != "" {
		t.Fatalf("read path = %q, want empty", location.ReadPath)
	}
	if location.WritePath != want {
		t.Fatalf("write path = %q, want %q", location.WritePath, want)
	}
	if location.Found {
		t.Fatal("missing config should not be found")
	}
}

func TestLocatorExplicitMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.toml")
	location, err := (Locator{}).Resolve(t.TempDir(), path)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if location.ReadPath != path || location.WritePath != path {
		t.Fatalf("location = %#v, want explicit path", location)
	}
	if !location.Explicit {
		t.Fatal("explicit flag missing")
	}
	if location.Found {
		t.Fatal("missing explicit file reported as found")
	}
}

func TestLocatorRejectsDirectoryConfig(t *testing.T) {
	startDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(startDir, ProjectFileName), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := (Locator{UserConfigDir: t.TempDir()}).Resolve(startDir, ""); err == nil {
		t.Fatal("Resolve accepted a directory as config")
	}
}

func TestDuplicateMediaDefaultsAndFlags(t *testing.T) {
	cfg := Defaults()
	if !cfg.Duplicates.CrossExtension {
		t.Fatal("cross-extension should default to true")
	}
	if cfg.Duplicates.MediaFuzzy {
		t.Fatal("media fuzzy should default to false")
	}
}

func TestFilterConfigBuild(t *testing.T) {
	cfg := FilterConfig{
		Includes: []FilterRule{{Pattern: "**/*.go", MinSize: 10}},
		Excludes: []FilterRule{{Extensions: []string{"tmp"}, ModifiedAfter: "2024-01-02T03:04:05Z"}},
	}
	set, err := cfg.Build()
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(set.Includes) != 1 || len(set.Excludes) != 1 {
		t.Fatalf("rules = %d includes, %d excludes", len(set.Includes), len(set.Excludes))
	}
	if !set.Excludes[0].ModifiedAfter.Equal(time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Fatalf("modified after = %v", set.Excludes[0].ModifiedAfter)
	}
}

func TestFilterConfigRejectsBadTimestamp(t *testing.T) {
	cfg := FilterConfig{Includes: []FilterRule{{ModifiedAfter: "yesterday"}}}
	if _, err := cfg.Build(); err == nil || !strings.Contains(err.Error(), "RFC 3339") {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateRejectsBadFilters(t *testing.T) {
	cfg := Defaults()
	cfg.Filters.Excludes = []FilterRule{{Pattern: "["}}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "filters.exclude") {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadDuplicateRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeTempFile(t, path, `
[duplicates]
strategy = "size-samples"

[[duplicates.rules]]
[[duplicates.rules.clauses]]
type = "size"

[[duplicates.rules.clauses]]
type = "name"

[[duplicates.rules]]
[[duplicates.rules.clauses]]
type = "media-name-fuzzy"
fuzzy_threshold = 0.7
`)

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Duplicates.Rules) != 2 {
		t.Fatalf("rule groups = %d, want 2", len(cfg.Duplicates.Rules))
	}
	first := cfg.Duplicates.Rules[0].Clauses
	if len(first) != 2 || first[0].Type != "size" || first[1].Type != "name" {
		t.Fatalf("first group = %+v", first)
	}
	second := cfg.Duplicates.Rules[1].Clauses
	if len(second) != 1 || second[0].FuzzyThreshold != 0.7 {
		t.Fatalf("second group = %+v", second)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestSaveRoundTripsDuplicateRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	cfg := Defaults()
	cfg.Duplicates.Rules = []RuleGroup{
		{Clauses: []RuleClause{{Type: "size"}, {Type: "name"}}},
		{Clauses: []RuleClause{{Type: "size-samples", SampleBytes: 2048}}},
	}
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Duplicates.Rules) != 2 {
		t.Fatalf("rule groups = %d, want 2", len(got.Duplicates.Rules))
	}
	if got.Duplicates.Rules[1].Clauses[0].SampleBytes != 2048 {
		t.Fatalf("sample bytes = %d", got.Duplicates.Rules[1].Clauses[0].SampleBytes)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
