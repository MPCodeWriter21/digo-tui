package analyzer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

// TempCategory groups useless-file results.
type TempCategory string

const (
	// TempPatternFiles match a built-in or user-defined temp pattern.
	TempPatternFiles TempCategory = "pattern"
	// TempEmptyFiles are zero-byte regular files.
	TempEmptyFiles TempCategory = "empty-file"
	// TempEmptyDirectories contain no entries.
	TempEmptyDirectories TempCategory = "empty-directory"
	// TempBrokenSymlinks point at a missing target.
	TempBrokenSymlinks TempCategory = "broken-symlink"
)

// Label returns the user-facing category name.
func (c TempCategory) Label() string {
	switch c {
	case TempPatternFiles:
		return "Temp and backup files"
	case TempEmptyFiles:
		return "Empty files"
	case TempEmptyDirectories:
		return "Empty directories"
	case TempBrokenSymlinks:
		return "Broken symlinks"
	default:
		return string(c)
	}
}

// BuiltinTempPatterns are the broad default patterns. Patterns without a slash
// match the base name; patterns with a slash match the path relative to the
// scan root.
var BuiltinTempPatterns = []string{
	"*.tmp",
	"*.temp",
	"*.bak",
	"*.backup",
	"*.old",
	"*.orig",
	"*.rej",
	"*~",
	"*.swp",
	"*.swo",
	"*.swn",
	".#*",
	"#*#",
	"*.part",
	"*.partial",
	"*.crdownload",
	"*.download",
	"~$*",
	".~lock.*#",
	".DS_Store",
	"Thumbs.db",
	"desktop.ini",
}

// TempPhase names the stage of a temp scan.
type TempPhase string

const (
	// TempScanning collects entries and pattern matches.
	TempScanning TempPhase = "scanning"
	// TempChecking verifies whether directories are empty.
	TempChecking TempPhase = "checking"
	// TempDone is the final snapshot.
	TempDone TempPhase = "done"
)

// TempProgress is a throttled snapshot of a temp scan.
type TempProgress struct {
	Phase       TempPhase
	Scanned     int64
	Matched     int64
	Bytes       int64
	Errors      int
	CurrentPath string
}

// TempOptions configure a temp-file scan.
type TempOptions struct {
	Root               string
	MaxDepth           int
	Workers            int
	Filters            filters.Set
	UseBuiltinPatterns bool
	Patterns           []string
	Progress           func(TempProgress)
}

// TempItem is one useless file, directory, or broken symlink.
type TempItem struct {
	Path    string
	RelPath string
	Name    string
	Size    int64
	ModTime time.Time
	Pattern string
	Kind    special.Kind
	IsDir   bool
}

// TempGroup is one result category.
type TempGroup struct {
	Category TempCategory
	Items    []TempItem
	Bytes    int64
}

// TempResult summarises a temp-file scan.
type TempResult struct {
	Groups []TempGroup
	Items  int64
	Bytes  int64
	Errors []PathError
}

