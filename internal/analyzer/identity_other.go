//go:build !unix && !windows

package analyzer

import "io/fs"

// fileIdentity is unavailable on this platform.
func fileIdentity(string, fs.FileInfo) (string, bool) {
	return "", false
}
