//go:build windows

package system

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"
)

const windowsInventoryScript = `
$ErrorActionPreference = 'Stop'
$os = Get-CimInstance Win32_OperatingSystem
$cpus = @(Get-CimInstance Win32_Processor)
$gpus = @(Get-CimInstance Win32_VideoController | Where-Object { $_.Name })
$disks = @(Get-CimInstance Win32_LogicalDisk)
try { $physical = @(Get-PhysicalDisk) } catch { $physical = @() }
$total = [uint64]$os.TotalVisibleMemorySize * 1024
$free = [uint64]$os.FreePhysicalMemory * 1024
$virtualTotal = [uint64]$os.TotalVirtualMemorySize * 1024
$virtualFree = [uint64]$os.FreeVirtualMemory * 1024
$physicalUsed = $total - $free
$virtualUsed = $virtualTotal - $virtualFree
$swapTotal = [uint64]0
if ($virtualTotal -gt $total) { $swapTotal = $virtualTotal - $total }
$swapUsed = [uint64]0
if ($virtualUsed -gt $physicalUsed) { $swapUsed = $virtualUsed - $physicalUsed }
if ($swapUsed -gt $swapTotal) { $swapUsed = $swapTotal }
$uptime = [double]0
if ($os.LastBootUpTime) { $uptime = ((Get-Date) - $os.LastBootUpTime).TotalSeconds }
[pscustomobject]@{
  OS = [pscustomobject]@{
    Hostname = [string]$env:COMPUTERNAME
    Caption = [string]$os.Caption
    Version = [string]$os.Version
    BuildNumber = [string]$os.BuildNumber
    TotalMemory = $total
    FreeMemory = $free
    SwapTotal = $swapTotal
    SwapUsed = $swapUsed
    UptimeSeconds = $uptime
  }
  CPU = [pscustomobject]@{
    Name = [string]($cpus | Select-Object -First 1).Name
    Cores = [int](($cpus | Measure-Object -Property NumberOfCores -Sum).Sum)
    Logical = [int](($cpus | Measure-Object -Property NumberOfLogicalProcessors -Sum).Sum)
    Sockets = [int]$cpus.Count
    MaxClockMHz = [int]($cpus | Select-Object -First 1).MaxClockSpeed
  }
  GPUs = @($gpus | ForEach-Object {
    [pscustomobject]@{
      Name = [string]$_.Name
      Vendor = [string]$_.AdapterCompatibility
      Memory = [uint64]$_.AdapterRAM
      Driver = [string]$_.DriverVersion
    }
  })
  Disks = @($disks | ForEach-Object {
    [pscustomobject]@{
      Device = [string]$_.DeviceID
      Label = [string]$_.VolumeName
      Filesystem = [string]$_.FileSystem
      Size = [uint64]$_.Size
      Free = [uint64]$_.FreeSpace
      DriveType = [int]$_.DriveType
      ReadOnly = $false
    }
  })
  PhysicalDisks = @($physical | ForEach-Object {
    [pscustomobject]@{
      Name = [string]$_.FriendlyName
      Serial = [string]$_.SerialNumber
      Media = [string]$_.MediaType
      Health = [string]$_.HealthStatus
      Status = [string]$_.OperationalStatus
      Size = [uint64]$_.Size
    }
  })
} | ConvertTo-Json -Depth 5 -Compress
`

