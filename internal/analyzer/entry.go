// Package analyzer walks a directory tree concurrently and reports the files,
// directories, and symlinks it finds. Finders and statistics build on the
// shared Entry, filters, and progress types defined here.
package analyzer

import (
	"io/fs"
	"os"
	"time"
)

// Kind classifies a filesystem entry.
type Kind uint8

const (
	// KindOther is a device, socket, pipe, or other special entry.
	KindOther Kind = iota
	// KindFile is a regular file.
	KindFile
	// KindDirectory is a directory.
	KindDirectory
	// KindSymlink is a symbolic link that was not followed.
	KindSymlink
)

// String returns a readable kind name.
func (k Kind) String() string {
	switch k {
	case KindFile:
		return "file"
	case KindDirectory:
		return "directory"
	case KindSymlink:
		return "symlink"
	default:
		return "other"
	}
}

// Entry describes one filesystem entry below the walk root. The root itself is
// not emitted.
type Entry struct {
	Path       string
	RelPath    string
	Name       string
	Kind       Kind
	Size       int64
	Mode       fs.FileMode
	ModTime    time.Time
	LinkTarget string
	LinkBroken bool

	fileInfo fs.FileInfo
}

// IsDir reports whether the entry is a directory.
func (e Entry) IsDir() bool { return e.Kind == KindDirectory }

// IsFile reports whether the entry is a regular file.
func (e Entry) IsFile() bool { return e.Kind == KindFile }

// SameFile reports whether both entries reference the same underlying file,
// such as hard-link aliases. It requires Options.TrackFileIdentity; otherwise
// it returns false.
func (e Entry) SameFile(other Entry) bool {
	if e.fileInfo == nil || other.fileInfo == nil {
		return false
	}
	return os.SameFile(e.fileInfo, other.fileInfo)
}
