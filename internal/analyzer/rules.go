package analyzer

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// ClauseType names one duplicate matching criterion. Clauses inside a rule
// group are AND-ed; rule groups are OR-ed.
type ClauseType string

const (
	// ClauseSize matches files with the same size.
	ClauseSize ClauseType = "size"
	// ClauseSizeSamples matches files with the same size and the same
	// SHA-256 of the first and last SampleSize bytes.
	ClauseSizeSamples ClauseType = "size-samples"
	// ClauseFullHash matches files with the same full SHA-256 hash.
	ClauseFullHash ClauseType = "full-hash"
	// ClauseFullBytes matches files with byte-identical contents.
	ClauseFullBytes ClauseType = "full-bytes"
	// ClauseName matches the same file name.
	ClauseName ClauseType = "name"
	// ClauseMediaName matches the same normalized media title.
	ClauseMediaName ClauseType = "media-name"
	// ClauseMediaNameFuzzy also clusters similar media titles.
	ClauseMediaNameFuzzy ClauseType = "media-name-fuzzy"
)

// Valid reports whether t is a known clause type.
func (t ClauseType) Valid() bool {
	switch t {
	case ClauseSize, ClauseSizeSamples, ClauseFullHash, ClauseFullBytes, ClauseName,
		ClauseMediaName, ClauseMediaNameFuzzy:
		return true
	default:
		return false
	}
}

// ParseClauseType converts a configuration value to a clause type.
func ParseClauseType(value string) (ClauseType, error) {
	kind := ClauseType(strings.ToLower(strings.TrimSpace(value)))
	if !kind.Valid() {
		return "", fmt.Errorf("unknown duplicate clause %q", value)
	}
	return kind, nil
}

// DuplicateClause is one criterion inside a rule group.
type DuplicateClause struct {
	Type ClauseType
	// SampleSize is used by ClauseSizeSamples. Zero uses the scan default.
	SampleSize int64
	// FuzzyThreshold is used by ClauseMediaNameFuzzy. Zero uses the scan
	// default.
	FuzzyThreshold float64
}

// DuplicateRuleGroup is a conjunction of clauses. A file pair must match every
// clause in the group.
type DuplicateRuleGroup struct {
	Clauses []DuplicateClause
}

// DuplicateRules is a disjunction of rule groups. Any group may match a pair.
type DuplicateRules struct {
	Groups []DuplicateRuleGroup
}

// Empty reports whether no rule group is defined.
func (r DuplicateRules) Empty() bool { return len(r.Groups) == 0 }

// Validate checks rule structure. Empty sets, empty groups, unknown clause
// types, duplicate clauses, and out-of-range parameters are rejected.
func (r DuplicateRules) Validate() error {
	if r.Empty() {
		return errors.New("duplicate rules must contain at least one group")
	}
	for groupIndex, group := range r.Groups {
		if len(group.Clauses) == 0 {
			return fmt.Errorf("duplicate rule group %d has no clauses", groupIndex+1)
		}
		seen := make(map[ClauseType]struct{}, len(group.Clauses))
		for clauseIndex, clause := range group.Clauses {
			if !clause.Type.Valid() {
				return fmt.Errorf("duplicate rule group %d clause %d has unknown type %q",
					groupIndex+1, clauseIndex+1, clause.Type)
			}
			if _, ok := seen[clause.Type]; ok {
				return fmt.Errorf("duplicate rule group %d repeats clause %q",
					groupIndex+1, clause.Type)
			}
			seen[clause.Type] = struct{}{}
			if clause.SampleSize < 0 {
				return fmt.Errorf("duplicate rule group %d clause %q sample size must be zero or greater",
					groupIndex+1, clause.Type)
			}
			if clause.FuzzyThreshold < 0 || clause.FuzzyThreshold > 1 {
				return fmt.Errorf("duplicate rule group %d clause %q fuzzy threshold must be between 0 and 1",
					groupIndex+1, clause.Type)
			}
		}
	}
	return nil
}

// String renders the rule set as a short human-readable expression.
func (r DuplicateRules) String() string {
	parts := make([]string, 0, len(r.Groups))
	for _, group := range r.Groups {
		clauses := make([]string, 0, len(group.Clauses))
		for _, clause := range group.Clauses {
			clauses = append(clauses, string(clause.Type))
		}
		if len(clauses) == 0 {
			continue
		}
		parts = append(parts, strings.Join(clauses, " AND "))
	}
	if len(parts) == 0 {
		return "no rules"
	}
	return strings.Join(parts, " OR ")
}

