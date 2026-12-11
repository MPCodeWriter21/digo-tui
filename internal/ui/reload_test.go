package ui

import (
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/config"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
)

func TestSettingsReloadedAppliesKeysAndTheme(t *testing.T) {
	model := testModel()

	keys, err := keymap.Build(map[string]map[string][]string{
		"explorer": {"move_down": {"x"}},
	})
	if err != nil {
		t.Fatalf("build keymap: %v", err)
	}
	cfg := config.Defaults()
	cfg.Theme = "digo-light"

	updated, _ := model.Update(screens.SettingsReloaded{Config: cfg, Keys: keys})
	model = updated.(Model)

	if got := model.keys.Resolve("explorer", "x"); got != "j" {
		t.Fatalf("reloaded keymap resolved x to %q, want the move_down action", got)
	}
	if got := model.keys.Resolve("explorer", "j"); got != keymap.Unbound {
		t.Fatalf("the replaced default still resolves: %q", got)
	}
	if model.styles.Palette.Name != "digo-light" {
		t.Fatalf("palette = %q, want digo-light", model.styles.Palette.Name)
	}
}

func TestSettingsReloadedKeepsUnknownTheme(t *testing.T) {
	model := testModel()
	before := model.styles.Palette.Name

	cfg := config.Defaults()
	cfg.Theme = "no-such-theme"
	updated, _ := model.Update(screens.SettingsReloaded{Config: cfg, Keys: model.keys})
	model = updated.(Model)

	if model.styles.Palette.Name != before {
		t.Fatalf("palette = %q, want %q", model.styles.Palette.Name, before)
	}
}
