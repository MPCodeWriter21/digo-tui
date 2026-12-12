// Package app wires configuration, the screen router, and the Bubble Tea
// program together.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/config"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/platform"
	"github.com/MPCodeWriter21/digo-tui/internal/terminal"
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
	keys, err := keymap.Build(cfg.Keys)
	if err != nil {
		return fmt.Errorf("invalid keymap: %w", err)
	}

	notices := make([]string, 0, 2)
	themesDir := strings.TrimSpace(cfg.UI.ThemeDir)
	if themesDir == "" {
		if dir, err := platform.UserConfigDir(config.AppDirName); err == nil {
			themesDir = filepath.Join(dir, "themes")
		}
	} else if expanded, err := platform.ExpandPath(themesDir); err != nil {
		notices = append(notices, fmt.Sprintf("custom theme directory %q: %v", themesDir, err))
	} else {
		themesDir = expanded
	}
	if palettes, problems := theme.LoadDir(themesDir); len(palettes) > 0 || len(problems) > 0 {
		theme.Register(palettes...)
		for _, problem := range problems {
			notices = append(notices, problem.Error())
		}
	}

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
	if duplicateStrategy == analyzer.DuplicateByMediaName && cfg.Duplicates.MediaFuzzy {
		duplicateStrategy = analyzer.DuplicateByMediaNameFuzzy
	}
	duplicateRules, err := buildDuplicateRules(cfg.Duplicates, duplicateStrategy)
	if err != nil {
		return fmt.Errorf("invalid duplicate rules: %w", err)
	}
	duplicateScope := analyzer.DuplicateScope(cfg.Duplicates.Scope)
	if duplicateScope == "" {
		duplicateScope = analyzer.DuplicateScopeFiles
	}
	filterSet, err := cfg.Filters.Build()
	if err != nil {
		return fmt.Errorf("invalid filters: %w", err)
	}

	savedConfig := cfg
	saveConfig := func(next config.Config) error {
		if err := config.Save(location.WritePath, next); err != nil {
			return err
		}
		savedConfig = next
		return nil
	}
	saveMinSize := func(minSize int64) error {
		next := savedConfig
		next.Duplicates.MinSize = minSize
		return saveConfig(next)
	}
	saveShowHidden := func(showHidden bool) error {
		next := savedConfig
		next.UI.ShowHidden = showHidden
		return saveConfig(next)
	}
	saveRules := func(rules analyzer.DuplicateRules) error {
		next := savedConfig
		next.Duplicates.Rules = configRuleGroups(rules)
		return saveConfig(next)
	}

	terminals := terminal.NewManager(terminal.Options{
		Shell:      terminalShell(cfg.Terminal.Shell),
		Scrollback: cfg.Terminal.Scrollback,
	})
	defer terminals.CloseAll()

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
			Terminals:      terminals,
			TerminalMode:   cfg.Terminal.Mode,
		},
		Overview: screens.OverviewOptions{
			Root:                      startPath,
			MaxDepth:                  cfg.Analysis.MaxDepth,
			Workers:                   cfg.Analysis.Workers,
			Filters:                   filterSet,
			TopN:                      cfg.Analysis.OverviewTop,
			Rules:                     duplicateRules,
			Strategy:                  duplicateStrategy,
			SampleSize:                cfg.Duplicates.SampleBytes,
			MinSize:                   cfg.Duplicates.MinSize,
			FuzzyThreshold:            cfg.Duplicates.FuzzyThreshold,
			MediaTokens:               cfg.Duplicates.MediaTokens,
			MediaRequireSameExtension: !cfg.Duplicates.CrossExtension,
			UseBuiltinTempPatterns:    cfg.Temp.UseBuiltinPatterns,
			TempPatterns:              cfg.Temp.Patterns,
		},
		Temp: screens.TempOptions{
			Root:               startPath,
			MaxDepth:           cfg.Analysis.MaxDepth,
			Workers:            cfg.Analysis.Workers,
			Filters:            filterSet,
			UseBuiltinPatterns: cfg.Temp.UseBuiltinPatterns,
			Patterns:           cfg.Temp.Patterns,
			NerdFonts:          cfg.UI.NerdFonts,
		},
		Stats: screens.StatsOptions{
			Root:     startPath,
			MaxDepth: cfg.Analysis.MaxDepth,
			Workers:  cfg.Analysis.Workers,
			Filters:  filterSet,
			Tree:     true,
		},
		Duplicates: screens.DuplicateOptions{
			Root:                      startPath,
			Rules:                     duplicateRules,
			Strategy:                  duplicateStrategy,
			Scope:                     duplicateScope,
			SampleSize:                cfg.Duplicates.SampleBytes,
			MinSize:                   cfg.Duplicates.MinSize,
			MaxDepth:                  cfg.Analysis.MaxDepth,
			Workers:                   cfg.Analysis.Workers,
			NerdFonts:                 cfg.UI.NerdFonts,
			FuzzyThreshold:            cfg.Duplicates.FuzzyThreshold,
			MediaTokens:               cfg.Duplicates.MediaTokens,
			MediaRequireSameExtension: !cfg.Duplicates.CrossExtension,
			Filters:                   filterSet,
			SaveMinSize:               saveMinSize,
			SaveRules:                 saveRules,
		},
		Settings: screens.SettingsOptions{
			Config: cfg,
			Path:   location.WritePath,
			Save:   saveConfig,
			Load: func() (config.Config, error) {
				reloaded, err := config.Load(location.WritePath)
				if err != nil {
					return config.Config{}, err
				}
				if err := reloaded.Validate(); err != nil {
					return config.Config{}, err
				}
				return reloaded, nil
			},
			Themes:       theme.Names(),
			StartScreens: screenIDs(),
		},
		System:       screens.SystemOptions{},
		Keys:         keys,
		DisableMouse: !cfg.UI.Mouse,
	})

	programOptions := []tea.ProgramOption{tea.WithAltScreen()}
	if cfg.UI.Mouse {
		programOptions = append(programOptions, tea.WithMouseCellMotion())
	}
	program := tea.NewProgram(model, programOptions...)
	if _, err := program.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}

