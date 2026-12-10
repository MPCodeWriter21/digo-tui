// Package platform contains OS-specific path and directory helpers.
package platform

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandPath expands a leading ~ and returns a clean absolute path. An empty
// path resolves to the current directory.
func ExpandPath(path string) (string, error) {
	if path == "" {
		path = "."
	}

	expanded, err := expandHome(path)
	if err != nil {
		return "", err
	}

	absolute, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}

func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") && !strings.HasPrefix(path, `~\`) {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}

// UserConfigDir returns the OS user-config directory for app.
func UserConfigDir(app string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, app), nil
}
