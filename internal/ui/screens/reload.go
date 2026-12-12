package screens

import (
	"github.com/MPCodeWriter21/digo-tui/internal/analyzer"
	"github.com/MPCodeWriter21/digo-tui/internal/config"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
)

// ReloadedConfig carries the values a configuration reload can apply live.
// Filters are rebuilt by the router and are not part of this subset.
type ReloadedConfig struct {
	Config config.Config
	Keys   keymap.Map
}

// ApplyReloaded pushes a reloaded configuration into every screen. Values fixed
// at construction, such as scan roots or filter sets, are left alone; the
// editable knobs and the keymap are the ones a reload changes without a
// restart.
func ApplyReloaded(screen Screen, reloaded ReloadedConfig) {
	cfg := reloaded.Config
	switch typed := screen.(type) {
	case FileExplorer:
		if typed.state != nil {
			typed.state.options.ShowHidden = cfg.UI.ShowHidden
			typed.state.options.NerdFonts = cfg.UI.NerdFonts
			typed.state.options.Keys = reloaded.Keys
			typed.state.options.TerminalMode = cfg.Terminal.Mode
			if typed.state.term != nil {
				typed.state.term.mode = parseTerminalMode(cfg.Terminal.Mode)
			}
			if typed.state.options.Terminals != nil {
				typed.state.options.Terminals.SetScrollback(cfg.Terminal.Scrollback)
			}
		}
	case OverviewScreen:
		if typed.state != nil {
			options := &typed.state.options
			applyDuplicateMatch(&options.Strategy, &options.SampleSize, &options.MinSize,
				&options.FuzzyThreshold, &options.MediaTokens, &options.MediaRequireSameExtension, cfg)
			options.MaxDepth = cfg.Analysis.MaxDepth
			options.Workers = cfg.Analysis.Workers
			options.TopN = cfg.Analysis.OverviewTop
			options.UseBuiltinTempPatterns = cfg.Temp.UseBuiltinPatterns
			options.TempPatterns = append([]string(nil), cfg.Temp.Patterns...)
			options.Keys = reloaded.Keys
		}
	case DuplicateFinder:
		if typed.state != nil {
			options := &typed.state.options
			applyDuplicateMatch(&options.Strategy, &options.SampleSize, &options.MinSize,
				&options.FuzzyThreshold, &options.MediaTokens, &options.MediaRequireSameExtension, cfg)
			options.Scope = duplicateScope(cfg)
			options.MaxDepth = cfg.Analysis.MaxDepth
			options.Workers = cfg.Analysis.Workers
			options.NerdFonts = cfg.UI.NerdFonts
			options.Keys = reloaded.Keys
		}
	case TempFinder:
		if typed.state != nil {
			typed.state.options.MaxDepth = cfg.Analysis.MaxDepth
			typed.state.options.Workers = cfg.Analysis.Workers
			typed.state.options.UseBuiltinPatterns = cfg.Temp.UseBuiltinPatterns
			typed.state.options.Patterns = append([]string(nil), cfg.Temp.Patterns...)
			typed.state.options.NerdFonts = cfg.UI.NerdFonts
			typed.state.options.Keys = reloaded.Keys
		}
	case StatsScreen:
		if typed.state != nil {
			typed.state.options.MaxDepth = cfg.Analysis.MaxDepth
			typed.state.options.Workers = cfg.Analysis.Workers
			typed.state.options.Keys = reloaded.Keys
		}
	case SystemScreen:
		if typed.state != nil {
			typed.state.options.Keys = reloaded.Keys
		}
	}
}

// applyDuplicateMatch copies the duplicate settings shared by the Duplicates and
// Overview screens. Stored rules stay untouched because rebuilding them needs
// the analyzer rule compiler from the application wiring.
func applyDuplicateMatch(strategy *analyzer.DuplicateStrategy, sampleBytes, minSize *int64,
	threshold *float64, tokens *[]string, requireSameExtension *bool, cfg config.Config) {
	if parsed, err := analyzer.ParseDuplicateStrategy(string(cfg.Duplicates.Strategy)); err == nil {
		*strategy = parsed
		if parsed == analyzer.DuplicateByMediaName && cfg.Duplicates.MediaFuzzy {
			*strategy = analyzer.DuplicateByMediaNameFuzzy
		}
	}
	*sampleBytes = cfg.Duplicates.SampleBytes
	*minSize = cfg.Duplicates.MinSize
	*threshold = cfg.Duplicates.FuzzyThreshold
	*tokens = append([]string(nil), cfg.Duplicates.MediaTokens...)
	*requireSameExtension = !cfg.Duplicates.CrossExtension
}

// duplicateScope converts the configured scope into the analyzer value.
func duplicateScope(cfg config.Config) analyzer.DuplicateScope {
	scope := analyzer.DuplicateScope(cfg.Duplicates.Scope)
	if scope == "" {
		return analyzer.DuplicateScopeFiles
	}
	return scope
}