// FindTempFiles scans opts.Root for pattern matches, empty files, empty
// directories, and broken symlinks.
func FindTempFiles(ctx context.Context, opts TempOptions) (TempResult, error) {
	var result TempResult

	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if opts.MaxDepth < 0 {
		return result, errors.New("max depth must be zero or greater")
	}

	patterns := make([]string, 0, len(opts.Patterns)+len(BuiltinTempPatterns))
	if opts.UseBuiltinPatterns {
		patterns = append(patterns, BuiltinTempPatterns...)
	}
	patterns = append(patterns, opts.Patterns...)
	patterns = normalizeTempPatterns(patterns)
	for _, pattern := range patterns {
		if !doublestar.ValidatePattern(pattern) {
			return result, fmt.Errorf("invalid temp pattern %q", pattern)
		}
	}

	caseInsensitive := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	reporter := &tempReporter{
		fn: opts.Progress,
		progress: TempProgress{
			Phase: TempScanning,
		},
	}
	reporter.force()

	var (
		patternItems []TempItem
		emptyFiles   []TempItem
		brokenLinks  []TempItem
		directories  []Entry
	)

	walkResult, walkErr := Walk(ctx, Options{
		Root:     opts.Root,
		Workers:  opts.Workers,
		MaxDepth: opts.MaxDepth,
		Filters:  opts.Filters,
		Progress: func(progress Progress) {
			reporter.update(func(snapshot *TempProgress) {
				snapshot.Phase = TempScanning
				snapshot.Scanned = progress.Entries
				snapshot.Errors = progress.Errors
				snapshot.CurrentPath = progress.CurrentPath
			})
		},
		Visit: func(entry Entry) error {
			if entry.IsDir() {
				directories = append(directories, entry)
				return nil
			}
			if entry.Kind == KindSymlink && entry.LinkBroken {
				brokenLinks = append(brokenLinks, tempItem(entry, ""))
				reporter.matched(entry.Path)
				return nil
			}
			if !entry.IsFile() {
				return nil
			}

			if pattern, ok := matchTempPatterns(patterns, entry, caseInsensitive); ok {
				patternItems = append(patternItems, tempItem(entry, pattern))
				reporter.matched(entry.Path)
				return nil
			}
			if entry.Size == 0 {
				emptyFiles = append(emptyFiles, tempItem(entry, ""))
				reporter.matched(entry.Path)
			}
			return nil
		},
	})

	result.Errors = append(result.Errors, walkResult.Errors...)
	if walkErr != nil && !errors.Is(walkErr, context.Canceled) && !errors.Is(walkErr, context.DeadlineExceeded) {
		return result, walkErr
	}

	reporter.update(func(snapshot *TempProgress) {
		snapshot.Phase = TempChecking
		snapshot.Scanned = walkResult.Entries
		snapshot.Errors = len(result.Errors)
	})
	reporter.force()

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	emptyDirectories := make([]bool, len(directories))
	parallelFor(ctx, workers, len(directories), func(index int) {
		if ctx.Err() != nil {
			return
		}
		entries, err := os.ReadDir(directories[index].Path)
		if err == nil && len(entries) == 0 {
			emptyDirectories[index] = true
		}
		reporter.processed(directories[index].Path)
	})

	groups := make([]TempGroup, 0, 4)
	groups = appendTempGroup(groups, TempPatternFiles, patternItems)
	groups = appendTempGroup(groups, TempEmptyFiles, emptyFiles)

	emptyDirs := make([]TempItem, 0)
	for index, entry := range directories {
		if emptyDirectories[index] {
			emptyDirs = append(emptyDirs, tempItem(entry, ""))
		}
	}
	groups = appendTempGroup(groups, TempEmptyDirectories, emptyDirs)
	groups = appendTempGroup(groups, TempBrokenSymlinks, brokenLinks)

	for _, group := range groups {
		sort.Slice(group.Items, func(i, j int) bool {
			return group.Items[i].RelPath < group.Items[j].RelPath
		})
		result.Items += int64(len(group.Items))
		result.Bytes += group.Bytes
	}
	result.Groups = groups

	reporter.update(func(snapshot *TempProgress) {
		snapshot.Phase = TempDone
		snapshot.Scanned = walkResult.Entries
		snapshot.Matched = result.Items
		snapshot.Bytes = result.Bytes
		snapshot.Errors = len(result.Errors)
	})
	reporter.force()

	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

func normalizeTempPatterns(patterns []string) []string {
	seen := make(map[string]struct{}, len(patterns))
	unique := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if _, ok := seen[pattern]; ok {
			continue
		}
		seen[pattern] = struct{}{}
		unique = append(unique, pattern)
	}
	return unique
}

func matchTempPatterns(patterns []string, entry Entry, caseInsensitive bool) (string, bool) {
	for _, pattern := range patterns {
		original := pattern
		subject := entry.Name
		if strings.Contains(pattern, "/") {
			subject = entry.RelPath
		}
		if caseInsensitive {
			subject = strings.ToLower(subject)
			pattern = strings.ToLower(pattern)
		}
		matched, err := doublestar.Match(pattern, subject)
		if err == nil && matched {
			return original, true
		}
	}
	return "", false
}

func tempItem(entry Entry, pattern string) TempItem {
	item := TempItem{
		Path:    entry.Path,
		RelPath: entry.RelPath,
		Name:    entry.Name,
		Size:    entry.Size,
		ModTime: entry.ModTime,
		Pattern: pattern,
		IsDir:   entry.IsDir(),
	}
	if item.IsDir {
		item.Kind = special.Detect(entry.Path)
	}
	return item
}

func appendTempGroup(groups []TempGroup, category TempCategory, items []TempItem) []TempGroup {
	if len(items) == 0 {
		return groups
	}
	var bytes int64
	for _, item := range items {
		if !item.IsDir {
			bytes += item.Size
		}
	}
	return append(groups, TempGroup{Category: category, Items: items, Bytes: bytes})
}

type tempReporter struct {
	fn func(TempProgress)

	mu        sync.Mutex
	progress  TempProgress
	lastEmit  time.Time
	lastCount int64
}

func (r *tempReporter) update(change func(*TempProgress)) {
	if r == nil || r.fn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	change(&r.progress)
	if r.progress.Scanned-r.lastCount < progressEveryEntries && time.Since(r.lastEmit) < progressEveryPeriod {
		return
	}
	r.emitLocked()
}

func (r *tempReporter) force() {
	if r == nil || r.fn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.emitLocked()
}

func (r *tempReporter) emitLocked() {
	r.fn(r.progress)
	r.lastEmit = time.Now()
	r.lastCount = r.progress.Scanned
}

func (r *tempReporter) matched(path string) {
	if r == nil || r.fn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.progress.Matched++
	r.progress.CurrentPath = path
}

func (r *tempReporter) processed(path string) {
	if r == nil || r.fn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.progress.Scanned++
	r.progress.CurrentPath = path
	if r.progress.Scanned-r.lastCount < progressEveryEntries && time.Since(r.lastEmit) < progressEveryPeriod {
		return
	}
	r.emitLocked()
}
