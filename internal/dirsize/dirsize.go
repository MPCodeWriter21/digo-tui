// Package dirsize totals the regular files below a directory.
package dirsize

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrNotDirectory is returned when the root path is not a directory.
var ErrNotDirectory = errors.New("not a directory")

// Size returns the total size in bytes of the regular files below root.
// Symlinks are not followed. Unreadable children are skipped; the root error
// and a cancelled context are returned.
func Size(ctx context.Context, root string) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := os.Lstat(root)
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 0, ErrNotDirectory
	}

	var total int64
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		if info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}
