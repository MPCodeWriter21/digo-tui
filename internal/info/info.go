// Package info collects file metadata and content probes for the info panel.
package info

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Field is one label and value pair shown in the info panel.
type Field struct {
	Label string
	Value string
}

// Metadata is the filesystem view of one entry.
type Metadata struct {
	Path       string
	Name       string
	Extension  string
	Size       int64
	Mode       fs.FileMode
	ModTime    time.Time
	AccessTime time.Time
	CreateTime time.Time

	AccessKnown   bool
	CreateKnown   bool
	ReadOnly      bool
	Owner         string
	Group         string
	Identity      string
	Links         uint64
	Symlink       bool
	SymlinkTarget string
	SymlinkBroken bool
}

// Content is the probed view of one file.
type Content struct {
	MIME    string
	Kind    string
	Fields  []Field
	Message string
}

// Collect reads metadata without following symlinks.
func Collect(path string) (Metadata, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Metadata{}, err
	}
	metadata := Metadata{
		Path:      path,
		Name:      filepath.Base(path),
		Extension: strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
		Size:      info.Size(),
		Mode:      info.Mode(),
		ModTime:   info.ModTime(),
		ReadOnly:  info.Mode().Perm()&0o222 == 0,
		Symlink:   info.Mode()&os.ModeSymlink != 0,
	}
	if metadata.Symlink {
		target, err := os.Readlink(path)
		if err == nil {
			metadata.SymlinkTarget = target
			if _, err := os.Stat(path); err != nil {
				metadata.SymlinkBroken = true
			}
		}
	}
	applyPlatformStat(&metadata)
	return metadata, nil
}

// Probe inspects the file content. It reads only the bytes it needs and never
// fails the whole panel: an unreadable file returns a message with the reason.
func Probe(path string) Content {
	file, err := os.Open(path)
	if err != nil {
		return Content{Message: "Cannot read the file: " + err.Error()}
	}
	defer func() { _ = file.Close() }()
	stat, err := file.Stat()
	if err != nil {
		return Content{Message: "Cannot stat the file: " + err.Error()}
	}
	if stat.IsDir() {
		return Content{MIME: "inode/directory", Kind: "Directory", Message: "Content probes apply to files."}
	}

	head := make([]byte, 64*1024)
	count, _ := io.ReadFull(file, head)
	head = head[:count]

	content := Content{}
	content.MIME = detectMIME(head, path)
	content.Kind, content.Fields = detectKind(file, head, path)
	return content
}

// SHA256 hashes a regular file. Large files emit one progress-neutral pass.
func SHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// FormatSize renders a byte count with binary units.
func FormatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	value := float64(bytes)
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	for _, name := range units {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, name)
		}
	}
	return fmt.Sprintf("%.1f EiB", value/unit)
}

// FormatDuration renders a media duration.
func FormatDuration(seconds float64) string {
	if seconds <= 0 {
		return ""
	}
	total := int(seconds + 0.5)
	hours := total / 3600
	minutes := (total % 3600) / 60
	secs := total % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	}
	return fmt.Sprintf("%d:%02d", minutes, secs)
}
