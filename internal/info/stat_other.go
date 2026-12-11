//go:build !linux && !darwin && !windows

package info

func applyPlatformStat(_ *Metadata) {}
