//go:build windows

package info

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

func applyPlatformStat(metadata *Metadata) {
	info, err := os.Lstat(metadata.Path)
	if err != nil {
		return
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		metadata.CreateTime = time.Unix(0, data.CreationTime.Nanoseconds())
		metadata.CreateKnown = true
		metadata.AccessTime = time.Unix(0, data.LastAccessTime.Nanoseconds())
		metadata.AccessKnown = true
	}
	file, err := os.Open(metadata.Path)
	if err != nil {
		return
	}
	defer func() { _ = file.Close() }()
	var handle syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &handle); err != nil {
		return
	}
	metadata.Links = uint64(handle.NumberOfLinks)
	metadata.Identity = fmt.Sprintf("volume %d file %d",
		handle.VolumeSerialNumber, uint64(handle.FileIndexHigh)<<32|uint64(handle.FileIndexLow))
}