// LegacyDuplicateRules maps a single strategy to one rule group.
func LegacyDuplicateRules(
	strategy DuplicateStrategy,
	sampleSize int64,
	fuzzyThreshold float64,
) DuplicateRules {
	switch strategy {
	case DuplicateBySizeSamples:
		return DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{
				{Type: ClauseSize},
				{Type: ClauseSizeSamples, SampleSize: sampleSize},
			},
		}}}
	case DuplicateByFullHash:
		return DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{
				{Type: ClauseSize},
				{Type: ClauseFullHash},
			},
		}}}
	case DuplicateByFullBytes:
		return DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{
				{Type: ClauseSize},
				{Type: ClauseFullBytes},
			},
		}}}
	case DuplicateByName:
		return DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{
				{Type: ClauseSize},
				{Type: ClauseName},
			},
		}}}
	case DuplicateByMediaName:
		return DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{Type: ClauseMediaName}},
		}}}
	case DuplicateByMediaNameFuzzy:
		return DuplicateRules{Groups: []DuplicateRuleGroup{{
			Clauses: []DuplicateClause{{
				Type:           ClauseMediaNameFuzzy,
				FuzzyThreshold: fuzzyThreshold,
			}},
		}}}
	default:
		return DuplicateRules{}
	}
}

// clauseCost orders clauses from cheapest to most expensive. Media title
// normalization is cheap but must run before fuzzy clustering.
func clauseCost(clause DuplicateClause) int {
	switch clause.Type {
	case ClauseSize:
		return 0
	case ClauseName:
		return 1
	case ClauseMediaName:
		return 2
	case ClauseSizeSamples:
		return 3
	case ClauseFullHash:
		return 4
	case ClauseFullBytes:
		return 5
	case ClauseMediaNameFuzzy:
		return 6
	default:
		return 7
	}
}

func orderedClauses(clauses []DuplicateClause) []DuplicateClause {
	ordered := append([]DuplicateClause(nil), clauses...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return clauseCost(ordered[i]) < clauseCost(ordered[j])
	})
	return ordered
}

// duplicateClass is one group of candidate indices that still match.
type duplicateClass struct {
	indices    []int
	similarity float64
	fuzzy      bool
}

type digestCache struct {
	values []string
	done   []bool
	failed []bool
}

func newDigestCache(size int) *digestCache {
	return &digestCache{
		values: make([]string, size),
		done:   make([]bool, size),
		failed: make([]bool, size),
	}
}

// ruleEngine evaluates DNF rule sets against one candidate list. Digest caches
// are shared by every rule group, so a file is hashed at most once per sample
// size and once for the full hash.
type ruleEngine struct {
	ctx        context.Context
	candidates []duplicateCandidate
	workers    int
	reporter   *duplicateReporter
	options    DuplicateOptions

	sampleCaches map[int64]*digestCache
	hashCache    *digestCache

	normalizer  *MediaNormalizer
	indexByPath map[string]int

	errMu sync.Mutex
	errs  []PathError
}

func newRuleEngine(
	ctx context.Context,
	candidates []duplicateCandidate,
	workers int,
	reporter *duplicateReporter,
	options DuplicateOptions,
) *ruleEngine {
	engine := &ruleEngine{
		ctx:          ctx,
		candidates:   candidates,
		workers:      workers,
		reporter:     reporter,
		options:      options,
		sampleCaches: make(map[int64]*digestCache),
		hashCache:    newDigestCache(len(candidates)),
		indexByPath:  make(map[string]int, len(candidates)),
	}
	for index, candidate := range candidates {
		engine.indexByPath[candidate.entry.Path] = index
	}
	return engine
}

func (e *ruleEngine) mediaNormalizer() *MediaNormalizer {
	if e.normalizer == nil {
		e.normalizer = NewMediaNormalizer(e.options.MediaTokens)
	}
	return e.normalizer
}

func (e *ruleEngine) recordError(op, path string, err error) {
	e.errMu.Lock()
	e.errs = append(e.errs, PathError{Op: op, Path: path, Err: err})
	e.errMu.Unlock()
}

