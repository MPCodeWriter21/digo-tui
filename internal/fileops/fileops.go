// Package fileops copies and moves files and directory trees.
package fileops

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Copy duplicates source at destination. Destination must not exist. Files
// keep their permission bits and modification time; symlinks are recreated.
func Copy(source, destination string) error {
	if inside(source, destination) {
		return fmt.Errorf("cannot copy %s inside itself", filepath.Base(source))
	}
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("%s already exists", filepath.Base(destination))
	}
	if err := copyPath(source, destination); err != nil {
		_ = os.RemoveAll(destination)
		return err
	}
	return nil
}

// Move renames source to destination and falls back to a verified copy and
// delete when the rename crosses filesystems. Destination must not exist.
func Move(source, destination string) error {
	if inside(source, destination) {
		return fmt.Errorf("cannot move %s inside itself", filepath.Base(source))
	}
	if _, err := os.Lstat(destination); err == nil {
		return fmt.Errorf("%s already exists", filepath.Base(destination))
	}
	if err := os.Rename(source, destination); err == nil {
		return nil
	}
	if err := Copy(source, destination); err != nil {
		return err
	}
	ok, err := SameTree(source, destination)
	if err != nil {
		_ = os.RemoveAll(destination)
		return err
	}
	if !ok {
		_ = os.RemoveAll(destination)
		return errors.New("copy verification failed")
	}
	return os.RemoveAll(source)
}

// Unique appends a counter to path until no file or directory uses the name.
func Unique(path string) string {
	if _, err := os.Lstat(path); err != nil {
		return path
	}
	extension := filepath.Ext(path)
	stem := strings.TrimSuffix(path, extension)
	for counter := 1; counter < 10_000; counter++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, counter, extension)
		if _, err := os.Lstat(candidate); err != nil {
			return candidate
		}
	}
	return path
}

// SameTree reports whether two trees hold the same files and byte counts.
func SameTree(left, right string) (bool, error) {
	leftFiles, leftBytes, err := treeSize(left)
	if err != nil {
		return false, err
	}
	rightFiles, rightBytes, err := treeSize(right)
	if err != nil {
		return false, err
	}
	return leftFiles == rightFiles && leftBytes == rightBytes, nil
}

// inside reports whether candidate is root or sits below it.
func inside(root, candidate string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(rootAbs, candidateAbs)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func copyPath(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	mode := info.Mode()
	switch {
	case mode&os.ModeSymlink != 0:
		target, err := os.Readlink(source)
		if err != nil {
			return err
		}
		return os.Symlink(target, destination)
	case mode.IsDir():
		if err := os.MkdirAll(destination, mode.Perm()); err != nil {
			return err
		}
		entries, err := os.ReadDir(source)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyPath(filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())); err != nil {
				return err
			}
		}
		return os.Chtimes(destination, info.ModTime(), info.ModTime())
	case mode.IsRegular():
		if err := copyFile(source, destination, mode.Perm()); err != nil {
			return err
		}
		return os.Chtimes(destination, info.ModTime(), info.ModTime())
	default:
		return fmt.Errorf("unsupported file type %s", mode.String())
	}
}

func copyFile(source, destination string, perm fs.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		_ = output.Close()
		return err
	}
	if err := output.Sync(); err != nil {
		_ = output.Close()
		return err
	}
	return output.Close()
}

func treeSize(root string) (files int64, bytes int64, err error) {
	info, err := os.Lstat(root)
	if err != nil {
		return 0, 0, err
	}
	if info.Mode().IsRegular() {
		return 1, info.Size(), nil
	}
	if !info.IsDir() {
		return 0, 0, nil
	}
	err = filepath.WalkDir(root, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().IsRegular() {
			files++
			bytes += info.Size()
		}
		return nil
	})
	return files, bytes, err
}
