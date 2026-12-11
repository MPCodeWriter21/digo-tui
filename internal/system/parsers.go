package system

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func parseProcCPUInfo(text string) CPUInfo {
	info := CPUInfo{}
	processors := 0
	sockets := make(map[string]struct{})
	coreIDs := make(map[string]struct{})
	hasIDs := false
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "processor":
			processors++
		case "model name", "Model", "cpu model":
			if info.Model == "" {
				info.Model = value
			}
		case "cpu MHz":
			if info.FrequencyMHz == 0 {
				if number, err := strconv.ParseFloat(value, 64); err == nil {
					info.FrequencyMHz = int(number + 0.5)
				}
			}
		case "physical id":
			hasIDs = true
			sockets[value] = struct{}{}
			info.Sockets = len(sockets)
		case "core id":
			hasIDs = true
			coreIDs[value] = struct{}{}
		}
	}
	info.LogicalCores = processors
	if hasIDs {
		info.PhysicalCores = len(coreIDs) * maxInt(1, info.Sockets)
		info.Sockets = maxInt(1, info.Sockets)
	} else {
		info.Sockets = 1
		info.PhysicalCores = processors
	}
	if info.LogicalCores == 0 {
		info.Note = "No processor entries in /proc/cpuinfo."
	}
	return info
}

func parseMeminfo(text string) MemoryInfo {
	values := make(map[string]uint64)
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		values[strings.TrimSpace(key)] = parseUint(fields[0]) * 1024
	}
	memory := MemoryInfo{
		Total:     values["MemTotal"],
		Available: values["MemAvailable"],
		SwapTotal: values["SwapTotal"],
	}
	if memory.Available == 0 {
		memory.Available = values["MemFree"] + values["Buffers"] + values["Cached"]
	}
	memory.Used = subtract(memory.Total, memory.Available)
	swapUsed := subtract(values["SwapTotal"], values["SwapFree"])
	memory.SwapUsed = swapUsed
	if memory.Total == 0 {
		memory.Note = "No memory totals in /proc/meminfo."
	}
	return memory
}

func parseProcMounts(text string) []mountEntry {
	mounts := make([]mountEntry, 0, 16)
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		mounts = append(mounts, mountEntry{
			device:     fields[0],
			mount:      fields[1],
			filesystem: fields[2],
			options:    fields[3],
		})
	}
	return mounts
}

func parseSwapUsage(text string) (total uint64, used uint64) {
	fields := strings.Fields(strings.ReplaceAll(text, "=", " "))
	for index := 0; index+1 < len(fields); index++ {
		switch fields[index] {
		case "total":
			total = parseDarwinSize(fields[index+1])
		case "used":
			used = parseDarwinSize(fields[index+1])
		}
	}
	return total, used
}

func parseDarwinSize(value string) uint64 {
	value = strings.TrimSpace(strings.TrimSuffix(value, ","))
	multiplier := uint64(1)
	switch {
	case strings.HasSuffix(value, "K"):
		multiplier = 1024
		value = strings.TrimSuffix(value, "K")
	case strings.HasSuffix(value, "M"):
		multiplier = 1024 * 1024
		value = strings.TrimSuffix(value, "M")
	case strings.HasSuffix(value, "G"):
		multiplier = 1024 * 1024 * 1024
		value = strings.TrimSuffix(value, "G")
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return uint64(number * float64(multiplier))
}

func parseVMStat(text string, pageSize uint64) (available uint64) {
	if pageSize == 0 {
		pageSize = 4096
	}
	pages := make(map[string]uint64)
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(value)
		if len(fields) == 0 {
			continue
		}
		pages[strings.TrimSpace(key)] = parseUint(strings.TrimSuffix(fields[0], "."))
	}
	return (pages["Pages free"] + pages["Pages inactive"]) * pageSize
}

func parseDisplays(text string) []GPU {
	gpus := make([]GPU, 0, 2)
	var current *GPU
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "Chipset Model":
			gpus = append(gpus, GPU{Name: value})
			current = &gpus[len(gpus)-1]
		case "Vendor":
			if current != nil {
				current.Vendor = value
			}
		case "VRAM (Total)", "VRAM (Dynamic, Max)":
			if current != nil {
				current.Memory = parseVRAM(value)
			}
		}
	}
	return gpus
}

func parseMilliCelsius(text string) (float64, bool) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, false
	}
	return value / 1000, true
}

func pseudoFilesystem(name string) bool {
	switch name {
	case "proc", "sysfs", "devtmpfs", "devpts", "cgroup", "cgroup2", "securityfs",
		"debugfs", "tracefs", "pstore", "bpf", "configfs", "fusectl", "mqueue",
		"hugetlbfs", "autofs", "binfmt_misc", "rpc_pipefs", "nsfs", "overlay":
		return true
	}
	return false
}

