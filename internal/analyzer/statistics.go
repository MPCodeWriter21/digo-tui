package analyzer

import (
	"context"
	"math"
	"path"
	"sort"
	"strings"
)

// TypeStat is the share of one file extension.
type TypeStat struct {
	// Extension is the lower-case extension without the dot, or "(none)".
	Extension    string
	Count        int64
	Bytes        int64
	CountPercent float64
	SizePercent  float64
}

// TypeStatistics summarises a file-type scan.
type TypeStatistics struct {
	Types      []TypeStat
	TotalFiles int64
	TotalBytes int64
	Errors     []PathError
}

// ExtensionNone labels files without an extension.
const ExtensionNone = "(none)"

// AnalyzeTypes walks a tree and groups regular files by extension, counting
// files and bytes per type. Filters and depth limits come from Options.
// Types sort by size, then count, then extension.
func AnalyzeTypes(ctx context.Context, opts Options) (TypeStatistics, error) {
	var stats TypeStatistics

	counts := make(map[string]*TypeStat)
	previousVisit := opts.Visit
	opts.Visit = func(entry Entry) error {
		if entry.IsFile() {
			label := TypeLabel(entry.Name)
			stat, ok := counts[label]
			if !ok {
				stat = &TypeStat{Extension: label}
				counts[label] = stat
			}
			stat.Count++
			stat.Bytes += entry.Size
		}
		if previousVisit != nil {
			return previousVisit(entry)
		}
		return nil
	}

	walkResult, err := Walk(ctx, opts)
	stats.Errors = walkResult.Errors
	stats.TotalFiles = walkResult.Files
	stats.TotalBytes = walkResult.Bytes
	stats.Types = make([]TypeStat, 0, len(counts))
	for _, stat := range counts {
		stat.CountPercent = percentOf(stat.Count, stats.TotalFiles)
		stat.SizePercent = percentOf(stat.Bytes, stats.TotalBytes)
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

// TypeLabel returns the lower-case extension of a file name without the dot.
// Dotfiles without another dot have no extension.
func TypeLabel(name string) string {
	extension := strings.ToLower(path.Ext(name))
	if extension == "" || extension == "." {
		return ExtensionNone
	}
	if strings.HasPrefix(name, ".") && strings.Count(name, ".") == 1 {
		return ExtensionNone
	}
	return strings.TrimPrefix(extension, ".")
}

// percentOf returns one part of total as a percentage with one decimal place.
func percentOf(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round(float64(part)*1000/float64(total)) / 10
}
