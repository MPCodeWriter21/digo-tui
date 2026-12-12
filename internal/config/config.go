// Package config loads, validates, and saves Digo's TOML configuration.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/pelletier/go-toml/v2"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/platform"
)

const (
	// ProjectFileName is the per-project configuration file looked up first.
	ProjectFileName = ".digo.toml"
	// AppDirName is the directory under the OS user-config directory.
	AppDirName = "digo"
	// UserFileName is the file name inside AppDirName.
	UserFileName = "config.toml"

	defaultTheme       = "digo-dark"
	defaultScope       = "files"
	defaultStartScreen = "explorer"
	defaultSampleBytes = 4 * 1024
	defaultMinBytes    = 4 * 1024
	// DefaultTerminalScrollback is the session scrollback line limit.
	DefaultTerminalScrollback = 2000
	// DefaultTerminalMode is how a new terminal session is docked.
	DefaultTerminalMode = "floating"
	// defaultFuzzyThreshold matches analyzer.DefaultFuzzyThreshold without an
	// import cycle.
	defaultFuzzyThreshold = 0.85
)

// Strategy selects how duplicate files are matched.
type Strategy string

const (
	// StrategySizeSamples groups by size and compares first/last byte samples.
	StrategySizeSamples Strategy = "size-samples"
	// StrategyFullHash compares full SHA-256 hashes.
	StrategyFullHash Strategy = "full-hash"
	// StrategyFullBytes compares complete file contents.
	StrategyFullBytes Strategy = "full-bytes"
	// StrategyName matches file names only.
	StrategyName Strategy = "name"
	// StrategyMediaName groups media files by normalized title.
	StrategyMediaName Strategy = "media-name"
	// StrategyMediaNameFuzzy adds similar-title groups within a media class.
	StrategyMediaNameFuzzy Strategy = "media-name-fuzzy"
)

// Valid reports whether s is a known duplicate strategy.
func (s Strategy) Valid() bool {
	switch s {
	case StrategySizeSamples, StrategyFullHash, StrategyFullBytes, StrategyName,
		StrategyMediaName, StrategyMediaNameFuzzy:
		return true
	default:
		return false
	}
}

// Config is the root TOML document.
type Config struct {
	Theme       string          `toml:"theme"`
	StartScreen string          `toml:"start_screen"`
	UI          UIConfig        `toml:"ui"`
	Analysis    AnalysisConfig  `toml:"analysis"`
	Duplicates  DuplicateConfig `toml:"duplicates"`
	Filters     FilterConfig    `toml:"filters"`
	Temp        TempConfig      `toml:"temp"`
	Delete      DeleteConfig    `toml:"delete"`
	Terminal    TerminalConfig  `toml:"terminal"`
	// Keys overrides the built-in keymap per screen and action. Omitted
	// actions keep their defaults.
	Keys map[string]map[string][]string `toml:"keys,omitempty"`
}

// UIConfig holds presentation settings.
type UIConfig struct {
	ShowHidden bool `toml:"show_hidden"`
	NerdFonts  bool `toml:"nerd_fonts"`
	// Mouse enables terminal mouse reporting. Default true.
	Mouse bool `toml:"mouse"`
	// ThemeDir holds custom palette TOML files. Empty uses the user config
	// directory's themes/ subdirectory.
	ThemeDir string `toml:"theme_dir,omitempty"`
}

// AnalysisConfig holds scanner defaults.
type AnalysisConfig struct {
	// MaxDepth limits directory recursion. Zero means unlimited.
	MaxDepth int `toml:"max_depth"`
	// Workers sets the scan concurrency. Zero means one per CPU.
	Workers int `toml:"workers"`
	// OverviewTop is how many file types, largest files, and special
	// directories the overview lists. Zero uses 10.
	OverviewTop int `toml:"overview_top"`
}