func collectPlatform(ctx context.Context) (HostInfo, CPUInfo, MemoryInfo, []GPU, []Disk, HealthInfo) {
	output, err := runOutput(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", windowsInventoryScript)
	if err != nil {
		note := sectionError("System inventory", err)
		return HostInfo{Hostname: hostname(), OS: "Windows", Arch: runtime.GOARCH, Note: note},
			CPUInfo{Note: note},
			MemoryInfo{Note: note},
			[]GPU{{Name: "(unavailable)", Note: note}},
			[]Disk{{Note: note}},
			HealthInfo{TemperatureNote: note, SMARTNote: note}
	}
	data, err := parseWindowsInventory(output)
	if err != nil {
		note := sectionError("System inventory", err)
		return HostInfo{Hostname: hostname(), OS: "Windows", Arch: runtime.GOARCH, Note: note},
			CPUInfo{Note: note},
			MemoryInfo{Note: note},
			[]GPU{{Name: "(unavailable)", Note: note}},
			[]Disk{{Note: note}},
			HealthInfo{TemperatureNote: note, SMARTNote: note}
	}
	return windowsHost(data), windowsCPUInfo(data), windowsMemory(data), windowsGPUs(data), windowsDisks(data), windowsHealth(data)
}

func windowsHost(data windowsInventory) HostInfo {
	host := HostInfo{
		Hostname: firstNonEmpty(data.OS.Hostname, hostname()),
		OS:       firstNonEmpty(data.OS.Caption, "Windows"),
		Kernel:   data.OS.BuildNumber,
		Arch:     runtime.GOARCH,
	}
	if data.OS.Version != "" {
		host.Note = "Version " + data.OS.Version
	}
	if seconds := data.OS.UptimeSeconds; seconds > 0 {
		host.Uptime = time.Duration(seconds * float64(time.Second))
		host.UptimeKnown = true
	}
	return host
}

func windowsCPUInfo(data windowsInventory) CPUInfo {
	cpu := data.CPU
	info := CPUInfo{
		Model:         cpu.Name,
		Sockets:       maxInt(1, cpu.Sockets),
		PhysicalCores: cpu.Cores,
		LogicalCores:  cpu.Logical,
		FrequencyMHz:  cpu.MaxClockMHz,
	}
	if info.LogicalCores == 0 {
		info.Note = "WMI reported no processor cores."
	}
	return info
}

func windowsMemory(data windowsInventory) MemoryInfo {
	memory := MemoryInfo{
		Total:     data.OS.TotalMemory,
		Available: data.OS.FreeMemory,
		SwapTotal: data.OS.SwapTotal,
		SwapUsed:  data.OS.SwapUsed,
	}
	memory.Used = subtract(memory.Total, memory.Available)
	if memory.Total == 0 {
		memory.Note = "WMI reported no physical memory."
	}
	return memory
}

func windowsGPUs(data windowsInventory) []GPU {
	if len(data.GPUs) == 0 {
		return []GPU{{Name: "(none reported)", Note: "WMI reported no video controllers."}}
	}
	gpus := make([]GPU, 0, len(data.GPUs))
	for _, item := range data.GPUs {
		gpus = append(gpus, GPU{
			Name:   item.Name,
			Vendor: item.Vendor,
			Memory: item.Memory,
			Driver: item.Driver,
		})
	}
	return gpus
}

func windowsDisks(data windowsInventory) []Disk {
	disks := make([]Disk, 0, len(data.Disks))
	for _, item := range data.Disks {
		if item.Size == 0 {
			continue
		}
		disks = append(disks, Disk{
			Mount:      item.Device,
			Device:     item.Device,
			Filesystem: item.Filesystem,
			Total:      item.Size,
			Free:       item.Free,
			ReadOnly:   item.DriveType == 5,
			Removable:  item.DriveType == 2,
		})
	}
	if len(disks) == 0 {
		disks = append(disks, Disk{Note: "WMI reported no logical disks."})
	}
	return disks
}

func windowsHealth(data windowsInventory) HealthInfo {
	health := HealthInfo{
		TemperatureNote: "Windows exposes thermal zones through WMI only on some firmware, and usually only with administrator rights; none was read.",
	}
	for _, item := range data.PhysicalDisks {
		if item.Name == "" && item.Health == "" {
			continue
		}
		note := item.Media
		if item.Status != "" {
			note = strings.TrimSpace(note + " " + item.Status)
		}
		if item.Serial != "" {
			note = strings.TrimSpace(note + " serial " + item.Serial)
		}
		health.SMART = append(health.SMART, SMARTStatus{
			Device: item.Name,
			Health: item.Health,
			Note:   note,
		})
	}
	if len(health.SMART) == 0 {
		health.SMARTNote = "Windows reported no physical disk health status."
	}
	return health
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}
