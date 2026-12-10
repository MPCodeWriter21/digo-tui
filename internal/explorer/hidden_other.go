//go:build !windows

package explorer

import (
	"io/fs"
	"strings"
)

// isHidden reports dot-prefixed names on Unix-like systems.
func isHidden(name string, _ fs.FileInfo) bool {
	return strings.HasPrefix(name, ".")
}
