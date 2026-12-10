// Package app wires configuration, the screen router, and the Bubble Tea
// program together.
package app

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/config"
	"github.com/MPCodeWriter21/digo-tui/internal/platform"
	"github.com/MPCodeWriter21/digo-tui/internal/ui"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/screens"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
	"github.com/MPCodeWriter21/digo-tui/internal/version"
)

// Options are the CLI inputs that start the application.
type Options struct {
	Path       string
	ConfigPath string
}

// Run resolves the start path and configuration, then runs the TUI.
func Run(opts Options) error {
	startPath, err := platform.ExpandPath(opts.Path)
	if err != nil {
		return fmt.Errorf("resolve start path: %w", err)
	}
	info, err := os.Stat(startPath)
	if err != nil {
		return fmt.Errorf("start path %s: %w", startPath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("start path %s is not a directory", startPath)
	}

	location, err := (config.Locator{}).Resolve(startPath, opts.ConfigPath)
	if err != nil {
		return err
	}
	cfg, err := config.Load(location.ReadPath)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid config %s: %w", location.WritePath, err)
	}

	notices := make([]string, 0, 2)
	palette, ok := theme.Get(cfg.Theme)
	if !ok {
		palette = theme.Default()
		notices = append(notices, fmt.Sprintf("unknown theme %q; using %q", cfg.Theme, palette.Name))
	}

	startScreen, ok := screens.ParseID(cfg.StartScreen)
	if !ok {
		startScreen = screens.Fallback().ID
		notices = append(notices, fmt.Sprintf("unknown start_screen %q; using %q", cfg.StartScreen, startScreen))
	}
	if location.Explicit && !location.Found {
		notices = append(notices, "config file not found; using defaults")
	}

	duplicateStrategy, err := analyzer.ParseDuplicateStrategy(string(cfg.Duplicates.Strategy))
	if err != nil {
		return fmt.Errorf("invalid duplicate strategy: %w", err)
	}

	savedConfig := cfg
	saveMinSize := func(minSize int64) error {
		next := savedConfig
		next.Duplicates.MinSize = minSize
		if err := config.Save(location.WritePath, next); err != nil {
			return err
		}
		savedConfig = next
		return nil
	}
	saveShowHidden := func(showHidden bool) error {
		next := savedConfig
		next.UI.ShowHidden = showHidden
		if err := config.Save(location.WritePath, next); err != nil {
			return err
		}
		savedConfig = next
		return nil
	}

	model := ui.New(ui.Options{
		StartPath:   startPath,
		ConfigPath:  location.WritePath,
		Version:     version.String(),
		Styles:      theme.NewStyles(palette),
		StartScreen: startScreen,
		Notice:      strings.Join(notices, "; "),
		Explorer: screens.ExplorerOptions{
			Root:           startPath,
			ShowHidden:     cfg.UI.ShowHidden,
			NerdFonts:      cfg.UI.NerdFonts,
			SaveShowHidden: saveShowHidden,
		},
		Temp: screens.TempOptions{
			Root:               startPath,
			MaxDepth:           cfg.Analysis.MaxDepth,
			Workers:            cfg.Analysis.Workers,
			UseBuiltinPatterns: cfg.Temp.UseBuiltinPatterns,
			Patterns:           cfg.Temp.Patterns,
			NerdFonts:          cfg.UI.NerdFonts,
		},
		Stats: screens.StatsOptions{
			Root:     startPath,
			MaxDepth: cfg.Analysis.MaxDepth,
			Workers:  cfg.Analysis.Workers,
			Tree:     true,
		},
		Duplicates: screens.DuplicateOptions{
			Root:           startPath,
			Strategy:       duplicateStrategy,
			SampleSize:     cfg.Duplicates.SampleBytes,
			MinSize:        cfg.Duplicates.MinSize,
			MaxDepth:       cfg.Analysis.MaxDepth,
			Workers:        cfg.Analysis.Workers,
			NerdFonts:      cfg.UI.NerdFonts,
			FuzzyThreshold: cfg.Duplicates.FuzzyThreshold,
			MediaTokens:    cfg.Duplicates.MediaTokens,
			SaveMinSize:    saveMinSize,
		},
	})

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}
