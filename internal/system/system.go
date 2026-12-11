// Package system collects a read-only hardware and disk inventory.
package system

import (
	"context"
	"fmt"
	"net"
	"sort"
	"time"
)

// Inventory is one snapshot of the machine.
type Inventory struct {
	Host     HostInfo
	CPU      CPUInfo
	Memory   MemoryInfo
	GPUs     []GPU
	Disks    []Disk
	Networks []Network
	Health   HealthInfo
}

// HealthInfo holds optional temperature and SMART readings. Both are only
// filled when the platform exposes them without extra privileges.
type HealthInfo struct {
	Temperatures    []Temperature
	SMART           []SMARTStatus
	TemperatureNote string
	SMARTNote       string
}

// Temperature is one sensor reading in degrees Celsius.
type Temperature struct {
	Source  string
	Celsius float64
}

// SMARTStatus is one drive health entry.
type SMARTStatus struct {
	Device string
	Health string
	Note   string
}

// HostInfo describes the operating system and uptime.
type HostInfo struct {
	Hostname    string
	OS          string
	Kernel      string
	Arch        string
	Uptime      time.Duration
	UptimeKnown bool
	Note        string
}

// CPUInfo describes the processor.
type CPUInfo struct {
	Model         string
	Sockets       int
	PhysicalCores int
	LogicalCores  int
	FrequencyMHz  int
	Note          string
}

// MemoryInfo describes physical and swap memory.
type MemoryInfo struct {
	Total     uint64
	Available uint64
	Used      uint64
	SwapTotal uint64
	SwapUsed  uint64
	Note      string
}

// GPU is one graphics adapter.
type GPU struct {
	Name   string
	Vendor string
	Memory uint64
	Driver string
	Note   string
}

// Disk is one mounted volume.
type Disk struct {
	Mount      string
	Device     string
	Filesystem string
	Total      uint64
	Free       uint64
	ReadOnly   bool
	Removable  bool
	Model      string
	Serial     string
	Note       string
}

// Network is one network interface.
type Network struct {
	Name      string
	MAC       string
	Addresses []string
	Up        bool
	MTU       int
	Loopback  bool
	Hardware  bool
	Note      string
}

// Collect gathers the inventory. Sections degrade independently; a section
// that cannot be read carries a note instead of failing the whole snapshot.
func Collect(ctx context.Context) Inventory {
	host, cpu, memory, gpus, disks, health := collectPlatform(ctx)
	return Inventory{
		Host:     host,
		CPU:      cpu,
		Memory:   memory,
		GPUs:     gpus,
		Disks:    disks,
		Networks: collectNetworks(),
		Health:   health,
	}
}

func collectNetworks() []Network {
	interfaces, err := net.Interfaces()
	if err != nil {
		return []Network{{Name: "(unavailable)", Note: err.Error()}}
	}
	networks := make([]Network, 0, len(interfaces))
	for _, item := range interfaces {
		network := Network{
			Name:     item.Name,
			MAC:      item.HardwareAddr.String(),
			Up:       item.Flags&net.FlagUp != 0,
			MTU:      item.MTU,
			Loopback: item.Flags&net.FlagLoopback != 0,
			Hardware: len(item.HardwareAddr) > 0,
		}
		addresses, err := item.Addrs()
		if err == nil {
			for _, address := range addresses {
				network.Addresses = append(network.Addresses, address.String())
			}
		}
		networks = append(networks, network)
	}
	sort.Slice(networks, func(left, right int) bool {
		if networks[left].Up != networks[right].Up {
			return networks[left].Up
		}
		return networks[left].Name < networks[right].Name
	})
	return networks
}

// sectionError formats a section note without leaking internals.
func sectionError(label string, err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%s unavailable: %v", label, err)
}
