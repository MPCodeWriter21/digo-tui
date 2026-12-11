//go:build linux || darwin

package system

// diskUsageInfo is the capacity of one filesystem.
type diskUsageInfo struct {
	total uint64
	free  uint64
}