// DuplicateConfig holds duplicate-finder defaults.
type DuplicateConfig struct {
	Strategy Strategy `toml:"strategy"`
	// Scope selects files, directories, or both.
	Scope       string `toml:"scope"`
	SampleBytes int64  `toml:"sample_bytes"`
	MinSize     int64  `toml:"min_size"`
	// FuzzyThreshold is the minimum similarity for media-name-fuzzy matching.
	FuzzyThreshold float64 `toml:"fuzzy_threshold"`
	// MediaFuzzy enables similar-title matching for the media-name strategy.
	MediaFuzzy bool `toml:"media_fuzzy"`
	// CrossExtension groups the same title across container extensions.
	CrossExtension bool `toml:"cross_extension"`
	// MediaTokens extends the built-in media release-tag dictionary.
	MediaTokens []string `toml:"media_tokens,omitempty"`
	// Rules replaces Strategy when it holds at least one group. Groups are
	// OR-ed; clauses inside one group are AND-ed.
	Rules []RuleGroup `toml:"rules,omitempty"`
}

// RuleGroup is a conjunction of duplicate clauses.
type RuleGroup struct {
	Clauses []RuleClause `toml:"clauses"`
}

// RuleClause is one duplicate matching criterion.
type RuleClause struct {
	Type string `toml:"type"`
	// SampleBytes is used by size-samples. Zero uses duplicates.sample_bytes.
	SampleBytes int64 `toml:"sample_bytes,omitempty"`
	// FuzzyThreshold is used by media-name-fuzzy. Zero uses
	// duplicates.fuzzy_threshold.
	FuzzyThreshold float64 `toml:"fuzzy_threshold,omitempty"`
}

// validRuleClauseType reports whether a persisted clause type is known.
func validRuleClauseType(value string) bool {
	switch value {
	case "size", "size-samples", "full-hash", "full-bytes", "name",
		"media-name", "media-name-fuzzy":
		return true
	default:
		return false
	}
}

// FilterConfig holds include and exclude rules applied before and after
// analysis.
type FilterConfig struct {
	Includes        []FilterRule `toml:"includes,omitempty"`
	Excludes        []FilterRule `toml:"excludes,omitempty"`
	CaseInsensitive bool         `toml:"case_insensitive"`
}

// FilterRule is one include or exclude rule. Empty fields are ignored.
type FilterRule struct {
	Pattern        string   `toml:"pattern,omitempty"`
	Extensions     []string `toml:"extensions,omitempty"`
	MinSize        int64    `toml:"min_size,omitempty"`
	MaxSize        int64    `toml:"max_size,omitempty"`
	ModifiedAfter  string   `toml:"modified_after,omitempty"`
	ModifiedBefore string   `toml:"modified_before,omitempty"`
}

// TempConfig holds temp-file finder defaults.
type TempConfig struct {
	UseBuiltinPatterns bool     `toml:"use_builtin_patterns"`
	Patterns           []string `toml:"patterns,omitempty"`
}

// DeleteConfig holds deletion defaults.
type DeleteConfig struct {
	UseTrash bool `toml:"use_trash"`
}

// TerminalConfig holds interactive shell session defaults.
type TerminalConfig struct {
	// Shell is the shell executable. Empty uses $SHELL, then COMSPEC or a
	// PowerShell/cmd fallback on Windows.
	Shell string `toml:"shell,omitempty"`
	// Mode is how a session docks: floating, bottom, or right.
	Mode string `toml:"mode"`
	// Scrollback is the number of lines kept above the visible screen. Zero
	// uses DefaultTerminalScrollback.
	Scrollback int `toml:"scrollback"`
}

// Defaults returns the built-in configuration.
func Defaults() Config {
	return Config{
		Theme:       defaultTheme,
		StartScreen: defaultStartScreen,
		UI: UIConfig{
			ShowHidden: false,
			NerdFonts:  true,
			Mouse:      true,
		},
		Analysis: AnalysisConfig{
			MaxDepth:    0,
			Workers:     0,
			OverviewTop: 10,
		},
		Duplicates: DuplicateConfig{
			Strategy:       StrategySizeSamples,
			Scope:          defaultScope,
			SampleBytes:    defaultSampleBytes,
			MinSize:        defaultMinBytes,
			FuzzyThreshold: defaultFuzzyThreshold,
			CrossExtension: true,
		},
		Filters: FilterConfig{},
		Temp: TempConfig{
			UseBuiltinPatterns: true,
		},
		Delete: DeleteConfig{
			UseTrash: true,
		},
		Terminal: TerminalConfig{
			Mode:       DefaultTerminalMode,
			Scrollback: DefaultTerminalScrollback,
		},
	}
}

