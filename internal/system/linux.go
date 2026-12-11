//go:build linux

package system

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

func collectPlatform(ctx context.Context) (HostInfo, CPUInfo, MemoryInfo, []GPU, []Disk, HealthInfo) {
	return collectHost(ctx), collectCPU(ctx), collectMemory(ctx), collectGPUs(ctx), collectDisks(ctx), collectHealth(ctx)
}

func sinceBoot(seconds float64) time.Duration {
	if seconds <= 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

func commandAvailable(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func hasOption(options, want string) bool {
	for _, option := range strings.Split(options, ",") {
		if option == want {
			return true
		}
	}
	return false
}

func collectHost(ctx context.Context) HostInfo {
	host := HostInfo{
		Hostname: readTrimmed("/proc/sys/kernel/hostname"),
		OS:       runtime.GOOS,
		Kernel:   readTrimmed("/proc/sys/kernel/osrelease"),
		Arch:     runtime.GOARCH,
	}
	if host.Hostname == "" {
		host.Hostname, _ = os.Hostname()
	}
	if name := osReleaseName(); name != "" {
		host.OS = name
	}
	if uptime, err := readTrimmedError("/proc/uptime"); err == nil {
		if seconds, err := strconv.ParseFloat(strings.Fields(uptime)[0], 64); err == nil {
			host.Uptime = sinceBoot(seconds)
			host.UptimeKnown = true
		}
	}
	select {
	case <-ctx.Done():
		host.Note = ctx.Err().Error()
	default:
	}
	return host
}

func osReleaseName() string {
	text := readTrimmed("/etc/os-release")
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok && key == "PRETTY_NAME" {
			return strings.Trim(value, `"`)
		}
	}
	return ""
}

func readTrimmed(path string) string {
	value, err := readTrimmedError(path)
	if err != nil {
		return ""
	}
	return value
}

func readTrimmedError(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func collectCPU(ctx context.Context) CPUInfo {
	text, err := readTrimmedError("/proc/cpuinfo")
	if err != nil {
		return CPUInfo{Note: sectionError("CPU", err)}
	}
	info := parseProcCPUInfo(text)
	return info
}

func collectMemory(ctx context.Context) MemoryInfo {
	text, err := readTrimmedError("/proc/meminfo")
	if err != nil {
		return MemoryInfo{Note: sectionError("Memory", err)}
	}
	return parseMeminfo(text)
}

func collectGPUs(ctx context.Context) []GPU {
	entries, err := filepath.Glob("/sys/class/drm/card[0-9]/device")
	if err != nil || len(entries) == 0 {
		return nil
	}
	gpus := make([]GPU, 0, len(entries))
	for _, entry := range entries {
		vendor, _ := readTrimmedError(filepath.Join(entry, "vendor"))
		device, _ := readTrimmedError(filepath.Join(entry, "device"))
		gpu := GPU{Vendor: vendorName(vendor)}
		gpu.Name = strings.TrimSpace(strings.Join([]string{gpu.Vendor, device}, " "))
		if driver, err := os.Readlink(filepath.Join(entry, "driver")); err == nil {
			gpu.Driver = filepath.Base(driver)
		}
		gpus = append(gpus, gpu)
	}
	return gpus
}

func vendorName(id string) string {
	switch strings.TrimPrefix(strings.ToLower(strings.TrimSpace(id)), "0x") {
	case "10de":
		return "NVIDIA"
	case "1002":
		return "AMD"
	case "8086":
		return "Intel"
	case "1af4":
		return "VirtIO"
	case "15ad":
		return "VMware"
	}
	if id == "" {
		return ""
	}
	return "Vendor " + id
}

func collectDisks(ctx context.Context) []Disk {
	mounts, err := readTrimmedError("/proc/mounts")
	if err != nil {
		return []Disk{{Note: sectionError("Disks", err)}}
	}
	disks := make([]Disk, 0, 8)
	for _, mount := range parseProcMounts(mounts) {
		if pseudoFilesystem(mount.filesystem) {
			continue
		}
		disk := Disk{
			Mount:      mount.mount,
			Device:     mount.device,
			Filesystem: mount.filesystem,
			ReadOnly:   hasOption(mount.options, "ro"),
		}
		if usage, ok := diskUsage(mount.mount); ok {
			disk.Total, disk.Free = usage.total, usage.free
		}
		if strings.HasPrefix(mount.device, "/dev/") {
			name := filepath.Base(mount.device)
			disk.Model = readTrimmed("/sys/class/block/" + name + "/device/model")
			disk.Serial = readTrimmed("/sys/class/block/" + name + "/device/serial")
		}
		disks = append(disks, disk)
	}
	if len(disks) == 0 {
		disks = append(disks, Disk{Note: "No mounted filesystems were reported."})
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
	health := HealthInfo{}
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	sort.Strings(zones)
	for _, zone := range zones {
		text, err := readTrimmedError(filepath.Join(zone, "temp"))
		if err != nil {
			continue
		}
		celsius, ok := parseMilliCelsius(text)
		if !ok {
			continue
		}
		source := readTrimmed(filepath.Join(zone, "type"))
		if source == "" {
			source = filepath.Base(zone)
		}
		health.Temperatures = append(health.Temperatures, Temperature{Source: source, Celsius: celsius})
	}
	if len(health.Temperatures) == 0 {
		health.TemperatureNote = "No thermal zones are exposed by this kernel."
	}
	if commandAvailable("smartctl") {
		health.SMARTNote = "SMART needs an explicit device query with smartctl; Digo does not run it by default."
	} else {
		health.SMARTNote = "smartctl is not installed, so SMART health is unavailable."
	}
	return health
}
