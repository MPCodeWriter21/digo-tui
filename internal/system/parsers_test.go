package system

import (
	"testing"
)

const procCPUInfoFixture = `processor	: 0
model name	: AMD Ryzen 7 5800X
cpu MHz		: 3800.000
physical id	: 0
core id		: 0

processor	: 1
model name	: AMD Ryzen 7 5800X
cpu MHz		: 3800.000
physical id	: 0
core id		: 1

processor	: 2
model name	: AMD Ryzen 7 5800X
cpu MHz		: 3800.000
physical id	: 1
core id		: 0

processor	: 3
model name	: AMD Ryzen 7 5800X
cpu MHz		: 3800.000
physical id	: 1
core id		: 1
`

const procMeminfoFixture = `MemTotal:       16384000 kB
MemFree:         2048000 kB
MemAvailable:    8192000 kB
Buffers:          512000 kB
Cached:          4096000 kB
SwapTotal:       4096000 kB
SwapFree:        3072000 kB
`

const darwinMountFixture = `/dev/disk3s1 on / (apfs, local, read-only, journaled)
/dev/disk3s5 on /System/Volumes/Data (apfs, local, journaled)
devfs on /dev (devfs, local, nobrowse)
`

const dfFixture = `Filesystem     1K-blocks      Used Available Use% Mounted on
/dev/disk3s1   971350180  40121120 882925680   5% /
/dev/disk3s5   971350180 650000000 250000000  73% /System/Volumes/Data
`

const vmStatFixture = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                              1000.
Pages active:                           50000.
Pages inactive:                          2000.
Pages speculative:                        500.
`

func TestParseProcCPUInfo(t *testing.T) {
	info := parseProcCPUInfo(procCPUInfoFixture)
	if info.Model != "AMD Ryzen 7 5800X" {
		t.Fatalf("model = %q", info.Model)
	}
	if info.LogicalCores != 4 {
		t.Fatalf("logical cores = %d", info.LogicalCores)
	}
	if info.Sockets != 2 {
		t.Fatalf("sockets = %d", info.Sockets)
	}
	if info.PhysicalCores != 4 {
		t.Fatalf("physical cores = %d", info.PhysicalCores)
	}
	if info.FrequencyMHz != 3800 {
		t.Fatalf("frequency = %d", info.FrequencyMHz)
	}
}

func TestParseProcCPUInfoWithoutCores(t *testing.T) {
	info := parseProcCPUInfo("processor : 0\nprocessor : 1\n")
	if info.PhysicalCores != 2 || info.LogicalCores != 2 || info.Sockets != 1 {
		t.Fatalf("info = %+v", info)
	}
}

func TestParseMeminfo(t *testing.T) {
	memory := parseMeminfo(procMeminfoFixture)
	if memory.Total != 16384000*1024 {
		t.Fatalf("total = %d", memory.Total)
	}
	if memory.Available != 8192000*1024 {
		t.Fatalf("available = %d", memory.Available)
	}
	if memory.Used != 8192000*1024 {
		t.Fatalf("used = %d", memory.Used)
	}
	if memory.SwapTotal != 4096000*1024 || memory.SwapUsed != 1024000*1024 {
		t.Fatalf("swap = %d used %d", memory.SwapTotal, memory.SwapUsed)
	}
}

func TestParseProcMounts(t *testing.T) {
	mounts := parseProcMounts("/dev/sda1 / ext4 rw,relatime 0 0\nproc /proc proc rw 0 0\n")
	if len(mounts) != 2 {
		t.Fatalf("mounts = %+v", mounts)
	}
	if mounts[0].device != "/dev/sda1" || mounts[0].mount != "/" || mounts[0].filesystem != "ext4" {
		t.Fatalf("mount = %+v", mounts[0])
	}
	if !pseudoFilesystem("proc") || !pseudoFilesystem("sysfs") || pseudoFilesystem("ext4") || pseudoFilesystem("apfs") {
		t.Fatal("pseudo filesystem classification is wrong")
	}
}

func TestParseMountReadOnly(t *testing.T) {
	readOnly := parseMountReadOnly(darwinMountFixture)
	if !readOnly["/"] {
		t.Fatalf("root should be read-only: %+v", readOnly)
	}
	if readOnly["/System/Volumes/Data"] {
		t.Fatalf("data volume should be writable: %+v", readOnly)
	}
}

func TestParseDF(t *testing.T) {
	disks := parseDF(dfFixture)
	if len(disks) != 2 {
		t.Fatalf("disks = %+v", disks)
	}
	if disks[0].Mount != "/" || disks[0].Total != 971350180*1024 {
		t.Fatalf("disk = %+v", disks[0])
	}
	if disks[1].Mount != "/System/Volumes/Data" || disks[1].Free != 250000000*1024 {
		t.Fatalf("disk = %+v", disks[1])
	}
}

func TestParseSwapUsage(t *testing.T) {
	total, used := parseSwapUsage("total = 4096.00M  used = 1024.00M  free = 3072.00M\n")
	if total != 4096*1024*1024 || used != 1024*1024*1024 {
		t.Fatalf("swap total %d used %d", total, used)
	}
}

func TestParseVMStat(t *testing.T) {
	available := parseVMStat(vmStatFixture, 16384)
	want := uint64(3000 * 16384)
	if available != want {
		t.Fatalf("available = %d, want %d", available, want)
	}
}

func TestParseDisplays(t *testing.T) {
	gpus := parseDisplays(`Graphics/Displays:
  Apple M3 Pro:
    Chipset Model: Apple M3 Pro
    Vendor: Apple (0x106b)
    VRAM (Dynamic, Max): 36 GB
