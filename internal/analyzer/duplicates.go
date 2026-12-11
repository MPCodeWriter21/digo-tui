package analyzer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MPCodeWriter21/digo-tui/internal/filters"
)

// DuplicateStrategy selects how duplicate files are matched.
type DuplicateStrategy string

const (
	// DuplicateBySizeSamples groups by size and compares SHA-256 hashes of the
	// first and last SampleSize bytes.
	DuplicateBySizeSamples DuplicateStrategy = "size-samples"
	// DuplicateByFullHash compares full SHA-256 hashes.
	DuplicateByFullHash DuplicateStrategy = "full-hash"
	// DuplicateByFullBytes compares complete file contents.
	DuplicateByFullBytes DuplicateStrategy = "full-bytes"
	// DuplicateByName matches the full file name and size, using OS-native
	// case sensitivity.
	DuplicateByName DuplicateStrategy = "name"
	// DuplicateByMediaName groups media files by their normalized title across
	// container extensions.
	DuplicateByMediaName DuplicateStrategy = "media-name"
	// DuplicateByMediaNameFuzzy also groups similar normalized titles within
	// the same media class.
	DuplicateByMediaNameFuzzy DuplicateStrategy = "media-name-fuzzy"

	defaultDuplicateSampleSize = 4 * 1024
	compareChunkSize           = 64 * 1024
)

// Valid reports whether s is a known duplicate strategy.
func (s DuplicateStrategy) Valid() bool {
	switch s {
	case DuplicateBySizeSamples, DuplicateByFullHash, DuplicateByFullBytes, DuplicateByName,
		DuplicateByMediaName, DuplicateByMediaNameFuzzy:
		return true
	default:
		return false
	}
}

// ParseDuplicateStrategy converts a configuration value to a strategy.
func ParseDuplicateStrategy(value string) (DuplicateStrategy, error) {
	strategy := DuplicateStrategy(strings.ToLower(strings.TrimSpace(value)))
	if !strategy.Valid() {
		return "", fmt.Errorf("unknown duplicate strategy %q", value)
	}
	return strategy, nil
}

// DuplicateScope selects what a duplicate scan compares.
type DuplicateScope string

const (
	// DuplicateScopeFiles compares regular files.
	DuplicateScopeFiles DuplicateScope = "files"
	// DuplicateScopeDirectories compares whole directory trees.
	DuplicateScopeDirectories DuplicateScope = "directories"
	// DuplicateScopeBoth compares files and directory trees.
	DuplicateScopeBoth DuplicateScope = "both"
)

// Valid reports whether s is a known scan scope.
func (s DuplicateScope) Valid() bool {
	switch s {
	case DuplicateScopeFiles, DuplicateScopeDirectories, DuplicateScopeBoth:
		return true
	default:
		return false
	}
}

// IncludesFiles reports whether the scan reports file groups.
func (s DuplicateScope) IncludesFiles() bool {
	return s == DuplicateScopeFiles || s == DuplicateScopeBoth
}

// IncludesDirectories reports whether the scan reports directory groups.
func (s DuplicateScope) IncludesDirectories() bool {
	return s == DuplicateScopeDirectories || s == DuplicateScopeBoth
}

// ParseDuplicateScope converts a configuration value to a scope.
func ParseDuplicateScope(value string) (DuplicateScope, error) {
	scope := DuplicateScope(strings.ToLower(strings.TrimSpace(value)))
	if !scope.Valid() {
		return "", fmt.Errorf("unknown duplicate scope %q", value)
	}
	return scope, nil
}

// DuplicatePhase names the stage of a duplicate scan.
type DuplicatePhase string

const (
	// DuplicateScanning is collecting candidate files.
	DuplicateScanning DuplicatePhase = "scanning"
	// DuplicatePreparing removes hard-link aliases and groups candidates.
	DuplicatePreparing DuplicatePhase = "preparing"
	// DuplicateComparing is hashing or comparing candidates.
	DuplicateComparing DuplicatePhase = "comparing"
	// DuplicateDone is the final snapshot.
	DuplicateDone DuplicatePhase = "done"
)

// DuplicateProgress is a throttled snapshot of a duplicate scan.
type DuplicateProgress struct {
	Phase          DuplicatePhase
	Scanned        int64
	Candidates     int64
	Processed      int64
	ProcessedBytes int64
	Groups         int
	Bytes          int64
	Errors         int
	CurrentPath    string
}