// Validate checks values that must be valid before the application starts.
func (c Config) Validate() error {
	var problems []error

	if strings.TrimSpace(c.Theme) == "" {
		problems = append(problems, errors.New("theme must not be empty"))
	}
	if strings.TrimSpace(c.StartScreen) == "" {
		problems = append(problems, errors.New("start_screen must not be empty"))
	}
	if c.Analysis.MaxDepth < 0 {
		problems = append(problems, errors.New("analysis.max_depth must be zero or greater"))
	}
	if c.Analysis.Workers < 0 {
		problems = append(problems, errors.New("analysis.workers must be zero or greater"))
	}
	if c.Analysis.OverviewTop < 0 {
		problems = append(problems, errors.New("analysis.overview_top must be zero or greater"))
	}
	if !c.Duplicates.Strategy.Valid() {
		problems = append(problems, fmt.Errorf("duplicates.strategy %q is not one of %s, %s, %s, %s, %s, %s",
			c.Duplicates.Strategy, StrategySizeSamples, StrategyFullHash, StrategyFullBytes, StrategyName,
			StrategyMediaName, StrategyMediaNameFuzzy))
	}
	if c.Duplicates.SampleBytes < 0 {
		problems = append(problems, errors.New("duplicates.sample_bytes must be zero or greater"))
	}
	if c.Duplicates.MinSize < 0 {
		problems = append(problems, errors.New("duplicates.min_size must be zero or greater"))
	}
	switch c.Duplicates.Scope {
	case "", "files", "directories", "both":
	default:
		problems = append(problems, fmt.Errorf("duplicates.scope %q must be files, directories, or both", c.Duplicates.Scope))
	}
	if c.Duplicates.FuzzyThreshold < 0 || c.Duplicates.FuzzyThreshold > 1 {
		problems = append(problems, errors.New("duplicates.fuzzy_threshold must be between 0 and 1"))
	}
	for groupIndex, group := range c.Duplicates.Rules {
		if len(group.Clauses) == 0 {
			problems = append(problems, fmt.Errorf("duplicates.rules[%d] must contain at least one clause", groupIndex))
			continue
		}
		seen := make(map[string]struct{}, len(group.Clauses))
		for clauseIndex, clause := range group.Clauses {
			kind := strings.ToLower(strings.TrimSpace(clause.Type))
			if !validRuleClauseType(kind) {
				problems = append(problems, fmt.Errorf(
					"duplicates.rules[%d].clauses[%d].type %q is not a known clause", groupIndex, clauseIndex, clause.Type))
				continue
			}
			if _, ok := seen[kind]; ok {
				problems = append(problems, fmt.Errorf(
					"duplicates.rules[%d] repeats clause %q", groupIndex, kind))
			}
			seen[kind] = struct{}{}
			if clause.SampleBytes < 0 {
				problems = append(problems, fmt.Errorf(
					"duplicates.rules[%d].clauses[%d].sample_bytes must be zero or greater", groupIndex, clauseIndex))
			}
			if clause.FuzzyThreshold < 0 || clause.FuzzyThreshold > 1 {
				problems = append(problems, fmt.Errorf(
					"duplicates.rules[%d].clauses[%d].fuzzy_threshold must be between 0 and 1", groupIndex, clauseIndex))
			}
		}
	}
	for _, pattern := range c.Temp.Patterns {
		trimmed := strings.TrimSpace(pattern)
		if trimmed == "" {
			problems = append(problems, errors.New("temp.patterns must not contain empty patterns"))
			continue
		}
		if !doublestar.ValidatePattern(trimmed) {
			problems = append(problems, fmt.Errorf("temp.patterns entry %q is not a valid glob", pattern))
		}
	}
	switch c.Terminal.Mode {
	case "", "floating", "bottom", "right":
	default:
		problems = append(problems, fmt.Errorf("terminal.mode %q must be floating, bottom, or right", c.Terminal.Mode))
	}
	if c.Terminal.Scrollback < 0 {
		problems = append(problems, errors.New("terminal.scrollback must be zero or greater"))
	}
	if _, err := c.Filters.Build(); err != nil {
		problems = append(problems, err)
	}
	if _, err := keymap.Build(c.Keys); err != nil {
		problems = append(problems, err)
	}

	return errors.Join(problems...)
}

