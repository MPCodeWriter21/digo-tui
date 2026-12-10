// Package search finds files below a root by name or by name and content.
package search

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Mode selects what a search examines.
type Mode int

const (
	// ByName matches the query against every path below the root.
	ByName Mode = iota
	// ByContent also matches the query inside regular files.
	ByContent
)

// Label returns the user-facing name of the mode.
func (m Mode) Label() string {
	if m == ByContent {
		return "names and contents"
	}
	return "names"
}

// Options configure a search.
type Options struct {
	Root         string
	Query        string
	Mode         Mode
	MaxResults   int
	MaxFileBytes int64
}

// Match is one search hit. Content hits carry the first matching line.
type Match struct {
	Path  string
	IsDir bool
	Line  int
	Text  string
}

const (
	defaultMaxResults   = 500
	defaultMaxFileBytes = 2 << 20
	// binaryProbe is the prefix inspected for NUL bytes before a file is
	// treated as binary and skipped by content search.
	binaryProbe = 8000
)

var errLimitReached = errors.New("search result limit reached")

// Run walks root and returns matches. Hidden directories, node_modules, and
// symlinked directories are skipped. Unreadable children are ignored; a
// cancelled context is returned as an error.
func Run(ctx context.Context, options Options) ([]Match, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	query := strings.ToLower(options.Query)
	if query == "" {
		return nil, nil
	}
	root := filepath.Clean(options.Root)
	info, err := os.Lstat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("search root is not a directory")
	}

	maxResults := options.MaxResults
	if maxResults <= 0 {
		maxResults = defaultMaxResults
	}
	maxFileBytes := options.MaxFileBytes
	if maxFileBytes <= 0 {
		maxFileBytes = defaultMaxFileBytes
	}

	matches := make([]Match, 0, 32)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			return nil
		}
		if path == root {
			return nil
		}

		name := entry.Name()
		if entry.IsDir() {
			if shouldSkipDir(name) {
				return filepath.SkipDir
			}
			relative, relErr := filepath.Rel(root, path)
			if relErr == nil && strings.Contains(strings.ToLower(relative), query) {
				matches = append(matches, Match{Path: path, IsDir: true})
			}
			return checkLimit(matches, maxResults)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}

		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			relative = name
		}
		if strings.Contains(strings.ToLower(relative), query) {
			matches = append(matches, Match{Path: path})
			if err := checkLimit(matches, maxResults); err != nil {
				return err
			}
			return nil
		}
		if options.Mode != ByContent {
			return nil
		}

		match, ok := searchFile(path, query, maxFileBytes)
		if !ok {
			return nil
		}
		matches = append(matches, match)
		return checkLimit(matches, maxResults)
	})
	if errors.Is(err, errLimitReached) {
		return matches, nil
	}
	if err != nil {
		return nil, err
	}
	return matches, nil
}

func shouldSkipDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	return name == "node_modules"
}

func checkLimit(matches []Match, maxResults int) error {
	if len(matches) >= maxResults {
		return errLimitReached
	}
	return nil
}

// searchFile reports the first line that contains query. Binary files and
// files above the size limit are skipped.
func searchFile(path, query string, maxFileBytes int64) (Match, bool) {
	file, err := os.Open(path)
	if err != nil {
		return Match{}, false
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return Match{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Match{}, false
	}
	probe := data
	if len(probe) > binaryProbe {
		probe = probe[:binaryProbe]
	}
	if bytes.IndexByte(probe, 0) >= 0 {
		return Match{}, false
	}

	for index, line := range strings.Split(string(data), "\n") {
		if strings.Contains(strings.ToLower(line), query) {
			return Match{
				Path: path,
				Line: index + 1,
				Text: truncateSnippet(strings.TrimSpace(strings.TrimSuffix(line, "\r"))),
			}, true
		}
	}
	return Match{}, false
}

const snippetLimit = 180

func truncateSnippet(text string) string {
	runes := []rune(text)
	if len(runes) <= snippetLimit {
		return text
	}
	return string(runes[:snippetLimit]) + "…"
}