// DuplicateOptions configure a duplicate scan.
type DuplicateOptions struct {
	Root     string
	Strategy DuplicateStrategy
	// Rules overrides Strategy when it contains at least one group. Groups are
	// OR-ed and the clauses inside one group are AND-ed.
	Rules      DuplicateRules
	SampleSize int64
	// Scope selects files, directories, or both. Empty means files.
	Scope    DuplicateScope
	MinSize  int64
	MaxDepth int
	Workers  int
	Filters  filters.Set
	Progress func(DuplicateProgress)
	// FuzzyThreshold is the minimum media-title similarity for fuzzy matching.
	// Zero uses DefaultFuzzyThreshold.
	FuzzyThreshold float64
	// MediaTokens extends the built-in release-tag dictionary.
	MediaTokens []string
	// MediaRequireSameExtension limits media matching to one container
	// extension. Zero keeps cross-extension matching.
	MediaRequireSameExtension bool
}

// DuplicateFile is one file in a duplicate group.
type DuplicateFile struct {
	Path    string
	RelPath string
	Name    string
	Size    int64
	ModTime time.Time
}

// DuplicateGroup is a set of two or more files with the same content, name, or
// sample hash depending on the strategy. Media groups may contain files of
// different sizes; Wasted keeps the largest file and counts the rest.
type DuplicateGroup struct {
	Size       int64
	Files      []DuplicateFile
	Wasted     int64
	Similarity float64
}

// DuplicateResult summarises a scan. Files counts the regular files the walker
// emitted. Candidates counts the files at or above MinSize after hard-link
// aliases are removed, and Bytes is their total size. A directory scope keeps
// small files in Files so tree comparison stays correct.
type DuplicateResult struct {
	Groups      []DuplicateGroup
	FuzzyGroups []DuplicateGroup
	// DirectoryGroups holds identical directory trees when the scope includes
	// directories.
	DirectoryGroups []DirectoryGroup
	Files           int64
	Candidates      int64
	Bytes           int64
	Errors          []PathError
}

// DirectoryWasted returns the wasted space across the directory groups.
func (r DuplicateResult) DirectoryWasted() int64 {
	var total int64
	for _, group := range r.DirectoryGroups {
		total += group.Wasted
	}
	return total
}

// Wasted returns the total wasted space across every group.
func (r DuplicateResult) Wasted() int64 {
	var total int64
	for _, group := range r.Groups {
		total += group.Wasted
	}
	for _, group := range r.FuzzyGroups {
		total += group.Wasted
	}
	return total
}

type duplicateCandidate struct {
	entry Entry
}