// run evaluates every rule group and merges overlapping results. Groups keep
// their exact or fuzzy origin so legacy media-fuzzy results stay separate.
func (e *ruleEngine) run(rules DuplicateRules) ([]DuplicateGroup, []DuplicateGroup, []PathError, error) {
	indices := make([]int, len(e.candidates))
	for index := range e.candidates {
		indices[index] = index
	}

	var exact, fuzzy []DuplicateGroup
	for _, group := range rules.Groups {
		if err := e.ctx.Err(); err != nil {
			return mergeDuplicateGroups(exact), mergeDuplicateGroups(fuzzy), e.errors(), err
		}
		classes := []duplicateClass{{indices: indices, similarity: 1}}
		for _, clause := range orderedClauses(group.Clauses) {
			classes = e.refine(classes, clause)
			if len(classes) == 0 {
				break
			}
		}
		for _, class := range classes {
			if len(class.indices) < 2 {
				continue
			}
			item := newMediaGroup(e.candidates, class.indices, class.similarity)
			if class.fuzzy {
				fuzzy = append(fuzzy, item)
			} else {
				exact = append(exact, item)
			}
		}
	}

	for _, candidate := range e.candidates {
		e.reporter.processed(candidate.entry.Path, candidate.entry.Size)
	}

	mergedExact := mergeDuplicateGroups(exact)
	mergedFuzzy := mergeDuplicateGroups(dropCoveredGroups(fuzzy, mergedExact))
	err := e.ctx.Err()
	return mergedExact, mergedFuzzy, e.errors(), err
}

func (e *ruleEngine) errors() []PathError {
	e.errMu.Lock()
	defer e.errMu.Unlock()
	return append([]PathError(nil), e.errs...)
}

// refine applies one clause to every surviving class.
func (e *ruleEngine) refine(classes []duplicateClass, clause DuplicateClause) []duplicateClass {
	switch clause.Type {
	case ClauseSize:
		return e.refineByKey(classes, func(index int) (string, bool) {
			return strconv.FormatInt(e.candidates[index].entry.Size, 10), true
		})
	case ClauseName:
		return e.refineByKey(classes, func(index int) (string, bool) {
			name := e.candidates[index].entry.Name
			if osCaseInsensitive() {
				name = strings.ToLower(name)
			}
			return name, true
		})
	case ClauseMediaName:
		normalizer := e.mediaNormalizer()
		return e.refineByKey(classes, func(index int) (string, bool) {
			return mediaBucketKey(e.candidates[index].entry.Name, normalizer, !e.options.MediaRequireSameExtension)
		})
	case ClauseSizeSamples:
		sampleSize := clause.SampleSize
		if sampleSize == 0 {
			sampleSize = e.options.SampleSize
		}
		if sampleSize == 0 {
			sampleSize = defaultDuplicateSampleSize
		}
		cache := e.sampleDigests(sampleSize)
		return e.refineByDigest(classes, cache, func(index int) (string, error) {
			return digestFor(e.candidates[index].entry.Path, e.candidates[index].entry.Size,
				DuplicateBySizeSamples, sampleSize)
		})
	case ClauseFullHash:
		return e.refineByDigest(classes, e.hashCache, func(index int) (string, error) {
			return digestFor(e.candidates[index].entry.Path, e.candidates[index].entry.Size,
				DuplicateByFullHash, 0)
		})
	case ClauseFullBytes:
		return e.refineByBytes(classes)
	case ClauseMediaNameFuzzy:
		return e.refineMediaFuzzy(classes, clause)
	default:
		return nil
	}
}

func (e *ruleEngine) sampleDigests(sampleSize int64) *digestCache {
	cache, ok := e.sampleCaches[sampleSize]
	if !ok {
		cache = newDigestCache(len(e.candidates))
		e.sampleCaches[sampleSize] = cache
	}
	return cache
}

func (e *ruleEngine) refineByKey(
	classes []duplicateClass,
	key func(int) (string, bool),
) []duplicateClass {
	out := make([]duplicateClass, 0, len(classes))
	for _, class := range classes {
		if len(class.indices) < 2 {
			continue
		}
		buckets := make(map[string][]int, len(class.indices))
		for _, index := range class.indices {
			value, ok := key(index)
			if !ok {
				continue
			}
			buckets[value] = append(buckets[value], index)
		}
		for _, indices := range buckets {
			if len(indices) < 2 {
				continue
			}
			out = append(out, duplicateClass{
				indices:    indices,
				similarity: class.similarity,
				fuzzy:      class.fuzzy,
			})
		}
	}
	return out
}

