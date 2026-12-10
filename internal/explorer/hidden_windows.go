//go:build windows

package explorer

import (
	"io/fs"
	"strings"
	"syscall"
)

// isHidden reports dot-prefixed names and entries with the Windows hidden
// attribute.
func isHidden(name string, info fs.FileInfo) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false
	}
	return data.FileAttributes&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}