// FindDuplicates scans opts.Root for duplicate files, directory trees, or
// both. Symlinks are recorded by the walker but never followed or considered
// as file candidates, and hard-link aliases count once. A cancelled scan
// returns the partial result and the context error.
func FindDuplicates(ctx context.Context, opts DuplicateOptions) (DuplicateResult, error) {
	var result DuplicateResult

	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	rules := opts.Rules
	if rules.Empty() {
		if !opts.Strategy.Valid() {
			return result, fmt.Errorf("unknown duplicate strategy %q", opts.Strategy)
		}
		rules = LegacyDuplicateRules(opts.Strategy, opts.SampleSize, opts.FuzzyThreshold)
	}
	if err := rules.Validate(); err != nil {
		return result, err
	}
	if opts.MinSize < 0 {
		return result, errors.New("minimum size must be zero or greater")
	}
	if opts.SampleSize < 0 {
		return result, errors.New("sample size must be zero or greater")
	}
	if opts.MaxDepth < 0 {
		return result, errors.New("max depth must be zero or greater")
	}
	if opts.FuzzyThreshold < 0 || opts.FuzzyThreshold > 1 {
		return result, errors.New("fuzzy threshold must be between 0 and 1")
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > maxWorkers {
		workers = maxWorkers
	}

	scope := opts.Scope
	if scope == "" {
		scope = DuplicateScopeFiles
	}
	if !scope.Valid() {
		return result, fmt.Errorf("unknown duplicate scope %q", scope)
	}
	scanDirectories := scope.IncludesDirectories()

	var (
		candidates []duplicateCandidate
		entries    []Entry
		files      int64
	)

	minFileSize := opts.MinSize
	if scanDirectories {
		// Directory comparison needs every file, including files below the
		// file-reporting minimum.
		minFileSize = 0
	}
	walkResult, walkErr := Walk(ctx, Options{
		Root:              opts.Root,
		Workers:           opts.Workers,
		MaxDepth:          opts.MaxDepth,
		MinFileSize:       minFileSize,
		Filters:           opts.Filters,
		TrackFileIdentity: true,
		Progress: func(progress Progress) {
			if opts.Progress == nil {
				return
			}
			opts.Progress(DuplicateProgress{
				Phase:       DuplicateScanning,
				Scanned:     progress.Entries,
				Bytes:       progress.Bytes,
				Errors:      progress.Errors,
				CurrentPath: progress.CurrentPath,
			})
		},
		Visit: func(entry Entry) error {
			if scanDirectories {
				entries = append(entries, entry)
			}
			if !entry.IsFile() {
				return nil
			}
			files++
			if !scanDirectories && entry.Size < opts.MinSize {
				return nil
			}
			candidates = append(candidates, duplicateCandidate{entry: entry})
			return nil
		},
	})

	result.Files = files
	result.Errors = append(result.Errors, walkResult.Errors...)
	if walkErr != nil && !errors.Is(walkErr, context.Canceled) && !errors.Is(walkErr, context.DeadlineExceeded) {
		return result, walkErr
	}

	reporter := &duplicateReporter{
		fn: opts.Progress,
		progress: DuplicateProgress{
			Phase:      DuplicatePreparing,
			Scanned:    result.Files,
			Candidates: int64(len(candidates)),
			Errors:     len(result.Errors),
		},
	}
	reporter.force()

	candidates, aliases, prepareErr := uniqueCandidates(ctx, candidates, workers, reporter)
	result.Candidates = int64(eligibleCount(candidates, opts.MinSize))
	for _, candidate := range candidates {
		if candidate.entry.Size >= opts.MinSize {
			result.Bytes += candidate.entry.Size
		}
	}
	if prepareErr != nil {
		reporter.update(func(progress *DuplicateProgress) {
			progress.Candidates = result.Candidates
			progress.Bytes = result.Bytes
			progress.Errors = len(result.Errors)
		})
		reporter.force()
		return result, prepareErr
	}

	reporter.update(func(progress *DuplicateProgress) {
		progress.Phase = DuplicateComparing
		progress.Candidates = result.Candidates
		progress.Processed = 0
		progress.ProcessedBytes = 0
		progress.Bytes = result.Bytes
		progress.Errors = len(result.Errors)
	})
	reporter.force()

	engine := newRuleEngine(ctx, candidates, workers, reporter, opts)
	groups, fuzzyGroups, ruleErrs, ruleErr := engine.run(rules)
	result.Errors = append(result.Errors, ruleErrs...)
	if scope.IncludesFiles() {
		displayGroups, displayFuzzy := groups, fuzzyGroups
		if scanDirectories && opts.MinSize > 0 {
			displayGroups = filterGroupsByMinSize(groups, opts.MinSize)
			displayFuzzy = filterGroupsByMinSize(fuzzyGroups, opts.MinSize)
		}
		result.Groups = displayGroups
		result.FuzzyGroups = displayFuzzy
	}
	if scanDirectories {
		result.DirectoryGroups = matchDirectories(entries, groups, aliases, ctx.Err)
		// A file inside a matching tree is already represented by the
		// directory group. Listing it again in a file group would make the
		// same bytes look like two independent duplicate sets and let a
		// delete action remove it twice.
		if len(result.DirectoryGroups) > 0 {
			result.Groups = excludeDirectoryMembers(result.Groups, result.DirectoryGroups)
			result.FuzzyGroups = excludeDirectoryMembers(result.FuzzyGroups, result.DirectoryGroups)
		}
	}
	reporter.update(func(progress *DuplicateProgress) {
		progress.Phase = DuplicateDone
		progress.Groups = len(result.Groups) + len(result.DirectoryGroups)
		progress.Errors = len(result.Errors)
	})
	reporter.force()

	if ruleErr != nil {
		return result, ruleErr
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
}

// uniqueCandidates removes hard-link aliases and sorts by relative path so the
// surviving path is deterministic. File identity is only queried inside size
// buckets with more than one file, which avoids opening unique-sized files on
// Windows.
func uniqueCandidates(
	ctx context.Context,
	candidates []duplicateCandidate,
	workers int,
	reporter *duplicateReporter,
) ([]duplicateCandidate, map[string]string, error) {
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].entry.RelPath < candidates[j].entry.RelPath
	})

	bySize := make(map[int64][]int)
	for index, candidate := range candidates {
		size := candidate.entry.Size
		bySize[size] = append(bySize[size], index)
	}
	buckets := make([][]int, 0, len(bySize))
	for _, indices := range bySize {
		buckets = append(buckets, indices)
	}

	keep := make([]bool, len(candidates))
	aliases := make(map[string]string)
	var aliasMu sync.Mutex
	parallelFor(ctx, workers, len(buckets), func(bucketIndex int) {
		indices := buckets[bucketIndex]
		if len(indices) == 1 {
			keep[indices[0]] = true
			reporter.processed(candidates[indices[0]].entry.Path, candidates[indices[0]].entry.Size)
			return
		}

		seen := make(map[string]string, len(indices))
		for _, index := range indices {
			if ctx.Err() != nil {
				return
			}
			entry := candidates[index].entry
			duplicate := false
			if key, ok := fileIdentity(entry.Path, entry.fileInfo); ok {
				if survivor, exists := seen[key]; exists {
					aliasMu.Lock()
					aliases[entry.Path] = survivor
					aliasMu.Unlock()
					duplicate = true
				} else {
					seen[key] = entry.Path
				}
			}
			if !duplicate {
				keep[index] = true
			}
			reporter.processed(entry.Path, entry.Size)
		}
	})

	unique := make([]duplicateCandidate, 0, len(candidates))
	for index, kept := range keep {
		if kept {
			unique = append(unique, candidates[index])
		}
	}
	return unique, aliases, ctx.Err()
}

