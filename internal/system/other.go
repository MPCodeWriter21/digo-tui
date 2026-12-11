//go:build !linux && !darwin && !windows

package system

import "context"

func collectPlatform(ctx context.Context) (HostInfo, CPUInfo, MemoryInfo, []GPU, []Disk, HealthInfo) {
	note := "Hardware inventory is not supported on this platform."
	return HostInfo{OS: "Unknown", Note: note},
		CPUInfo{Note: note},
		MemoryInfo{Note: note},
		[]GPU{{Name: "(unavailable)", Note: note}},
		[]Disk{{Note: note}},
		HealthInfo{TemperatureNote: note, SMARTNote: note}
}
