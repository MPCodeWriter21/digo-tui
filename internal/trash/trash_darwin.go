//go:build darwin

package trash

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// trashPath moves a file to the Finder trash. Home-volume files go to
// ~/.Trash; files on other volumes prefer the volume's .Trashes directory and
// fall back to the home trash with a verified copy.
func trashPath(path string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}

	directories := make([]string, 0, 2)
	fileDevice, fileErr := deviceOf(path)
	homeDevice, homeErr := deviceOf(home)
	if fileErr == nil && homeErr == nil && fileDevice == homeDevice {
		directories = append(directories, filepath.Join(home, ".Trash"))
	} else {
		if root, err := mountRoot(path); err == nil {
			directories = append(directories, filepath.Join(root, ".Trashes", strconv.Itoa(os.Getuid())))
		}
		directories = append(directories, filepath.Join(home, ".Trash"))
	}

	var lastErr error
	for _, directory := range directories {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			lastErr = err
			continue
		}
		target, err := uniqueTarget(directory, filepath.Base(path), nil)
		if err != nil {
			lastErr = err
			continue
		}
		if err := moveAcross(path, target); err != nil {
			lastErr = err
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = os.ErrPermission
	}
	return fmt.Errorf("move to Finder trash: %w", lastErr)
}
