# Implement full hardware inventory screen

- STATUS: CLOSED
- PRIORITY: 45
- TAGS: v1, system, info

Add a System screen with a read-only hardware and disk inventory.

Sections:
- Host: hostname, OS, kernel version, architecture, uptime.
- CPU: model, socket count, physical cores, logical threads, current frequency where available.
- Memory: total, available, used, swap total and used.
- GPUs: adapter name, vendor, memory, driver version where the OS exposes it.
- Disks and volumes: mount point, device, filesystem, capacity, free space, read-only, removable, and model or serial where available.
- Network interfaces: name, MAC, addresses, up/down state, and MTU.
- SMART health and temperatures only when the OS exposes them without extra privileges; otherwise show why they are unavailable.

Acceptance criteria:
- A System tab is added to the screen catalogue and key 6 jumps to it.
- Collection runs asynchronously with a refresh action; the UI stays responsive.
- Each section degrades independently on unsupported platforms and shows partial results.
- No root or administrator privileges are required for the default inventory.
- Platform probes are isolated behind small interfaces and covered by parser tests with captured fixtures.
- Linux, macOS, and Windows backends are implemented; unsupported fields show a clear message rather than an error.
- Document which fields each platform can provide.