func (e *ruleEngine) refineByDigest(
	classes []duplicateClass,
	cache *digestCache,
	compute func(int) (string, error),
) []duplicateClass {
	pending := make([]int, 0)
	for _, class := range classes {
		if len(class.indices) < 2 {
			continue
		}
		for _, index := range class.indices {
			if !cache.done[index] && !cache.failed[index] {
				pending = append(pending, index)
			}
		}
	}
	parallelFor(e.ctx, e.workers, len(pending), func(position int) {
		index := pending[position]
		value, err := compute(index)
		if err != nil {
			cache.failed[index] = true
			e.recordError("hash", e.candidates[index].entry.Path, err)
			return
		}
		cache.values[index] = value
		cache.done[index] = true
	})

	return e.refineByCachedKey(classes, func(index int) (string, bool) {
		if !cache.done[index] {
			return "", false
		}
		return strconv.FormatInt(e.candidates[index].entry.Size, 10) + ":" + cache.values[index], true
	})
}

func (e *ruleEngine) refineByCachedKey(
	classes []duplicateClass,
	key func(int) (string, bool),
) []duplicateClass {
	return e.refineByKey(classes, key)
}

// refineByBytes splits each class by size, then by byte comparison.
func (e *ruleEngine) refineByBytes(classes []duplicateClass) []duplicateClass {
	out := make([]duplicateClass, 0, len(classes))
	for _, class := range classes {
		if len(class.indices) < 2 {
			continue
		}
		bySize := make(map[int64][]int, len(class.indices))
		for _, index := range class.indices {
			size := e.candidates[index].entry.Size
			bySize[size] = append(bySize[size], index)
		}
		for _, indices := range bySize {
			if len(indices) < 2 {
				continue
			}
			contentClasses := make([][]int, 0)
			for _, index := range indices {
				if e.ctx.Err() != nil {
					return out
				}
				placed := false
				for classIndex := range contentClasses {
					representative := contentClasses[classIndex][0]
					same, err := sameContents(
						e.candidates[representative].entry.Path,
						e.candidates[index].entry.Path,
					)
					if err != nil {
						e.recordError("compare", e.candidates[index].entry.Path, err)
						placed = true
						break
					}
					if same {
						contentClasses[classIndex] = append(contentClasses[classIndex], index)
						placed = true
						break
					}
				}
				if !placed {
					contentClasses = append(contentClasses, []int{index})
				}
			}
			for _, contentClass := range contentClasses {
				if len(contentClass) < 2 {
					continue
				}
				out = append(out, duplicateClass{
					indices:    contentClass,
					similarity: class.similarity,
					fuzzy:      class.fuzzy,
				})
			}
		}
	}
	return out
}

// refineMediaFuzzy keeps exact-title classes and clusters the remaining media
// files by title similarity. Only files outside an exact multi-file bucket are
// considered for a fuzzy match.
func (e *ruleEngine) refineMediaFuzzy(classes []duplicateClass, clause DuplicateClause) []duplicateClass {
	threshold := clause.FuzzyThreshold
	if threshold == 0 && e.options.Strategy == DuplicateByMediaNameFuzzy {
		threshold = e.options.FuzzyThreshold
	}
	if threshold == 0 {
		threshold = DefaultFuzzyThreshold
	}
	normalizer := e.mediaNormalizer()
	out := make([]duplicateClass, 0, len(classes))
	for _, class := range classes {
		if len(class.indices) < 2 {
			continue
		}
		buckets := make(map[string][]int, len(class.indices))
		for _, index := range class.indices {
			key, ok := mediaBucketKey(e.candidates[index].entry.Name, normalizer,
				!e.options.MediaRequireSameExtension)
			if !ok {
				continue
			}
			buckets[key] = append(buckets[key], index)
		}
		inExact := make(map[int]struct{}, len(class.indices))
		for _, indices := range buckets {
			if len(indices) < 2 {
				continue
			}
			for _, index := range indices {
				inExact[index] = struct{}{}
			}
			out = append(out, duplicateClass{
				indices:    indices,
				similarity: 1,
				fuzzy:      class.fuzzy,
			})
		}
		leftovers := make([]int, 0, len(class.indices))
		for _, index := range class.indices {
			if _, ok := inExact[index]; ok {
				continue
			}
			normalized := normalizeMediaName(normalizer, e.candidates[index].entry.Name)
			if normalized.class == MediaNone || len([]rune(normalized.title)) < 3 {
				continue
			}
			leftovers = append(leftovers, index)
		}
		for _, group := range fuzzyMediaGroups(e.candidates, leftovers, normalizer, threshold) {
			indices := make([]int, 0, len(group.Files))
			for _, file := range group.Files {
				if index, ok := e.indexByPath[file.Path]; ok {
					indices = append(indices, index)
				}
			}
			if len(indices) < 2 {
				continue
			}
			out = append(out, duplicateClass{
				indices:    indices,
				similarity: group.Similarity,
				fuzzy:      true,
			})
		}
	}
	return out
}

