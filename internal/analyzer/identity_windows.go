//go:build windows

package analyzer

import (
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

// fileIdentity returns a stable volume and file-index key for a file. Empty
// means the platform did not expose an identity.
func fileIdentity(path string, _ fs.FileInfo) (string, bool) {
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = file.Close() }()

	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return "", false
	}
	return fmt.Sprintf("%d:%d:%d", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), true
}
