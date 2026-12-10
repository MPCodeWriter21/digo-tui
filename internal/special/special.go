// Package special recognizes well-known directory roles from names and marker
// files. Detection reads at most one level below the candidate directory and
// bounds every file read, so a listing stays fast on large trees.
package special

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// Kind is a recognized directory role. The zero value means no role.
type Kind string

const (
	// None means no recognized role.
	None Kind = ""
	// Git is a git repository or the .git directory itself.
	Git Kind = "git"
	// PythonVenv is a virtual environment with a pyvenv.cfg marker.
	PythonVenv Kind = "venv"
	// NodeProject is a directory with a package.json manifest.
	NodeProject Kind = "node"
	// NodeModules is a node_modules dependency directory.
	NodeModules Kind = "node-modules"
	// GoModule is a directory with a go.mod manifest.
	GoModule Kind = "go"
	// RustProject is a directory with a Cargo.toml manifest.
	RustProject Kind = "rust"
	// VSCode is a VS Code workspace or user configuration directory.
	VSCode Kind = "vscode"
	// ChromeProfile is a Chrome or Chromium user profile.
	ChromeProfile Kind = "chrome"
	// FirefoxProfile is a Firefox profile.
	FirefoxProfile Kind = "firefox"
	// IPythonProfile is an IPython configuration directory.
	IPythonProfile Kind = "ipython"
	// CargoTarget is a Cargo build output directory.
	CargoTarget Kind = "cargo-target"
	// Cache is a directory marked by a CACHEDIR.TAG file.
	Cache Kind = "cache"
)

// Label returns the short user-facing name of the kind.
func (k Kind) Label() string {
	switch k {
	case Git:
		return "git"
	case PythonVenv:
		return "venv"
	case NodeProject:
		return "node"
	case NodeModules:
		return "modules"
	case GoModule:
		return "go"
	case RustProject:
		return "rust"
	case VSCode:
		return "vscode"
	case ChromeProfile:
		return "chrome"
	case FirefoxProfile:
		return "firefox"
	case IPythonProfile:
		return "ipython"
	case CargoTarget:
		return "cargo target"
	case Cache:
		return "cache"
	default:
		return ""
	}
}

// Detect returns the role of dir. It returns None for files, missing paths,
// and directories without recognizable names or markers.
func Detect(dir string) Kind {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return None
	}

	name := filepath.Base(dir)
	switch name {
	case "node_modules":
		return NodeModules
	case ".git":
		if isGitDirectory(dir) {
			return Git
		}
		return None
	case ".vscode":
		if hasAnyFile(dir, "settings.json", "extensions.json", "tasks.json", "launch.json", "keybindings.json") {
			return VSCode
		}
		return None
	case ".ipython", "ipython":
		if hasAnyFile(dir, "ipython_config.py", "history.sqlite") || isDir(filepath.Join(dir, "profile_default")) {
			return IPythonProfile
		}
		return None
	case "target":
		if isFile(filepath.Join(dir, "CACHEDIR.TAG")) &&
			(isDir(filepath.Join(dir, "debug")) || isDir(filepath.Join(dir, "release"))) {
			return CargoTarget
		}
	}

	if isFile(filepath.Join(dir, "pyvenv.cfg")) {
		return PythonVenv
	}
	if isFile(filepath.Join(dir, "go.mod")) {
		return GoModule
	}
	if isFile(filepath.Join(dir, "Cargo.toml")) {
		return RustProject
	}
	if isNodeProject(dir) {
		return NodeProject
	}
	if isGitRepository(dir) {
		return Git
	}
	if isVSCodeUser(dir) || name == ".vscode" {
		return VSCode
	}
	if isChromeProfile(dir) || isChromeUserData(dir) {
		return ChromeProfile
	}
	if isFirefoxProfile(dir) {
		return FirefoxProfile
	}
	if isFile(filepath.Join(dir, "CACHEDIR.TAG")) {
		return Cache
	}
	return None
}

func isGitDirectory(dir string) bool {
	return isFile(filepath.Join(dir, "HEAD")) && isDir(filepath.Join(dir, "objects"))
}

func isGitRepository(dir string) bool {
	if isGitDirectory(filepath.Join(dir, ".git")) {
		return true
	}
	pointer, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		return false
	}
	return bytes.HasPrefix(pointer, []byte("gitdir:"))
}

func isNodeProject(dir string) bool {
	manifest, err := readLimited(filepath.Join(dir, "package.json"), 256*1024)
	if err != nil {
		return false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(manifest, &fields); err != nil {
		return false
	}
	for _, key := range []string{"name", "version", "scripts", "dependencies", "devDependencies"} {
		if _, ok := fields[key]; ok {
			return true
		}
	}
	return false
}

func isVSCodeUser(dir string) bool {
	if !isFile(filepath.Join(dir, "settings.json")) {
		return false
	}
	return isFile(filepath.Join(dir, "keybindings.json")) || isDir(filepath.Join(dir, "globalStorage"))
}

func isChromeProfile(dir string) bool {
	if !isFile(filepath.Join(dir, "Preferences")) {
		return false
	}
	return hasAnyFile(dir, "History", "Bookmarks", "Cookies", "Login Data")
}

// isChromeUserData recognizes the Chrome, Chromium, and Edge user-data root.
// The root holds Local State and a Default profile directory; the profile
// markers themselves live one level below it.
func isChromeUserData(dir string) bool {
	if !isFile(filepath.Join(dir, "Local State")) {
		return false
	}
	defaultDir := filepath.Join(dir, "Default")
	if !isDir(defaultDir) {
		return false
	}
	return hasAnyFile(defaultDir, "Preferences", "History", "Bookmarks", "Cookies", "Login Data")
}

func isFirefoxProfile(dir string) bool {
	return isFile(filepath.Join(dir, "prefs.js")) && isFile(filepath.Join(dir, "places.sqlite"))
}

func hasAnyFile(dir string, names ...string) bool {
	for _, name := range names {
		if isFile(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func readLimited(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	return io.ReadAll(io.LimitReader(file, limit))
}