// Build converts the filter configuration into a matcher set. Case-insensitive
// matching is always on for Windows and follows the setting elsewhere.
func (f FilterConfig) Build() (filters.Set, error) {
	includes, err := buildFilterRules("include", f.Includes)
	if err != nil {
		return filters.Set{}, err
	}
	excludes, err := buildFilterRules("exclude", f.Excludes)
	if err != nil {
		return filters.Set{}, err
	}
	return filters.New(includes, excludes, f.CaseInsensitive || runtime.GOOS == "windows")
}

func buildFilterRules(kind string, rules []FilterRule) ([]filters.Rule, error) {
	built := make([]filters.Rule, 0, len(rules))
	for index, rule := range rules {
		after, err := parseFilterTime(rule.ModifiedAfter)
		if err != nil {
			return nil, fmt.Errorf("filters.%s[%d].modified_after: %w", kind, index, err)
		}
		before, err := parseFilterTime(rule.ModifiedBefore)
		if err != nil {
			return nil, fmt.Errorf("filters.%s[%d].modified_before: %w", kind, index, err)
		}
		converted := filters.Rule{
			Pattern:        strings.TrimSpace(rule.Pattern),
			Extensions:     rule.Extensions,
			MinSize:        rule.MinSize,
			MaxSize:        rule.MaxSize,
			ModifiedAfter:  after,
			ModifiedBefore: before,
		}
		if err := converted.Validate(); err != nil {
			return nil, fmt.Errorf("filters.%s[%d]: %w", kind, index, err)
		}
		built = append(built, converted)
	}
	return built, nil
}

func parseFilterTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("must be an RFC 3339 timestamp: %w", err)
	}
	return parsed, nil
}

// Location describes where configuration is read from and written to.
type Location struct {
	// ReadPath is empty when no config file exists and defaults apply.
	ReadPath string
	// WritePath is where Save writes. It is set even when no file exists.
	WritePath string
	// Explicit reports that --config selected the path.
	Explicit bool
	// Found reports that the read path exists.
	Found bool
}

// Locator resolves configuration paths. UserConfigDir overrides the OS user
// config directory; an empty value uses the real one.
type Locator struct {
	UserConfigDir string
}

// Resolve finds the configuration file using this precedence:
// explicit --config path, then .digo.toml in startDir, then the user config
// directory. startDir should be absolute.
func (l Locator) Resolve(startDir, explicit string) (Location, error) {
	if explicit != "" {
		path, err := platform.ExpandPath(explicit)
		if err != nil {
			return Location{}, fmt.Errorf("resolve config path: %w", err)
		}
		found, err := regularFileExists(path)
		if err != nil {
			return Location{}, err
		}
		return Location{
			ReadPath:  path,
			WritePath: path,
			Explicit:  true,
			Found:     found,
		}, nil
	}

	projectPath := filepath.Join(startDir, ProjectFileName)
	found, err := regularFileExists(projectPath)
	if err != nil {
		return Location{}, err
	}
	if found {
		return Location{
			ReadPath:  projectPath,
			WritePath: projectPath,
			Found:     true,
		}, nil
	}

	userDir := l.UserConfigDir
	if userDir == "" {
		userDir, err = platform.UserConfigDir(AppDirName)
		if err != nil {
			return Location{}, fmt.Errorf("resolve user config directory: %w", err)
		}
	}
	userPath := filepath.Join(userDir, UserFileName)
	found, err = regularFileExists(userPath)
	if err != nil {
		return Location{}, err
	}
	if found {
		return Location{
			ReadPath:  userPath,
			WritePath: userPath,
			Found:     true,
		}, nil
	}

	return Location{WritePath: userPath}, nil
}

func regularFileExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("inspect config path %s: %w", path, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("config path %s is a directory", path)
	}
	return true, nil
}

// Load reads path on top of Defaults. A missing file or an empty path returns
// the defaults. Unknown TOML keys are rejected to catch typos.
func Load(path string) (Config, error) {
	cfg := Defaults()
	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}

	decoder := toml.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

// Save writes cfg to path atomically, creating parent directories as needed.
func Save(path string, cfg Config) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("save config: path must not be empty")
	}

	data, err := toml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := writeFileAtomic(path, data, 0o644); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm fs.FileMode) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err = file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Chmod(perm); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
