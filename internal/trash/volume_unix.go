//go:build unix

package trash

import (
	"os"
	"path/filepath"
	"syscall"
)

// deviceOf returns the device identifier for path.
func deviceOf(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, &os.PathError{Op: "stat", Path: path, Err: syscall.EINVAL}
	}
	return uint64(stat.Dev), nil
}

// mountRoot returns the mount point that contains path.
func mountRoot(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	absolute = filepath.Clean(absolute)

	info, err := os.Lstat(absolute)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		absolute = filepath.Dir(absolute)
	}

	currentDevice, err := deviceOf(absolute)
	if err != nil {
		return "", err
	}
	current := absolute
	for {
		parent := filepath.Dir(current)
		if parent == current {
			return current, nil
		}
		parentDevice, err := deviceOf(parent)
		if err != nil {
			return "", err
		}
		if parentDevice != currentDevice {
			return current, nil
		}
		current = parent
	}
}