// terminalShell turns the configured shell into argv. An empty value lets the
// terminal package choose the platform default.
func terminalShell(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.HasPrefix(value, "~") || strings.ContainsAny(value, `/\`) {
		if expanded, err := platform.ExpandPath(value); err == nil {
			value = expanded
		}
	}
	return []string{value}
}

func screenIDs() []string {
	ids := screens.All()
	names := make([]string, 0, len(ids))
	for _, descriptor := range ids {
		names = append(names, string(descriptor.ID))
	}
	return names
}

// buildDuplicateRules converts the persisted rule groups. An empty rule list
// falls back to the legacy strategy value.
func buildDuplicateRules(cfg config.DuplicateConfig, strategy analyzer.DuplicateStrategy) (analyzer.DuplicateRules, error) {
	if len(cfg.Rules) == 0 {
		return analyzer.LegacyDuplicateRules(strategy, cfg.SampleBytes, cfg.FuzzyThreshold), nil
	}
	rules := analyzer.DuplicateRules{Groups: make([]analyzer.DuplicateRuleGroup, 0, len(cfg.Rules))}
	for _, group := range cfg.Rules {
		converted := analyzer.DuplicateRuleGroup{Clauses: make([]analyzer.DuplicateClause, 0, len(group.Clauses))}
		for _, clause := range group.Clauses {
			kind, err := analyzer.ParseClauseType(clause.Type)
			if err != nil {
				return analyzer.DuplicateRules{}, err
			}
			converted.Clauses = append(converted.Clauses, analyzer.DuplicateClause{
				Type:           kind,
				SampleSize:     clause.SampleBytes,
				FuzzyThreshold: clause.FuzzyThreshold,
			})
		}
		rules.Groups = append(rules.Groups, converted)
	}
	if err := rules.Validate(); err != nil {
		return analyzer.DuplicateRules{}, err
	}
	return rules, nil
}

// configRuleGroups converts analyzer rules back to the persisted TOML shape.
func configRuleGroups(rules analyzer.DuplicateRules) []config.RuleGroup {
	groups := make([]config.RuleGroup, 0, len(rules.Groups))
	for _, group := range rules.Groups {
		clauses := make([]config.RuleClause, 0, len(group.Clauses))
		for _, clause := range group.Clauses {
			clauses = append(clauses, config.RuleClause{
				Type:           string(clause.Type),
				SampleBytes:    clause.SampleSize,
				FuzzyThreshold: clause.FuzzyThreshold,
			})
		}
		groups = append(groups, config.RuleGroup{Clauses: clauses})
	}
	return groups
}
