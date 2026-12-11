package analyzer

import (
	"context"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MPCodeWriter21/digo-tui/internal/dirsize"
	"github.com/MPCodeWriter21/digo-tui/internal/filters"
	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

// OverviewProgress reports the shared progress of a full overview scan.
type OverviewProgress struct {
	// Phase is the stage currently running: "files", "duplicates", "temp",
	// "special", or "done".
	Phase       string
	Files       int64
	Directories int64
	Bytes       int64
	Errors      int
	CurrentPath string
	// Completed and Total count finished stages out of four.
	Completed int
	Total     int
}

// OverviewFile is one of the largest files in a scan.
type OverviewFile struct {
	Path    string
	RelPath string
	Name    string
	Size    int64
	ModTime time.Time
}

// OverviewDuplicate summarises the duplicate finder result.
type OverviewDuplicate struct {
	Strategy string
	Groups   int
	Files    int64
	Wasted   int64
	Bytes    int64
}

// OverviewTemp summarises the temp-file finder result per category.
type OverviewTemp struct {
	Items    int64
	Bytes    int64
	Groups   int
	Patterns int64
	Empty    int64
	Dirs     int64
	Broken   int64
}

// OverviewSpecial is a recognized special directory with its total size.
type OverviewSpecial struct {
	Path    string
	RelPath string
	Kind    special.Kind
	Bytes   int64
}

// OverviewResult is the complete report for one directory.
type OverviewResult struct {
	Files       int64
	Directories int64
	Bytes       int64
	Errors      []PathError
	Types       []TypeStat
	TypeTotal   int
	Largest     []OverviewFile
	Duplicates  OverviewDuplicate
	Temp        OverviewTemp
	EmptyFiles  int64
	EmptyDirs   int64
	BrokenLinks int64
	Specials    []OverviewSpecial
	// SpecialTotal counts every recognized directory before the TopN cut.
	SpecialTotal int
	Duration     time.Duration
}

// OverviewOptions configure a full overview scan. Duplicate and temp settings
// mirror their finder options; TopN defaults to 10.
type OverviewOptions struct {
	Root     string
	MaxDepth int
	Workers  int
	Filters  filters.Set

	TopN int

	Rules                     DuplicateRules
	Strategy                  DuplicateStrategy
	SampleSize                int64
	MinSize                   int64
	FuzzyThreshold            float64
	MediaTokens               []string
	MediaRequireSameExtension bool

	UseBuiltinTempPatterns bool
	TempPatterns           []string

	Progress func(OverviewProgress)
}

// AnalyzeOverview runs the file summary, duplicate finder, temp finder, and
// special-directory detection against one root. The three scans run
// concurrently under a shared cancellation context and split the worker
// budget, so the total stays near Options.Workers.
func AnalyzeOverview(ctx context.Context, opts OverviewOptions) (OverviewResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	started := time.Now()
	if opts.TopN <= 0 {
		opts.TopN = 10
	}
	if opts.Strategy == "" {
		opts.Strategy = DuplicateBySizeSamples
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > 256 {
		workers = 256
	}
	scanWorkers := max(1, workers/3)

	var result OverviewResult
	var progressMu sync.Mutex
	var completed atomic.Int32

	report := func(progress OverviewProgress) {
		if opts.Progress == nil {
			return
		}
		progress.Completed = int(completed.Load())
		progress.Total = 4
		progressMu.Lock()
		defer progressMu.Unlock()
		opts.Progress(progress)
	}

	scanCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		walkStats  walkStats
		walkErr    error
		dupResult  DuplicateResult
		dupErr     error
		tempResult TempResult
		tempErr    error
		wg         sync.WaitGroup
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		stats, err := walkOverview(scanCtx, opts, scanWorkers, report)
		walkStats, walkErr = stats, err
		completed.Add(1)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		dupResult, dupErr = FindDuplicates(scanCtx, DuplicateOptions{
			Root:                      opts.Root,
			Rules:                     opts.Rules,
			Strategy:                  opts.Strategy,
			SampleSize:                opts.SampleSize,
			MinSize:                   opts.MinSize,
			MaxDepth:                  opts.MaxDepth,
			Workers:                   scanWorkers,
			Filters:                   opts.Filters,
			FuzzyThreshold:            opts.FuzzyThreshold,
			MediaTokens:               opts.MediaTokens,
			MediaRequireSameExtension: opts.MediaRequireSameExtension,
			Progress: func(progress DuplicateProgress) {
				report(OverviewProgress{
					Phase:       "duplicates",
					Files:       progress.Scanned,
					Bytes:       progress.ProcessedBytes,
					Errors:      progress.Errors,
					CurrentPath: progress.CurrentPath,
				})
			},
		})
		completed.Add(1)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		tempResult, tempErr = FindTempFiles(scanCtx, TempOptions{
			Root:               opts.Root,
			MaxDepth:           opts.MaxDepth,
			Workers:            scanWorkers,
			Filters:            opts.Filters,
			UseBuiltinPatterns: opts.UseBuiltinTempPatterns,
			Patterns:           opts.TempPatterns,
			Progress: func(progress TempProgress) {
				report(OverviewProgress{
					Phase:       "temp",
					Files:       progress.Scanned,
					Bytes:       progress.Bytes,
					Errors:      progress.Errors,
					CurrentPath: progress.CurrentPath,
				})
			},
		})
		completed.Add(1)
	}()

	wg.Wait()

	result.Files = walkStats.Result.Files
	result.Directories = walkStats.Result.Directories
	result.Bytes = walkStats.Result.Bytes
	result.Errors = append(result.Errors, walkStats.Result.Errors...)
	result.TypeTotal = len(walkStats.Types)
	result.Types = walkStats.Types
	if len(result.Types) > opts.TopN {
		result.Types = result.Types[:opts.TopN]
	}
	result.Largest = walkStats.Largest
	result.EmptyFiles = walkStats.EmptyFiles
	result.EmptyDirs = walkStats.EmptyDirs
	result.BrokenLinks = walkStats.BrokenLinks
	label := string(opts.Strategy)
	if !opts.Rules.Empty() {
		label = opts.Rules.String()
	}
	result.Duplicates = summariseDuplicates(dupResult, label)
	result.Temp = summariseTemp(tempResult)

	if err := ctx.Err(); err != nil {
		result.Duration = time.Since(started)
		return result, err
	}
	if walkErr != nil {
		result.Duration = time.Since(started)
		return result, walkErr
	}
	if dupErr != nil {
		result.Duration = time.Since(started)
		return result, dupErr
	}
	if tempErr != nil {
		result.Duration = time.Since(started)
		return result, tempErr
	}

	result.Errors = mergeOverviewErrors(result.Errors, dupResult.Errors, tempResult.Errors)
	result.Specials = detectSpecials(scanCtx, walkStats.DirectoriesList, scanWorkers)
	result.SpecialTotal = len(result.Specials)
	if len(result.Specials) > opts.TopN {
		result.Specials = result.Specials[:opts.TopN]
	}
	completed.Add(1)
	report(OverviewProgress{Phase: "special"})

	if err := ctx.Err(); err != nil {
		result.Duration = time.Since(started)
		return result, err
	}
	result.Duration = time.Since(started)
	report(OverviewProgress{Phase: "done"})
	return result, nil
}

// walkStats is the internal aggregation of one overview walk.
type walkStats struct {
	Result          Result
	Types           []TypeStat
	Largest         []OverviewFile
	EmptyFiles      int64
	EmptyDirs       int64
	BrokenLinks     int64
	DirectoriesList []string
}

func walkOverview(ctx context.Context, opts OverviewOptions, workers int, report func(OverviewProgress)) (walkStats, error) {
	var stats walkStats
	counts := make(map[string]*TypeStat)
	dirs := make(map[string]struct{})
	children := make(map[string]struct{})
	largest := make([]OverviewFile, 0, opts.TopN)

	walkResult, err := Walk(ctx, Options{
		Root:     opts.Root,
		Workers:  workers,
		MaxDepth: opts.MaxDepth,
		Filters:  opts.Filters,
		Progress: func(progress Progress) {
			report(OverviewProgress{
				Phase:       "files",
				Files:       progress.Files,
				Directories: progress.Directories,
				Bytes:       progress.Bytes,
				Errors:      progress.Errors,
				CurrentPath: progress.CurrentPath,
			})
		},
		Visit: func(entry Entry) error {
			if entry.IsDir() {
				dirs[entry.Path] = struct{}{}
				stats.DirectoriesList = append(stats.DirectoriesList, entry.Path)
			}
			if entry.RelPath != "" {
				children[filepath.Dir(entry.Path)] = struct{}{}
			}
			if entry.IsFile() {
				if entry.Size == 0 {
					stats.EmptyFiles++
				}
				label := TypeLabel(entry.Name)
				stat, ok := counts[label]
				if !ok {
					stat = &TypeStat{Extension: label}
					counts[label] = stat
				}
				stat.Count++
				stat.Bytes += entry.Size
				largest = insertLargest(largest, OverviewFile{
					Path:    entry.Path,
					RelPath: entry.RelPath,
					Name:    entry.Name,
					Size:    entry.Size,
					ModTime: entry.ModTime,
				}, opts.TopN)
			}
			if entry.Kind == KindSymlink && entry.LinkBroken {
				stats.BrokenLinks++
			}
			return nil
		},
	})
	stats.Result = walkResult
	stats.Largest = largest
	stats.EmptyDirs = 0
	for dir := range dirs {
		if _, ok := children[dir]; !ok {
			stats.EmptyDirs++
		}
	}
	stats.Types = make([]TypeStat, 0, len(counts))
	for _, stat := range counts {
		stat.CountPercent = percentOf(stat.Count, walkResult.Files)
		stat.SizePercent = percentOf(stat.Bytes, walkResult.Bytes)
		stats.Types = append(stats.Types, *stat)
	}
	sort.Slice(stats.Types, func(i, j int) bool {
		if stats.Types[i].Bytes != stats.Types[j].Bytes {
			return stats.Types[i].Bytes > stats.Types[j].Bytes
		}
		if stats.Types[i].Count != stats.Types[j].Count {
			return stats.Types[i].Count > stats.Types[j].Count
		}
		return stats.Types[i].Extension < stats.Types[j].Extension
	})
	return stats, err
}

func insertLargest(items []OverviewFile, file OverviewFile, limit int) []OverviewFile {
	if len(items) < limit {
		items = append(items, file)
		sortOverviewFiles(items)
		return items
	}
	if len(items) == 0 || file.Size <= items[len(items)-1].Size {
		return items
	}
	items[len(items)-1] = file
	sortOverviewFiles(items)
	return items
}

func sortOverviewFiles(items []OverviewFile) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Size != items[j].Size {
			return items[i].Size > items[j].Size
		}
		return items[i].Path < items[j].Path
	})
}