// mergeDuplicateGroups unions groups that share a file and rebuilds one group
// per connected component. A single rule group is unchanged by this pass.
func mergeDuplicateGroups(groups []DuplicateGroup) []DuplicateGroup {
	if len(groups) == 0 {
		return nil
	}
	parents := make(map[string]string)
	var find func(string) string
	find = func(path string) string {
		parent, ok := parents[path]
		if !ok || parent == path {
			parents[path] = path
			return path
		}
		root := find(parent)
		parents[path] = root
		return root
	}
	union := func(left, right string) {
		leftRoot := find(left)
		rightRoot := find(right)
		if leftRoot != rightRoot {
			parents[rightRoot] = leftRoot
		}
	}

	files := make(map[string]DuplicateFile)
	similarity := make(map[string]float64)
	order := make([]string, 0)
	for _, group := range groups {
		if len(group.Files) == 0 {
			continue
		}
		for index, file := range group.Files {
			files[file.Path] = file
			if _, ok := parents[file.Path]; !ok {
				order = append(order, file.Path)
			}
			if index > 0 {
				union(group.Files[0].Path, file.Path)
			}
		}
		root := find(group.Files[0].Path)
		score := group.Similarity
		if score <= 0 {
			score = 1
		}
		if current, ok := similarity[root]; !ok || score < current {
			similarity[root] = score
		}
	}

	components := make(map[string][]DuplicateFile)
	componentOrder := make([]string, 0)
	for _, path := range order {
		root := find(path)
		if _, ok := components[root]; !ok {
			componentOrder = append(componentOrder, root)
		}
		components[root] = append(components[root], files[path])
	}

	merged := make([]DuplicateGroup, 0, len(componentOrder))
	for _, root := range componentOrder {
		component := components[root]
		if len(component) < 2 {
			continue
		}
		sort.Slice(component, func(i, j int) bool { return component[i].RelPath < component[j].RelPath })
		var total, largest int64
		for _, file := range component {
			total += file.Size
			if file.Size > largest {
				largest = file.Size
			}
		}
		score, ok := similarity[root]
		if !ok {
			score = 1
		}
		merged = append(merged, DuplicateGroup{
			Size:       largest,
			Files:      component,
			Wasted:     total - largest,
			Similarity: score,
		})
	}
	sortGroups(merged)
	return merged
}

// dropCoveredGroups removes fuzzy groups whose files already appear in an
// exact group.
func dropCoveredGroups(groups, exact []DuplicateGroup) []DuplicateGroup {
	if len(groups) == 0 || len(exact) == 0 {
		return groups
	}
	covered := make(map[string]struct{})
	for _, group := range exact {
		for _, file := range group.Files {
			covered[file.Path] = struct{}{}
		}
	}
	out := make([]DuplicateGroup, 0, len(groups))
	for _, group := range groups {
		kept := group.Files[:0]
		for _, file := range group.Files {
			if _, ok := covered[file.Path]; ok {
				continue
			}
			kept = append(kept, file)
		}
		if len(kept) < 2 {
			continue
		}
		var total, largest int64
		for _, file := range kept {
			total += file.Size
			if file.Size > largest {
				largest = file.Size
			}
		}
		group.Files = kept
		group.Size = largest
		group.Wasted = total - largest
		out = append(out, group)
	}
	sortGroups(out)
	return out
}
