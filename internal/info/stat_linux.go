//go:build linux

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
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	metadata.AccessTime = time.Unix(stat.Atim.Sec, stat.Atim.Nsec)
	metadata.AccessKnown = true
	metadata.CreateTime = time.Unix(stat.Ctim.Sec, stat.Ctim.Nsec)
	metadata.CreateKnown = true
	metadata.Owner = fmt.Sprintf("uid %d", stat.Uid)
	metadata.Group = fmt.Sprintf("gid %d", stat.Gid)
	metadata.Identity = fmt.Sprintf("inode %d", stat.Ino)
	metadata.Links = uint64(stat.Nlink) //nolint:unconvert // differs by architecture
}
