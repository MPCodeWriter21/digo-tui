//go:build darwin

package system

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func collectPlatform(ctx context.Context) (HostInfo, CPUInfo, MemoryInfo, []GPU, []Disk, HealthInfo) {
	return collectHost(ctx), collectCPU(ctx), collectMemory(ctx), collectGPUs(ctx), collectDisks(ctx), collectHealth(ctx)
}

func collectHost(ctx context.Context) HostInfo {
	host := HostInfo{
		Hostname: hostname(),
		OS:       "macOS " + sysctlString("kern.osproductversion"),
		Kernel:   sysctlString("kern.osrelease"),
		Arch:     runtime.GOARCH,
	}
	if model := sysctlString("hw.model"); model != "" {
		host.Note = "Model: " + model
	}
	if boot, err := unix.SysctlTimeval("kern.boottime"); err == nil {
		host.Uptime = time.Since(time.Unix(boot.Sec, int64(boot.Usec)*1000))
		host.UptimeKnown = true
	}
	select {
	case <-ctx.Done():
		host.Note = ctx.Err().Error()
	default:
	}
	return host
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}

func sysctlString(name string) string {
	value, err := unix.Sysctl(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func sysctlUint(name string) uint64 {
	value, err := unix.SysctlUint64(name)
	if err != nil {
		return 0
	}
	return value
}

func collectCPU(ctx context.Context) CPUInfo {
	info := CPUInfo{
		Model:         sysctlString("machdep.cpu.brand_string"),
		PhysicalCores: int(sysctlUint("hw.physicalcpu")),
		LogicalCores:  int(sysctlUint("hw.logicalcpu")),
		FrequencyMHz:  int(sysctlUint("hw.cpufrequency") / 1_000_000),
		Sockets:       int(sysctlUint("hw.packages")),
	}
	if info.Model == "" {
		info.Model = sysctlString("hw.model")
	}
	if info.Sockets == 0 {
		info.Sockets = 1
	}
	if info.LogicalCores == 0 {
		info.Note = "The processor details are not exposed by this kernel."
	}
	return info
}

func collectMemory(ctx context.Context) MemoryInfo {
	memory := MemoryInfo{Total: sysctlUint("hw.memsize")}
	if output, err := runOutput(ctx, "vm_stat"); err == nil {
		pageSize := sysctlUint("hw.pagesize")
		memory.Available = parseVMStat(output, pageSize)
	}
	if memory.Available == 0 {
		memory.Available = memory.Total
	}
	memory.Used = subtract(memory.Total, memory.Available)
	if output, err := runOutput(ctx, "sysctl", "-n", "vm.swapusage"); err == nil {
		memory.SwapTotal, memory.SwapUsed = parseSwapUsage(output)
	}
	if memory.Total == 0 {
		memory.Note = "The total memory size is not exposed by this kernel."
	}
	return memory
}

func collectGPUs(ctx context.Context) []GPU {
	output, err := runOutput(ctx, "system_profiler", "SPDisplaysDataType")
	if err != nil {
		return []GPU{{Name: "(unavailable)", Note: sectionError("GPU", err)}}
	}
	gpus := parseDisplays(output)
	if len(gpus) == 0 {
		return []GPU{{Name: "(none reported)", Note: "system_profiler reported no graphics adapters."}}
	}
	return gpus
}

func collectDisks(ctx context.Context) []Disk {
	output, err := runOutput(ctx, "df", "-k")
	if err != nil {
		return []Disk{{Note: sectionError("Disks", err)}}
	}
	disks := parseDF(output)
	readOnly := map[string]bool{}
	if mounts, err := runOutput(ctx, "mount"); err == nil {
		readOnly = parseMountReadOnly(mounts)
	}
	for index := range disks {
		disks[index].ReadOnly = readOnly[disks[index].Mount]
	}
	if len(disks) == 0 {
		disks = append(disks, Disk{Note: "df reported no mounted filesystems."})
	}
	return disks
}

// diskUsage reports the capacity of the filesystem that holds path.
func diskUsage(path string) (diskUsageInfo, bool) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return diskUsageInfo{}, false
	}
	blockSize := uint64(stat.Bsize)
	return diskUsageInfo{
		total: stat.Blocks * blockSize,
		free:  stat.Bavail * blockSize,
	}, true
}

func collectHealth(ctx context.Context) HealthInfo {
	return HealthInfo{
		TemperatureNote: "macOS exposes temperatures through SMC, which needs a privileged helper or an extra tool; none is read by default.",
		SMARTNote:       "SMART needs diskutil or smartctl, which Digo does not run by default.",
	}
}
