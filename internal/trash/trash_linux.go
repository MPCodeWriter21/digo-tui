//go:build linux

package trash

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// trashPath implements the freedesktop.org Trash specification: a per-user
// trash on the home volume and a .Trash-$uid directory on other volumes.
func trashPath(path string) error {
	filesDir, infoDir, err := trashDirectories(path)
	if err != nil {
		return err
	}

	for attempt := 0; attempt < 100; attempt++ {
		target, err := uniqueTarget(filesDir, filepath.Base(path), func(name string) bool {
			_, statErr := os.Lstat(filepath.Join(infoDir, name+".trashinfo"))
			return statErr == nil
		})
		if err != nil {
			return err
		}

		infoPath := filepath.Join(infoDir, filepath.Base(target)+".trashinfo")
		file, err := os.OpenFile(infoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("write trash info: %w", err)
		}

		content := trashInfoContent(path, time.Now())
		_, writeErr := file.Write(content)
		closeErr := file.Close()
		if writeErr != nil {
			_ = os.Remove(infoPath)
			return fmt.Errorf("write trash info: %w", writeErr)
		}
		if closeErr != nil {
			_ = os.Remove(infoPath)
			return fmt.Errorf("write trash info: %w", closeErr)
		}

		if err := moveAcross(path, target); err != nil {
			_ = os.Remove(infoPath)
			return err
		}
		return nil
	}
	return fmt.Errorf("no free trash name for %s", path)
}

func trashDirectories(path string) (string, string, error) {
	home, homeErr := os.UserHomeDir()
	fileDevice, fileErr := deviceOf(path)
	if homeErr == nil && fileErr == nil {
		if homeDevice, err := deviceOf(home); err == nil && homeDevice == fileDevice {
			return homeTrashDirectories()
		}
	}

	if root, err := mountRoot(path); err == nil {
		if filesDir, infoDir, err := volumeTrashDirectories(root); err == nil {
			return filesDir, infoDir, nil
		}
	}

	if homeErr != nil {
		return "", "", fmt.Errorf("resolve home directory: %w", homeErr)
	}
	return homeTrashDirectories()
}

func homeTrashDirectories() (string, string, error) {
	base := filepath.Join(xdgDataHome(), "Trash")
	return ensureTrashDirectories(base)
}

func volumeTrashDirectories(root string) (string, string, error) {
	uid := strconv.Itoa(os.Getuid())

	shared := filepath.Join(root, ".Trash")
	if info, err := os.Lstat(shared); err == nil && info.IsDir() && info.Mode()&os.ModeSticky != 0 && ownedByUserOrRoot(info) {
		if filesDir, infoDir, err := ensureTrashDirectories(filepath.Join(shared, uid)); err == nil {
			return filesDir, infoDir, nil
		}
	}

	return ensureTrashDirectories(filepath.Join(root, ".Trash-"+uid))
}

func ensureTrashDirectories(base string) (string, string, error) {
	filesDir := filepath.Join(base, "files")
	infoDir := filepath.Join(base, "info")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return "", "", err
	}
	return filesDir, infoDir, nil
}

func xdgDataHome() string {
	if value := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(value) {
		return value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	return filepath.Join(home, ".local", "share")
}

func ownedByUserOrRoot(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	return stat.Uid == 0 || int(stat.Uid) == os.Getuid()
}
