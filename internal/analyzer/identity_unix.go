//go:build unix

package analyzer

import (
	"fmt"
	"io/fs"
	"syscall"
)

// fileIdentity returns a stable device and inode key for a file. Empty means
// the platform did not expose an identity.
func fileIdentity(_ string, info fs.FileInfo) (string, bool) {
	if info == nil {
		return "", false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%d:%d", uint64(stat.Dev), uint64(stat.Ino)), true
}
