# System inventory

The System tab shows a read-only snapshot of the machine. Press `6` or cycle to
it with `tab`. Collection runs asynchronously, so the UI stays responsive while
platform probes finish. Press `r` to collect a fresh snapshot.

The inventory is read-only. Nothing needs root or administrator privileges for
the default fields. A section that a platform cannot provide shows a short note
instead of failing the whole snapshot.

## Keys

| Key | Action |
| --- | --- |
| `r` | Refresh the inventory |
| `j` / `k` | Scroll down / up |
| `g` / `G` | Jump to the top / bottom |
| `pgup` / `pgdown` | Scroll by ten lines |

## Sections and platform sources

| Section | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Host | `/proc/sys/kernel/*`, `/etc/os-release`, `/proc/uptime` | `uname` through sysctl, `kern.boottime` | `Win32_OperatingSystem` |
| CPU | `/proc/cpuinfo` | `machdep.cpu.brand_string`, `hw.*cpu*` | `Win32_Processor` |
| Memory | `/proc/meminfo` | `hw.memsize`, `vm_stat`, `vm.swapusage` | `Win32_OperatingSystem` counters |
| GPUs | `/sys/class/drm` | `system_profiler SPDisplaysDataType` | `Win32_VideoController` |
| Disks | `/proc/mounts`, `statfs` | `df -k`, `mount` | `Win32_LogicalDisk` |
| Network | Go `net.Interfaces` | Go `net.Interfaces` | Go `net.Interfaces` |
| Temperatures | `/sys/class/thermal/thermal_zone*` | Not read by default | Not read by default |
| SMART | `smartctl` presence only | Not read by default | `Get-PhysicalDisk` health |

Fields a platform does not expose are omitted. Windows collects the host, CPU,
memory, GPU, disk, and physical-disk health in one PowerShell call; a failure
degrades every section with the same note.

## Optional health data

Temperatures and SMART health are only read when the OS exposes them without
extra privileges.

- Linux reads thermal zones from sysfs. SMART needs `smartctl` with device
  access, so Digo only reports whether the tool is installed.
- macOS keeps temperatures behind SMC helpers and SMART behind `diskutil` or
  `smartctl`; both are reported as unavailable.
- Windows reports `Get-PhysicalDisk` health, media type, and serial when those
  cmdlets are available. Thermal zones through WMI usually need administrator
  rights and are not queried.

## Implementation

`internal/system` holds the types, the shared network collector, and parser
functions with no build tags. Platform collectors live in `linux.go`,
`darwin.go`, `windows.go`, and `other.go`. External commands run with a
four-second timeout, and every parser is covered by fixture tests in
`parsers_test.go`.