`)
	if len(gpus) != 1 {
		t.Fatalf("gpus = %+v", gpus)
	}
	if gpus[0].Name != "Apple M3 Pro" || gpus[0].Vendor != "Apple (0x106b)" {
		t.Fatalf("gpu = %+v", gpus[0])
	}
	if gpus[0].Memory != 36*1024*1024*1024 {
		t.Fatalf("memory = %d", gpus[0].Memory)
	}
}

func TestParseDarwinSize(t *testing.T) {
	cases := map[string]uint64{
		"1K":   1024,
		"1.5M": 1536 * 1024,
		"2G":   2 * 1024 * 1024 * 1024,
		"1234": 1234,
	}
	for input, want := range cases {
		if got := parseDarwinSize(input); got != want {
			t.Fatalf("parseDarwinSize(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestParseWindowsInventorySingleObjects(t *testing.T) {
	fixture := `{"OS":{"Hostname":"WS","Caption":"Windows 11 Pro","Version":"10.0.22631","BuildNumber":"22631","TotalMemory":34359738368,"FreeMemory":17179869184,"SwapTotal":4294967296,"SwapUsed":2147483648,"UptimeSeconds":90061.5},"CPU":{"Name":"CPU","Cores":8,"Logical":16,"Sockets":1,"MaxClockMHz":4000},"GPUs":{"Name":"GPU","Vendor":"NVIDIA","Memory":8589934592,"Driver":"1.2.3"},"Disks":{"Device":"C:","Label":"System","Filesystem":"NTFS","Size":1000000000000,"Free":400000000000,"DriveType":3},"PhysicalDisks":{"Name":"NVMe","Serial":"ABC","Media":"SSD","Health":"Healthy","Status":"OK","Size":1000000000000}}`
	data, err := parseWindowsInventory(fixture)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(data.GPUs) != 1 || data.GPUs[0].Name != "GPU" {
		t.Fatalf("gpus = %+v", data.GPUs)
	}
	if len(data.Disks) != 1 || data.Disks[0].Device != "C:" {
		t.Fatalf("disks = %+v", data.Disks)
	}
	if len(data.PhysicalDisks) != 1 || data.PhysicalDisks[0].Health != "Healthy" {
		t.Fatalf("physical = %+v", data.PhysicalDisks)
	}
	health := windowsHealth(data)
	if len(health.SMART) != 1 || health.SMART[0].Device != "NVMe" {
		t.Fatalf("health = %+v", health)
	}
}

func TestParseWindowsInventoryArraysAndBOM(t *testing.T) {
	fixture := "\uFEFF" + `{"OS":{"Hostname":"WS"},"CPU":{"Name":"CPU"},"GPUs":[{"Name":"A"},{"Name":"B"}],"Disks":[{"Device":"D:"},{"Device":"E:"}]}`
	data, err := parseWindowsInventory(fixture)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(data.GPUs) != 2 || len(data.Disks) != 2 {
		t.Fatalf("inventory = %+v", data)
	}
}

func TestParseWindowsInventoryEmpty(t *testing.T) {
	if _, err := parseWindowsInventory("   "); err == nil {
		t.Fatal("empty output should fail")
	}
}

func TestParseMilliCelsius(t *testing.T) {
	celsius, ok := parseMilliCelsius("42500\n")
	if !ok || celsius != 42.5 {
		t.Fatalf("celsius = %v ok = %v", celsius, ok)
	}
	if _, ok := parseMilliCelsius("not a number"); ok {
		t.Fatal("invalid value should fail")
	}
}

func TestParseVRAM(t *testing.T) {
	if got := parseVRAM("36 GB"); got != 36*1024*1024*1024 {
		t.Fatalf("gigabytes = %d", got)
	}
	if got := parseVRAM("512 MB"); got != 512*1024*1024 {
		t.Fatalf("megabytes = %d", got)
	}
}