func parseVRAM(value string) uint64 {
	fields := strings.Fields(value)
	if len(fields) < 2 {
		return 0
	}
	number, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	multiplier := float64(1024 * 1024)
	if strings.EqualFold(fields[1], "GB") {
		multiplier = 1024 * 1024 * 1024
	}
	return uint64(number * multiplier)
}

func parseDF(text string) []Disk {
	disks := make([]Disk, 0, 8)
	for index, line := range strings.Split(text, "\n") {
		if index == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		mount := strings.Join(fields[5:], " ")
		disks = append(disks, Disk{
			Device: fields[0],
			Mount:  mount,
			Total:  parseUint(fields[1]) * 1024,
			Free:   parseUint(fields[3]) * 1024,
		})
	}
	return disks
}

func parseMountReadOnly(text string) map[string]bool {
	result := make(map[string]bool)
	for _, line := range strings.Split(text, "\n") {
		mount, options, ok := mountAndOptions(line)
		if !ok {
			continue
		}
		result[mount] = strings.Contains(options, "read-only")
	}
	return result
}

func mountAndOptions(line string) (string, string, bool) {
	onIndex := strings.Index(line, " on ")
	if onIndex < 0 {
		return "", "", false
	}
	rest := line[onIndex+4:]
	open := strings.Index(rest, " (")
	if open < 0 {
		mount := strings.TrimSpace(rest)
		return mount, "", mount != ""
	}
	mount := strings.TrimSpace(rest[:open])
	options := strings.Trim(rest[open+1:], "()")
	return mount, options, mount != ""
}

type mountEntry struct {
	device     string
	mount      string
	filesystem string
	options    string
}

// Windows JSON shapes. PowerShell emits PascalCase property names.

type windowsOS struct {
	Hostname      string  `json:"Hostname"`
	Caption       string  `json:"Caption"`
	Version       string  `json:"Version"`
	BuildNumber   string  `json:"BuildNumber"`
	TotalMemory   uint64  `json:"TotalMemory"`
	FreeMemory    uint64  `json:"FreeMemory"`
	SwapTotal     uint64  `json:"SwapTotal"`
	SwapUsed      uint64  `json:"SwapUsed"`
	UptimeSeconds float64 `json:"UptimeSeconds"`
}

type windowsCPU struct {
	Name        string `json:"Name"`
	Cores       int    `json:"Cores"`
	Logical     int    `json:"Logical"`
	Sockets     int    `json:"Sockets"`
	MaxClockMHz int    `json:"MaxClockMHz"`
}

type windowsGPU struct {
	Name   string `json:"Name"`
	Vendor string `json:"Vendor"`
	Memory uint64 `json:"Memory"`
	Driver string `json:"Driver"`
}

type windowsDisk struct {
	Device     string `json:"Device"`
	Label      string `json:"Label"`
	Filesystem string `json:"Filesystem"`
	Size       uint64 `json:"Size"`
	Free       uint64 `json:"Free"`
	DriveType  int    `json:"DriveType"`
	ReadOnly   bool   `json:"ReadOnly"`
}

type windowsInventory struct {
	OS            windowsOS                 `json:"OS"`
	CPU           windowsCPU                `json:"CPU"`
	GPUs          list[windowsGPU]          `json:"GPUs"`
	Disks         list[windowsDisk]         `json:"Disks"`
	PhysicalDisks list[windowsPhysicalDisk] `json:"PhysicalDisks"`
}

type windowsPhysicalDisk struct {
	Name   string `json:"Name"`
	Serial string `json:"Serial"`
	Media  string `json:"Media"`
	Health string `json:"Health"`
	Status string `json:"Status"`
	Size   uint64 `json:"Size"`
}

// list accepts a single object or an array. PowerShell unwraps one-item
// collections, so the JSON shape is not stable.
type list[T any] []T

func (l *list[T]) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		*l = nil
		return nil
	}
	if trimmed[0] == '[' {
		var items []T
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return err
		}
		*l = items
		return nil
	}
	var one T
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return err
	}
	*l = []T{one}
	return nil
}

func parseWindowsInventory(text string) (windowsInventory, error) {
	var data windowsInventory
	trimmed := strings.TrimPrefix(strings.TrimSpace(text), "\uFEFF")
	if trimmed == "" {
		return data, fmt.Errorf("empty inventory output")
	}
	if err := json.Unmarshal([]byte(trimmed), &data); err != nil {
		return data, err
	}
	return data, nil
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func subtract(total, used uint64) uint64 {
	if used >= total {
		return 0
	}
	return total - used
}