func summariseDuplicates(result DuplicateResult, strategy string) OverviewDuplicate {
	summary := OverviewDuplicate{Strategy: strategy, Bytes: result.Bytes}
	groups := make([]DuplicateGroup, 0, len(result.Groups)+len(result.FuzzyGroups))
	groups = append(groups, result.Groups...)
	groups = append(groups, result.FuzzyGroups...)
	summary.Groups = len(groups)
	for _, group := range groups {
		summary.Wasted += group.Wasted
		summary.Files += int64(len(group.Files))
	}
	return summary
}

func summariseTemp(result TempResult) OverviewTemp {
	summary := OverviewTemp{Items: result.Items, Bytes: result.Bytes, Groups: len(result.Groups)}
	for _, group := range result.Groups {
		switch group.Category {
		case TempPatternFiles:
			summary.Patterns += int64(len(group.Items))
		case TempEmptyFiles:
			summary.Empty += int64(len(group.Items))
		case TempEmptyDirectories:
			summary.Dirs += int64(len(group.Items))
		case TempBrokenSymlinks:
			summary.Broken += int64(len(group.Items))
		}
	}
	return summary
}

// mergeOverviewErrors keeps one entry per path and operation. The three scans
// walk the same paths, so a permission error would otherwise be counted three
// times.
func mergeOverviewErrors(lists ...[]PathError) []PathError {
	seen := make(map[string]struct{})
	merged := make([]PathError, 0)
	for _, list := range lists {
		for _, problem := range list {
			key := problem.Op + "\\x00" + problem.Path
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, problem)
		}
	}
	return merged
}

// detectSpecials tests every directory for a known role, then sizes the
// matches. Detection runs in parallel because each probe reads marker files.
func detectSpecials(ctx context.Context, dirs []string, workers int) []OverviewSpecial {
	if len(dirs) == 0 {
		return nil
	}
	if workers <= 0 {
		workers = 1
	}
	jobs := make(chan string)
	results := make(chan OverviewSpecial)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for dir := range jobs {
				if ctx.Err() != nil {
					return
				}
				kind := special.Detect(dir)
				if kind == special.None {
					continue
				}
				size, err := dirsize.Size(ctx, dir)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					continue
				}
				select {
				case results <- OverviewSpecial{Path: dir, Kind: kind, Bytes: size}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, dir := range dirs {
			select {
			case jobs <- dir:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	specials := make([]OverviewSpecial, 0)
	for item := range results {
		specials = append(specials, item)
	}
	sort.Slice(specials, func(i, j int) bool {
		if specials[i].Bytes != specials[j].Bytes {
			return specials[i].Bytes > specials[j].Bytes
		}
		return specials[i].Path < specials[j].Path
	})
	return specials
}