// eligibleCount counts candidates at or above the file-reporting minimum.
func eligibleCount(candidates []duplicateCandidate, minSize int64) int {
	total := 0
	for _, candidate := range candidates {
		if candidate.entry.Size >= minSize {
			total++
		}
	}
	return total
}

// filterGroupsByMinSize drops files below minSize from display groups.
func filterGroupsByMinSize(groups []DuplicateGroup, minSize int64) []DuplicateGroup {
	out := make([]DuplicateGroup, 0, len(groups))
	for _, group := range groups {
		files := make([]DuplicateFile, 0, len(group.Files))
		for _, file := range group.Files {
			if file.Size >= minSize {
				files = append(files, file)
			}
		}
		if len(files) < 2 {
			continue
		}
		var total, largest int64
		for _, file := range files {
			total += file.Size
			if file.Size > largest {
				largest = file.Size
			}
		}
		group.Files = files
		group.Size = largest
		group.Wasted = total - largest
		out = append(out, group)
	}
	sortGroups(out)
	return out
}

func mediaBucketKey(name string, normalizer *MediaNormalizer, crossExtension bool) (string, bool) {
	normalized := normalizeMediaName(normalizer, name)
	if normalized.class == MediaNone || normalized.title == "" {
		return "", false
	}
	key := strconv.Itoa(int(normalized.class)) + "\x00" + normalized.title
	if !crossExtension {
		key += "\x00" + strings.ToLower(filepath.Ext(name))
	}
	return key, true
}

// buildMediaGroups splits media candidates into exact normalized-title buckets
// and, when threshold is greater than zero, fuzzy groups of similar titles.
// Exact groups keep every file; fuzzy grouping only considers files whose
// exact bucket has a single member.
func fuzzyMediaGroups(
	candidates []duplicateCandidate,
	indices []int,
	normalizer *MediaNormalizer,
	threshold float64,
) []DuplicateGroup {
	type cluster struct {
		class      MediaClass
		title      string
		similarity float64
		indices    []int
	}

	type item struct {
		index int
		title normalizedMediaTitle
	}

	items := make([]item, 0, len(indices))
	for _, index := range indices {
		items = append(items, item{
			index: index,
			title: normalizeMediaName(normalizer, candidates[index].entry.Name),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].title.class != items[j].title.class {
			return items[i].title.class < items[j].title.class
		}
		if items[i].title.title != items[j].title.title {
			return items[i].title.title < items[j].title.title
		}
		return items[i].index < items[j].index
	})

	clusters := make([]*cluster, 0)
	for _, item := range items {
		normalized := item.title
		placed := false
		for _, existing := range clusters {
			if existing.class != normalized.class {
				continue
			}
			score := MediaTitleSimilarity(existing.title, normalized.title)
			if score < threshold {
				continue
			}
			existing.indices = append(existing.indices, item.index)
			if score < existing.similarity {
				existing.similarity = score
			}
			placed = true
			break
		}
		if !placed {
			clusters = append(clusters, &cluster{
				class:      normalized.class,
				title:      normalized.title,
				similarity: 1,
				indices:    []int{item.index},
			})
		}
	}

	groups := make([]DuplicateGroup, 0, len(clusters))
	for _, existing := range clusters {
		if len(existing.indices) < 2 {
			continue
		}
		groups = append(groups, newMediaGroup(candidates, existing.indices, existing.similarity))
	}
	return groups
}

