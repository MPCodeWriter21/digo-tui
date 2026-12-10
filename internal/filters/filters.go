// Package filters matches file paths against include and exclude rules. The
// same matcher is usable before analysis (to prune and skip entries) and after
// analysis (to filter candidate results).
package filters

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
)

// Target is the subset of file metadata that filter rules can inspect.
type Target struct {
	Path    string
	RelPath string
	Size    int64
	ModTime time.Time
	IsDir   bool
}

// Name returns the base name of the target.
func (t Target) Name() string {
	if rel := t.relative(); rel != "" {
		return path.Base(rel)
	}
	return path.Base(filepath.ToSlash(t.Path))
}

// Extension returns the lower-case extension including the leading dot.
func (t Target) Extension() string {
	return strings.ToLower(path.Ext(t.Name()))
}

func (t Target) relative() string {
	rel := strings.ReplaceAll(t.RelPath, `\`, "/")
	rel = strings.TrimPrefix(rel, "./")
	return strings.TrimPrefix(rel, "/")
}

// Rule is one match condition. Empty fields are ignored. Pattern matches the
// relative path when it contains a slash and the base name otherwise.
type Rule struct {
	Pattern        string
	Extensions     []string
	MinSize        int64
	MaxSize        int64
	ModifiedAfter  time.Time
	ModifiedBefore time.Time
}

// Validate checks that the rule can be evaluated.
func (r Rule) Validate() error {
	if r.Pattern != "" && !doublestar.ValidatePattern(r.Pattern) {
		return fmt.Errorf("invalid glob pattern %q", r.Pattern)
	}
	for _, extension := range r.Extensions {
		if strings.TrimSpace(strings.TrimPrefix(extension, ".")) == "" {
			return errors.New("extension must not be empty")
		}
	}
	if r.MinSize < 0 || r.MaxSize < 0 {
		return errors.New("size bounds must be zero or greater")
	}
	if r.MaxSize > 0 && r.MinSize > r.MaxSize {
		return errors.New("min size must not exceed max size")
	}
	if !r.ModifiedAfter.IsZero() && !r.ModifiedBefore.IsZero() && !r.ModifiedAfter.Before(r.ModifiedBefore) {
		return errors.New("modified_after must be before modified_before")
	}
	return nil
}

func (r Rule) hasMetadataBounds() bool {
	return r.MinSize > 0 || r.MaxSize > 0 || !r.ModifiedAfter.IsZero() || !r.ModifiedBefore.IsZero()
}

func (r Rule) matches(target Target, caseInsensitive bool) bool {
	if r.hasMetadataBounds() && target.IsDir {
		return false
	}

	if r.Pattern != "" {
		subject := target.relative()
		if !strings.Contains(r.Pattern, "/") {
			subject = target.Name()
		}
		pattern := r.Pattern
		if caseInsensitive {
			subject = strings.ToLower(subject)
			pattern = strings.ToLower(pattern)
		}
		matched, err := doublestar.Match(pattern, subject)
		if err != nil || !matched {
			return false
		}
	}

	if len(r.Extensions) > 0 {
		extension := target.Extension()
		found := false
		for _, candidate := range r.Extensions {
			candidate = strings.ToLower(strings.TrimSpace(candidate))
			if !strings.HasPrefix(candidate, ".") {
				candidate = "." + candidate
			}
			if extension == candidate {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if r.MinSize > 0 && target.Size < r.MinSize {
		return false
	}
	if r.MaxSize > 0 && target.Size > r.MaxSize {
		return false
	}
	if !r.ModifiedAfter.IsZero() && !target.ModTime.After(r.ModifiedAfter) {
		return false
	}
	if !r.ModifiedBefore.IsZero() && !target.ModTime.Before(r.ModifiedBefore) {
		return false
	}

	return true
}

// Set is an include/exclude rule collection. With no include rules every
// target is included; any matching exclude rule wins.
type Set struct {
	Includes        []Rule
	Excludes        []Rule
	CaseInsensitive bool
}

// New validates and builds a Set.
func New(includes, excludes []Rule, caseInsensitive bool) (Set, error) {
	for i, rule := range includes {
		if err := rule.Validate(); err != nil {
			return Set{}, fmt.Errorf("include rule %d: %w", i, err)
		}
	}
	for i, rule := range excludes {
		if err := rule.Validate(); err != nil {
			return Set{}, fmt.Errorf("exclude rule %d: %w", i, err)
		}
	}
	return Set{
		Includes:        append([]Rule(nil), includes...),
		Excludes:        append([]Rule(nil), excludes...),
		CaseInsensitive: caseInsensitive,
	}, nil
}

// FromPatterns builds a Set from pattern strings.
func FromPatterns(includes, excludes []string, caseInsensitive bool) (Set, error) {
	includeRules := make([]Rule, 0, len(includes))
	for _, pattern := range includes {
		includeRules = append(includeRules, Rule{Pattern: pattern})
	}
	excludeRules := make([]Rule, 0, len(excludes))
	for _, pattern := range excludes {
		excludeRules = append(excludeRules, Rule{Pattern: pattern})
	}
	return New(includeRules, excludeRules, caseInsensitive)
}

// Included reports whether no include rules exist or at least one matches.
func (s Set) Included(target Target) bool {
	if len(s.Includes) == 0 {
		return true
	}
	for _, rule := range s.Includes {
		if rule.matches(target, s.CaseInsensitive) {
			return true
		}
	}
	return false
}

// Excluded reports whether any exclude rule matches.
func (s Set) Excluded(target Target) bool {
	for _, rule := range s.Excludes {
		if rule.matches(target, s.CaseInsensitive) {
			return true
		}
	}
	return false
}

// Allows reports whether a target should be emitted.
func (s Set) Allows(target Target) bool {
	return s.Included(target) && !s.Excluded(target)
}

// Prunes reports whether a directory must not be descended into.
func (s Set) Prunes(target Target) bool {
	return target.IsDir && s.Excluded(target)
}
