package screens

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/system"
)

func testInventory() system.Inventory {
	return system.Inventory{
		Host: system.HostInfo{
			Hostname:    "workstation",
			OS:          "Linux",
			Kernel:      "6.8.0",
			Arch:        "amd64",
			Uptime:      3*time.Hour + 20*time.Minute,
			UptimeKnown: true,
		},
		CPU: system.CPUInfo{
			Model:         "AMD Ryzen 7 5800X",
			Sockets:       1,
			PhysicalCores: 8,
			LogicalCores:  16,
			FrequencyMHz:  3800,
		},
		Memory: system.MemoryInfo{Total: 32 << 30, Available: 16 << 30, Used: 16 << 30},
		GPUs:   []system.GPU{{Name: "GeForce RTX 3080", Vendor: "NVIDIA", Memory: 10 << 30, Driver: "550.54"}},
		Disks: []system.Disk{{
			Mount: "/", Device: "/dev/nvme0n1p2", Filesystem: "ext4",
			Total: 1000 << 30, Free: 400 << 30,
		}},
		Networks: []system.Network{{
			Name: "eth0", MAC: "aa:bb:cc:dd:ee:ff",
			Addresses: []string{"192.168.1.10/24"},
			Up:        true, MTU: 1500, Hardware: true,
		}},
		Health: system.HealthInfo{
			Temperatures: []system.Temperature{{Source: "cpu", Celsius: 42.5}},
			SMART:        []system.SMARTStatus{{Device: "nvme0", Health: "PASSED"}},
		},
	}
}

func startSystem(t *testing.T, screen Screen) (Screen, tea.Msg) {
	t.Helper()
	command := screen.(SystemScreen).start()
	if command == nil {
		t.Fatal("start returned no command")
	}
	batch, ok := command().(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("start did not return a batch: %#v", batch)
	}
	return screen, batch[0]()
}

func TestSystemScreenCollectsAndRenders(t *testing.T) {
	screen := NewSystem(SystemOptions{Collect: func(context.Context) system.Inventory {
		return testInventory()
	}})
	screen, message := startSystem(t, screen)
	event, ok := message.(systemEvent)
	if !ok {
		t.Fatalf("message = %#v", message)
	}
	screen, _ = screen.Update(event)

	finder := screen.(SystemScreen)
	if !finder.state.loaded || finder.state.running {
		t.Fatalf("state = %+v", finder.state)
	}
	view := screen.View(testStyles(), 120, 100)
	for _, want := range []string{"System", "Hostname", "workstation", "AMD Ryzen 7 5800X", "GeForce RTX 3080", "nvme0n1p2", "eth0", "42.5 °C", "PASSED"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestSystemScreenRefreshDiscardsStaleEvents(t *testing.T) {
	calls := 0
	screen := NewSystem(SystemOptions{Collect: func(context.Context) system.Inventory {
		calls++
		inventory := testInventory()
		inventory.Host.Hostname = "run-" + string(rune('0'+calls))
		return inventory
	}})
	screen, first := startSystem(t, screen)
	screen, _ = screen.Update(first.(systemEvent))
	finder := screen.(SystemScreen)
	if finder.state.inventory.Host.Hostname != "run-1" {
		t.Fatalf("first inventory = %q", finder.state.inventory.Host.Hostname)
	}

	screen, second := startSystem(t, screen)
	finder = screen.(SystemScreen)
	if !finder.state.running || finder.state.run != 2 {
		t.Fatalf("refresh state = %+v", finder.state)
	}
	screen, _ = screen.Update(first.(systemEvent))
	finder = screen.(SystemScreen)
	if finder.state.inventory.Host.Hostname != "run-1" {
		t.Fatalf("stale event replaced the inventory: %q", finder.state.inventory.Host.Hostname)
	}

	screen, _ = screen.Update(second.(systemEvent))
	finder = screen.(SystemScreen)
	if !finder.state.loaded || finder.state.run != 2 {
		t.Fatalf("state = %+v", finder.state)
	}
	if finder.state.inventory.Host.Hostname != "run-2" {
		t.Fatalf("second inventory = %q", finder.state.inventory.Host.Hostname)
	}
	if calls != 2 {
		t.Fatalf("collector calls = %d", calls)
	}
}

func TestSystemScreenScrollClamps(t *testing.T) {
	screen := NewSystem(SystemOptions{Collect: func(context.Context) system.Inventory {
		return testInventory()
	}})
	screen, message := startSystem(t, screen)
	screen, _ = screen.Update(message.(systemEvent))
	finder := screen.(SystemScreen)

	screen = pressSystemKey(t, screen, 'G')
	view := screen.View(testStyles(), 100, 20)
	if !strings.Contains(view, "Health and temperatures") {
		t.Fatalf("bottom missing:\n%s", view)
	}

	screen = pressSystemKey(t, screen, 'g')
	finder = screen.(SystemScreen)
	if finder.state.offset != 0 {
		t.Fatalf("g did not reset: %+v", finder.state)
	}
	if !strings.Contains(screen.View(testStyles(), 100, 20), "Hostname") {
		t.Fatal("top missing after g")
	}
}

func pressSystemKey(t *testing.T, screen Screen, key rune) Screen {
	t.Helper()
	screen, _ = screen.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
	return screen
}
