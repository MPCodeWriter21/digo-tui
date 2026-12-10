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

	defaultDuplicateSampleSize = 4 * 1024
	compareChunkSize           = 64 * 1024
)

// Valid reports whether s is a known duplicate strategy.
func (s DuplicateStrategy) Valid() bool {
	switch s {
	case DuplicateBySizeSamples, DuplicateByFullHash, DuplicateByFullBytes, DuplicateByName:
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
	Root       string
	Strategy   DuplicateStrategy
	SampleSize int64
	MinSize    int64
	MaxDepth   int
	Workers    int
	Filters    filters.Set
	Progress   func(DuplicateProgress)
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
// sample hash depending on the strategy.
type DuplicateGroup struct {
	Size   int64
	Files  []DuplicateFile
	Wasted int64
}

// DuplicateResult summarises a scan. Files counts regular files at or above
// MinSize; smaller files never leave the walker. Candidates counts those files
// after hard-link aliases are removed. Bytes is the total size of the
// candidates.
type DuplicateResult struct {
	Groups     []DuplicateGroup
	Files      int64
	Candidates int64
	Bytes      int64
	Errors     []PathError
}

// Wasted returns the total wasted space across every group.
func (r DuplicateResult) Wasted() int64 {
	var total int64
	for _, group := range r.Groups {
		total += group.Wasted
	}
	return total
}

type duplicateCandidate struct {
	entry Entry
}

// FindDuplicates scans opts.Root for duplicate files. Symlinks are recorded by
// the walker but never considered, and hard-link aliases count once. A
// cancelled scan returns the partial result and the context error.
func FindDuplicates(ctx context.Context, opts DuplicateOptions) (DuplicateResult, error) {
	var result DuplicateResult

	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if !opts.Strategy.Valid() {
		return result, fmt.Errorf("unknown duplicate strategy %q", opts.Strategy)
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

	sampleSize := opts.SampleSize
	if sampleSize == 0 {
		sampleSize = defaultDuplicateSampleSize
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > maxWorkers {
		workers = maxWorkers
	}

	var candidates []duplicateCandidate
	var files int64

	walkResult, walkErr := Walk(ctx, Options{
		Root:              opts.Root,
		Workers:           opts.Workers,
		MaxDepth:          opts.MaxDepth,
		MinFileSize:       opts.MinSize,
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
			if !entry.IsFile() {
				return nil
			}
			files++
			if entry.Size < opts.MinSize {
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

	candidates, prepareErr := uniqueCandidates(ctx, candidates, workers, reporter)
	result.Candidates = int64(len(candidates))
	for _, candidate := range candidates {
		result.Bytes += candidate.entry.Size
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

	var (
		buckets   map[string][]int
		probeErrs []PathError
		probeErr  error
	)
	switch opts.Strategy {
	case DuplicateByName:
		buckets = bucketByName(candidates)
	case DuplicateByFullBytes:
		buckets, probeErrs, probeErr = bucketByBytes(ctx, candidates, workers, reporter)
	default:
		buckets, probeErrs, probeErr = bucketByDigest(ctx, candidates, opts.Strategy, sampleSize, workers, reporter)
	}

	result.Errors = append(result.Errors, probeErrs...)
	result.Groups = buildDuplicateGroups(candidates, buckets)
	reporter.update(func(progress *DuplicateProgress) {
		progress.Phase = DuplicateDone
		progress.Groups = len(result.Groups)
		progress.Errors = len(result.Errors)
	})
	reporter.force()

	if probeErr != nil {
		return result, probeErr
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
) ([]duplicateCandidate, error) {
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
	parallelFor(ctx, workers, len(buckets), func(bucketIndex int) {
		indices := buckets[bucketIndex]
		if len(indices) == 1 {
			keep[indices[0]] = true
			reporter.processed(candidates[indices[0]].entry.Path, candidates[indices[0]].entry.Size)
			return
		}

		seen := make(map[string]struct{}, len(indices))
		for _, index := range indices {
			if ctx.Err() != nil {
				return
			}
			entry := candidates[index].entry
			duplicate := false
			if key, ok := fileIdentity(entry.Path, entry.fileInfo); ok {
				if _, exists := seen[key]; exists {
					duplicate = true
				} else {
					seen[key] = struct{}{}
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
	return unique, ctx.Err()
}

func bucketByName(candidates []duplicateCandidate) map[string][]int {
	buckets := make(map[string][]int)
	for index, candidate := range candidates {
		name := candidate.entry.Name
		if osCaseInsensitive() {
			name = strings.ToLower(name)
		}
		key := name + "\x00" + strconv.FormatInt(candidate.entry.Size, 10)
		buckets[key] = append(buckets[key], index)
	}
	return buckets
}

func bucketByDigest(
	ctx context.Context,
	candidates []duplicateCandidate,
	strategy DuplicateStrategy,
	sampleSize int64,
	workers int,
	reporter *duplicateReporter,
) (map[string][]int, []PathError, error) {
	digests := make([]string, len(candidates))

	var (
		errMu sync.Mutex
		errs  []PathError
	)

	parallelFor(ctx, workers, len(candidates), func(index int) {
		entry := candidates[index].entry
		digest, err := digestFor(entry.Path, entry.Size, strategy, sampleSize)
		if err != nil {
			errMu.Lock()
			errs = append(errs, PathError{Op: "hash", Path: entry.Path, Err: err})
			errMu.Unlock()
		} else {
			digests[index] = digest
		}
		reporter.processed(entry.Path, entry.Size)
	})

	buckets := make(map[string][]int)
	for index, digest := range digests {
		if digest == "" {
			continue
		}
		key := strconv.FormatInt(candidates[index].entry.Size, 10) + ":" + digest
		buckets[key] = append(buckets[key], index)
	}
	return buckets, errs, ctx.Err()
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

func bucketByBytes(
	ctx context.Context,
	candidates []duplicateCandidate,
	workers int,
	reporter *duplicateReporter,
) (map[string][]int, []PathError, error) {
	sizeGroups := make(map[int64][]int)
	for index, candidate := range candidates {
		sizeGroups[candidate.entry.Size] = append(sizeGroups[candidate.entry.Size], index)
	}

	sizes := make([]int64, 0, len(sizeGroups))
	for size := range sizeGroups {
		sizes = append(sizes, size)
	}
	sort.Slice(sizes, func(i, j int) bool { return sizes[i] < sizes[j] })

	var (
		mu      sync.Mutex
		buckets = make(map[string][]int)
		errs    []PathError
	)

	parallelFor(ctx, workers, len(sizes), func(groupIndex int) {
		size := sizes[groupIndex]
		indices := sizeGroups[size]

		var (
			classes  [][]int
			classErr []PathError
		)
		for _, index := range indices {
			if ctx.Err() != nil {
				break
			}
			placed := false
			for classIndex := range classes {
				representative := classes[classIndex][0]
				same, err := sameContents(candidates[representative].entry.Path, candidates[index].entry.Path)
				if err != nil {
					classErr = append(classErr, PathError{Op: "compare", Path: candidates[index].entry.Path, Err: err})
					placed = true
					break
				}
				if same {
					classes[classIndex] = append(classes[classIndex], index)
					placed = true
					break
				}
			}
			if !placed {
				classes = append(classes, []int{index})
			}
			reporter.processed(candidates[index].entry.Path, candidates[index].entry.Size)
		}

		mu.Lock()
		errs = append(errs, classErr...)
		for _, class := range classes {
			if len(class) < 2 {
				continue
			}
			buckets[strconv.FormatInt(size, 10)+":"+strconv.Itoa(class[0])] = class
		}
		mu.Unlock()
	})

	return buckets, errs, ctx.Err()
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

func buildDuplicateGroups(candidates []duplicateCandidate, buckets map[string][]int) []DuplicateGroup {
	groups := make([]DuplicateGroup, 0, len(buckets))
	for _, indices := range buckets {
		if len(indices) < 2 {
			continue
		}
		files := make([]DuplicateFile, 0, len(indices))
		var size int64
		for _, index := range indices {
			entry := candidates[index].entry
			size = entry.Size
			files = append(files, DuplicateFile{
				Path:    entry.Path,
				RelPath: entry.RelPath,
				Name:    entry.Name,
				Size:    entry.Size,
				ModTime: entry.ModTime,
			})
		}
		sort.Slice(files, func(i, j int) bool { return files[i].RelPath < files[j].RelPath })
		groups = append(groups, DuplicateGroup{
			Size:   size,
			Files:  files,
			Wasted: size * int64(len(files)-1),
		})
	}

	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Wasted != groups[j].Wasted {
			return groups[i].Wasted > groups[j].Wasted
		}
		if groups[i].Size != groups[j].Size {
			return groups[i].Size > groups[j].Size
		}
		return groups[i].Files[0].RelPath < groups[j].Files[0].RelPath
	})
	return groups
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
