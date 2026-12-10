// Package trash moves files to the operating system trash or deletes them
// permanently. Trash is the default; permanent deletion is explicit and must be
// confirmed by the caller.
package trash

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Mode selects how items are removed.
type Mode int

const (
	// ModeTrash moves items to the operating system trash.
	ModeTrash Mode = iota
	// ModePermanent removes items immediately and cannot be undone.
	ModePermanent
)

// String returns a readable mode name.
func (m Mode) String() string {
	switch m {
	case ModeTrash:
		return "trash"
	case ModePermanent:
		return "permanent"
	default:
		return "unknown"
	}
}

// ErrUnsupported reports that the current platform has no trash backend.
var ErrUnsupported = errors.New("trash is not supported on this platform")

// ErrInvalidPath reports an empty, root, or otherwise unsafe target.
var ErrInvalidPath = errors.New("invalid delete target")

// Failure describes one item that could not be removed.
type Failure struct {
	Path string
	Err  error
}

// Error implements error.
func (f Failure) Error() string {
	return fmt.Sprintf("%s: %v", f.Path, f.Err)
}

// Unwrap returns the underlying error.
func (f Failure) Unwrap() error { return f.Err }

// Result reports the outcome of a batch. Failures do not stop the batch.
type Result struct {
	Mode      Mode
	Succeeded []string
	Failed    []Failure
}

// AllSucceeded reports whether every requested item was removed.
func (r Result) AllSucceeded() bool { return len(r.Failed) == 0 }

// Delete removes every path using mode. Paths are cleaned, de-duplicated, and
// checked against filesystem roots. A failure is recorded per item and the
// remaining items are still processed. Cancellation returns the partial result
// and the context error.
func Delete(ctx context.Context, paths []string, mode Mode) (Result, error) {
	result := Result{Mode: mode}
	if mode != ModeTrash && mode != ModePermanent {
		return result, fmt.Errorf("unknown delete mode %d", mode)
	}
	if ctx == nil {
		ctx = context.Background()
	}

	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		path := strings.TrimSpace(raw)
		if path == "" {
			result.Failed = append(result.Failed, Failure{Path: raw, Err: ErrInvalidPath})
			continue
		}
		absolute, err := filepath.Abs(path)
		if err != nil {
			result.Failed = append(result.Failed, Failure{Path: path, Err: err})
			continue
		}
		absolute = filepath.Clean(absolute)

		if _, ok := seen[absolute]; ok {
			continue
		}
		seen[absolute] = struct{}{}

		if err := validateTarget(absolute); err != nil {
			result.Failed = append(result.Failed, Failure{Path: absolute, Err: err})
			continue
		}
		if _, err := os.Lstat(absolute); err != nil {
			result.Failed = append(result.Failed, Failure{Path: absolute, Err: err})
			continue
		}

		if mode == ModePermanent {
			err = os.RemoveAll(absolute)
		} else {
			err = trashPath(absolute)
		}
		if err != nil {
			result.Failed = append(result.Failed, Failure{Path: absolute, Err: err})
			continue
		}
		result.Succeeded = append(result.Succeeded, absolute)
	}

	return result, nil
}

func validateTarget(path string) error {
	if path == "" {
		return ErrInvalidPath
	}
	volume := filepath.VolumeName(path)
	root := volume + string(filepath.Separator)
	if path == root || filepath.Dir(path) == path {
		return fmt.Errorf("%w: refusing to delete filesystem root %s", ErrInvalidPath, path)
	}
	return nil
}

// moveAcross renames src to dst. When a rename crosses filesystems it copies,
// verifies the copy, and only then removes the original.
func moveAcross(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if !isCrossDevice(err) {
		return err
	}

	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("copy to trash: %w", err)
	}
	if err := verifyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("verify trash copy: %w", err)
	}
	if err := os.RemoveAll(src); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("remove original: %w", err)
	}
	return nil
}

func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}

	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case info.IsDir():
		if err := os.MkdirAll(dst, info.Mode().Perm()|0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyTree(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	case info.Mode().IsRegular():
		return copyFile(src, dst, info)
	default:
		return fmt.Errorf("unsupported file type %s", info.Mode().Type())
	}
}

func copyFile(src, dst string, info fs.FileInfo) error {
	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	target, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(target, source)
	closeErr := target.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(dst, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chtimes(dst, time.Now(), info.ModTime())
}

func verifyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		other := filepath.Join(dst, relative)

		sourceInfo, err := entry.Info()
		if err != nil {
			return err
		}
		targetInfo, err := os.Lstat(other)
		if err != nil {
			return fmt.Errorf("missing copy of %s: %w", relative, err)
		}

		if sourceInfo.Mode().Type() != targetInfo.Mode().Type() {
			return fmt.Errorf("type mismatch for %s", relative)
		}
		if sourceInfo.Mode()&fs.ModeSymlink != 0 {
			sourceTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			targetTarget, err := os.Readlink(other)
			if err != nil {
				return err
			}
			if sourceTarget != targetTarget {
				return fmt.Errorf("symlink target mismatch for %s", relative)
			}
			return nil
		}
		if sourceInfo.IsDir() {
			return nil
		}
		if sourceInfo.Size() != targetInfo.Size() {
			return fmt.Errorf("size mismatch for %s", relative)
		}
		same, err := sameContents(path, other)
		if err != nil {
			return err
		}
		if !same {
			return fmt.Errorf("content mismatch for %s", relative)
		}
		return nil
	})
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

	leftBuffer := make([]byte, 64*1024)
	rightBuffer := make([]byte, 64*1024)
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

// uniqueTarget returns the first free name in dir. taken may reject extra
// names, such as a matching trash-info file.
func uniqueTarget(dir, base string, taken func(string) bool) (string, error) {
	for attempt := 0; attempt < 10000; attempt++ {
		name := base
		if attempt > 0 {
			name = base + "." + strconv.Itoa(attempt)
		}
		if taken != nil && taken(name) {
			continue
		}
		target := filepath.Join(dir, name)
		_, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			return target, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no free trash name for %s", base)
}

// escapeTrashPath percent-encodes a path for a .trashinfo Path field while
// keeping slashes as separators.
func escapeTrashPath(path string) string {
	return (&url.URL{Path: path}).EscapedPath()
}

// trashInfoContent builds a freedesktop.org .trashinfo document.
func trashInfoContent(path string, deletedAt time.Time) []byte {
	var builder strings.Builder
	builder.WriteString("[Trash Info]\n")
	builder.WriteString("Path=")
	builder.WriteString(escapeTrashPath(path))
	builder.WriteString("\nDeletionDate=")
	builder.WriteString(deletedAt.Format("2006-01-02T15:04:05"))
	builder.WriteString("\n")
	return []byte(builder.String())
}
