// Package explorer lists, sorts, and navigates one directory at a time for the
// Explorer screen.
package explorer

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

// SortField selects the explorer ordering key.
type SortField string

const (
	// SortName orders by name, ignoring case for the primary comparison.
	SortName SortField = "name"
	// SortSize orders files by size. Directories stay grouped first.
	SortSize SortField = "size"
	// SortModified orders by modification time.
	SortModified SortField = "modified"
)

// Valid reports whether f is a known sort field.
func (f SortField) Valid() bool {
	switch f {
	case SortName, SortSize, SortModified:
		return true
	default:
		return false
	}
}

// Next returns the next sort field in the name, size, modified cycle.
func (f SortField) Next() SortField {
	switch f {
	case SortSize:
		return SortModified
	case SortModified:
		return SortName
	default:
		return SortSize
	}
}

// Label returns the user-facing name of the sort field.
func (f SortField) Label() string {
	switch f {
	case SortSize:
		return "size"
	case SortModified:
		return "modified"
	default:
		return "name"
	}
}

// Entry is one child of a listed directory. Symlinks are not followed.
type Entry struct {
	Name      string
	Path      string
	IsDir     bool
	IsSymlink bool
	Broken    bool
	Kind      special.Kind
	Size      int64
	ModTime   time.Time
	Mode      fs.FileMode
}

// ReadDir lists dir without the . and .. entries. Hidden dot entries are
// omitted unless showHidden is true. A symlink is reported as a symlink even
// when its target is a directory.
func ReadDir(dir string, showHidden bool) ([]Entry, error) {
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		name := item.Name()
		info, err := item.Info()
		if err != nil {
			return nil, err
		}
		if !showHidden && isHidden(name, info) {
			continue
		}

		entry := Entry{
			Name:    name,
			Path:    filepath.Join(dir, name),
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Mode:    info.Mode(),
		}
		if info.Mode()&os.ModeSymlink != 0 {
			entry.IsSymlink = true
			entry.IsDir = false
			if _, err := os.Stat(entry.Path); err != nil {
				entry.Broken = true
			}
		} else if entry.IsDir {
			entry.Kind = special.Detect(entry.Path)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// Sort orders entries in place. Directories always stay ahead of files; the
// field and direction apply inside each group. Ties fall back to the name.
func Sort(entries []Entry, field SortField, descending bool) {
	SortBy(entries, field, descending, nil)
}

// SortBy orders entries in place like Sort, but resolves sizes with sizeOf so
// callers can sort directories by a computed size. A nil sizeOf uses Entry.Size.
func SortBy(entries []Entry, field SortField, descending bool, sizeOf func(Entry) int64) {
	if !field.Valid() {
		field = SortName
	}
	if sizeOf == nil {
		sizeOf = func(entry Entry) int64 { return entry.Size }
	}
	sort.SliceStable(entries, func(i, j int) bool {
		left, right := entries[i], entries[j]
		if left.IsDir != right.IsDir {
			return left.IsDir
		}

		comparison := compare(left, right, field, sizeOf)
		if descending {
			comparison = -comparison
		}
		if comparison != 0 {
			return comparison < 0
		}
		return strings.ToLower(left.Name) < strings.ToLower(right.Name)
	})
}

func compare(left, right Entry, field SortField, sizeOf func(Entry) int64) int {
	switch field {
	case SortSize:
		leftSize, rightSize := sizeOf(left), sizeOf(right)
		switch {
		case leftSize < rightSize:
			return -1
		case leftSize > rightSize:
			return 1
		}
	case SortModified:
		switch {
		case left.ModTime.Before(right.ModTime):
			return -1
		case left.ModTime.After(right.ModTime):
			return 1
		}
	default:
		leftName := strings.ToLower(left.Name)
		rightName := strings.ToLower(right.Name)
		switch {
		case leftName < rightName:
			return -1
		case leftName > rightName:
			return 1
		}
	}
	return 0
}

// Parent returns the parent directory and whether one exists.
func Parent(dir string) (string, bool) {
	parent := filepath.Dir(dir)
	if parent == dir {
		return dir, false
	}
	return parent, true
}

// TypeLabel returns a short type label for a listing row.
func TypeLabel(entry Entry) string {
	if entry.IsDir {
		return "dir"
	}
	if entry.IsSymlink {
		if entry.Broken {
			return "link!"
		}
		return "link"
	}
	extension := strings.TrimPrefix(filepath.Ext(entry.Name), ".")
	if extension == "" {
		return "file"
	}
	return strings.ToUpper(extension)
}
