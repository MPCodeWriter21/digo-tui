package keymap

import (
	"strings"
	"testing"
)

func TestDefaultResolve(t *testing.T) {
	keys := Default()
	cases := []struct {
		screen string
		key    string
		want   string
	}{
		{"explorer", "j", "j"},
		{"explorer", "down", "j"},
		{"explorer", "up", "k"},
		{"explorer", " ", " "},
		{"overview", "down", "j"},
		{"overview", "r", "r"},
		{"global", "shift+tab", "shift+tab"},
		{"system", "home", "g"},
	}
	for _, test := range cases {
		if got := keys.Resolve(test.screen, test.key); got != test.want {
			t.Fatalf("Resolve(%q, %q) = %q, want %q", test.screen, test.key, got, test.want)
		}
	}
}

func TestZeroMapUsesDefaults(t *testing.T) {
	var keys Map
	if got := keys.Resolve("explorer", "down"); got != "j" {
		t.Fatalf("zero map Resolve = %q, want j", got)
	}
	if got := keys.Overrides(); got != 0 {
		t.Fatalf("zero map overrides = %d, want 0", got)
	}
}

func TestOverrideReplacesDefaults(t *testing.T) {
	keys, err := Build(map[string]map[string][]string{
		"explorer": {"move_down": {"x"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := keys.Overrides(); got != 1 {
		t.Fatalf("overrides = %d, want 1", got)
	}
	if got := keys.Resolve("explorer", "x"); got != "j" {
		t.Fatalf("new key resolves to %q, want the stable canonical j", got)
	}
	for _, removed := range []string{"j", "down"} {
		if got := keys.Resolve("explorer", removed); got != Unbound {
			t.Fatalf("removed key %q resolves to %q, want Unbound", removed, got)
		}
	}
	if got := keys.Resolve("temp", "j"); got != "j" {
		t.Fatalf("another screen changed: %q", got)
	}
}

func TestPackagedDefaultsReachable(t *testing.T) {
	keys, err := Build(map[string]map[string][]string{
		"duplicates": {"scan": {"enter"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := keys.Resolve("duplicates", "s"); got != Unbound {
		t.Fatalf("removed secondary key resolves to %q, want Unbound", got)
	}
	if out := keys.Resolve("duplicates", "z"); out != "z" {
		t.Fatalf("unrelated keys must pass through, got %q", out)
	}
}

func TestBuildRejectsBadConfiguration(t *testing.T) {
	cases := []struct {
		name    string
		keys    map[string]map[string][]string
		message string
	}{
		{"unknown screen", map[string]map[string][]string{"browser": {"move_down": {"n"}}}, "unknown screen"},
		{"unknown action", map[string]map[string][]string{"explorer": {"fly": {"n"}}}, "unknown action"},
		{"invalid key", map[string]map[string][]string{"explorer": {"move_down": {"nope"}}}, "not a valid key name"},
		{"empty keys", map[string]map[string][]string{"explorer": {"move_down": {}}}, "at least one key"},
		{"duplicate key", map[string]map[string][]string{"explorer": {"move_down": {"n", "n"}}}, "listed twice"},
		{"conflict", map[string]map[string][]string{"explorer": {"move_down": {"k"}}}, "conflicts with keys.explorer."},
		{"global reserved", map[string]map[string][]string{"explorer": {"move_down": {"q"}}}, "reserved by keys.global.quit"},
		{"digit reserved", map[string]map[string][]string{"explorer": {"move_down": {"1"}}}, "reserved for jumping"},
	}
	for _, test := range cases {
		_, err := Build(test.keys)
		if err == nil {
			t.Fatalf("%s: expected an error", test.name)
		}
		if !strings.Contains(err.Error(), test.message) {
			t.Fatalf("%s: error %q does not contain %q", test.name, err, test.message)
		}
	}
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"space":     " ",
		"q":         "q",
		"Q":         "Q",
		"ctrl+c":    "ctrl+c",
		"alt+enter": "alt+enter",
		"shift+up":  "shift+up",
		"f2":        "f2",
	}
	for input, want := range cases {
		got, err := Normalize(input)
		if err != nil {
			t.Fatalf("Normalize(%q): %v", input, err)
		}
		if got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{"", "   ", "no", "ctrl+", "alt+two"} {
		if _, err := Normalize(input); err == nil {
			t.Fatalf("Normalize(%q) accepted an invalid key", input)
		}
	}
}

func TestBindingsFollowOverrides(t *testing.T) {
	keys, err := Build(map[string]map[string][]string{
		"explorer": {"info": {"w"}},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, binding := range keys.Bindings("explorer") {
		if binding.Action == "info" {
			if len(binding.Defaults) != 1 || binding.Defaults[0] != "w" {
				t.Fatalf("info keys = %v, want [w]", binding.Defaults)
			}
			return
		}
	}
	t.Fatal("info binding missing")
}