// newMediaGroup builds a group from mixed-size files. The largest file is
// treated as the copy to keep, so the wasted total is everything else.
func newMediaGroup(candidates []duplicateCandidate, indices []int, similarity float64) DuplicateGroup {
	files := make([]DuplicateFile, 0, len(indices))
	var (
		total int64
		max   int64
	)
	for _, index := range indices {
		entry := candidates[index].entry
		total += entry.Size
		if entry.Size > max {
			max = entry.Size
		}
		files = append(files, DuplicateFile{
			Path:    entry.Path,
			RelPath: entry.RelPath,
			Name:    entry.Name,
			Size:    entry.Size,
			ModTime: entry.ModTime,
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
	return DuplicateGroup{
		Size:       max,
		Files:      files,
		Wasted:     total - max,
		Similarity: similarity,
	}
}

func sortGroups(groups []DuplicateGroup) {
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Wasted != groups[j].Wasted {
			return groups[i].Wasted > groups[j].Wasted
		}
		if groups[i].Size != groups[j].Size {
			return groups[i].Size > groups[j].Size
		}
		return groups[i].Files[0].RelPath < groups[j].Files[0].RelPath
	})
}

func digestFor(path string, size int64, strategy DuplicateStrategy, sampleSize int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()

	hasher := sha256.New()
	switch strategy {
	case DuplicateByFullHash:
		if _, err := io.Copy(hasher, file); err != nil {
			return "", err
		}
	case DuplicateBySizeSamples:
		if size <= sampleSize*2 {
			if _, err := io.Copy(hasher, file); err != nil {
				return "", err
			}
			break
		}
		if _, err := io.CopyN(hasher, file, sampleSize); err != nil {
			return "", err
		}
		if _, err := file.Seek(size-sampleSize, io.SeekStart); err != nil {
			return "", err
		}
		if _, err := io.CopyN(hasher, file, sampleSize); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("strategy %q does not use digests", strategy)
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func sameContents(left, right string) (bool, error) {
	leftFile, err := os.Open(left)
	if err != nil {
		return false, err
	}
	defer func() { _ = leftFile.Close() }()

	rightFile, err := os.Open(right)
	if err != nil {
		return false, err
	}
	defer func() { _ = rightFile.Close() }()

	leftBuffer := make([]byte, compareChunkSize)
	rightBuffer := make([]byte, compareChunkSize)
	for {
		leftRead, leftErr := io.ReadFull(leftFile, leftBuffer)
		rightRead, rightErr := io.ReadFull(rightFile, rightBuffer)
		if leftRead != rightRead || !bytes.Equal(leftBuffer[:leftRead], rightBuffer[:rightRead]) {
			return false, nil
		}

		leftDone := leftErr == io.EOF || leftErr == io.ErrUnexpectedEOF
		rightDone := rightErr == io.EOF || rightErr == io.ErrUnexpectedEOF
		if leftDone || rightDone {
			return leftDone && rightDone, nil
		}
		if leftErr != nil {
			return false, leftErr
		}
		if rightErr != nil {
			return false, rightErr
		}
	}
}

func osCaseInsensitive() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

func parallelFor(ctx context.Context, workers, count int, work func(int)) {
	if count <= 0 {
		return
	}
	if workers < 1 {
		workers = 1
	}
	if workers > count {
		workers = count
	}

	var next atomic.Int64
	var wait sync.WaitGroup
	for i := 0; i < workers; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for {
				index := int(next.Add(1)) - 1
				if index >= count || ctx.Err() != nil {
					return
				}
				work(index)
			}
		}()
	}
	wait.Wait()
}

type duplicateReporter struct {
	fn func(DuplicateProgress)

	mu        sync.Mutex
	progress  DuplicateProgress
	lastEmit  time.Time
	lastCount int64
}

func (r *duplicateReporter) update(change func(*DuplicateProgress)) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.progress)
}

func (r *duplicateReporter) processed(path string, size int64) {
	if r == nil || r.fn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	r.progress.Processed++
	r.progress.ProcessedBytes += size
	r.progress.CurrentPath = path
	if r.progress.Processed-r.lastCount < progressEveryEntries &&
		time.Since(r.lastEmit) < progressEveryPeriod {
		return
	}
	r.lastCount = r.progress.Processed
	r.lastEmit = time.Now()
	r.fn(r.progress)
}

func (r *duplicateReporter) force() {
	if r == nil || r.fn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastCount = r.progress.Processed
	r.lastEmit = time.Now()
	r.fn(r.progress)
}
