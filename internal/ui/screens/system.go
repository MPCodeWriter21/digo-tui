package screens

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/info"
	"github.com/MPCodeWriter21/digo-tui/internal/keymap"
	"github.com/MPCodeWriter21/digo-tui/internal/system"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

// SystemOptions configure the hardware inventory screen.
type SystemOptions struct {
	// Collect overrides the platform collector. Tests use it to inject a
	// fixture; production leaves it nil.
	Collect func(context.Context) system.Inventory
	Keys    keymap.Map
}

type systemEvent struct {
	run       int
	inventory system.Inventory
}

type systemTickMsg struct {
	run int
}

type systemState struct {
	options   SystemOptions
	run       int
	running   bool
	spinner   int
	cancel    context.CancelFunc
	inventory system.Inventory
	loaded    bool
	status    string
	offset    int
}

// SystemScreen shows a read-only hardware and disk inventory.
type SystemScreen struct {
	state *systemState
}

// NewSystem builds the hardware inventory screen.
func NewSystem(options SystemOptions) Screen {
	if options.Collect == nil {
		options.Collect = system.Collect
	}
	return SystemScreen{state: &systemState{options: options}}
}

// Init implements Screen.
func (s SystemScreen) Init() tea.Cmd { return s.start() }

// Bindings implements HelpProvider.
func (s SystemScreen) Bindings() []HelpBinding {
	keys := s.state.options.Keys
	return []HelpBinding{
		{Keys: HelpKeys(keys, "system", "refresh"), Description: "refresh the inventory"},
		{Keys: HelpKeys(keys, "system", "move_down", "move_up"), Description: "scroll down / up"},
		{Keys: HelpKeys(keys, "system", "first", "last"), Description: "jump to the top / bottom"},
		{Keys: HelpKeys(keys, "system", "page_down", "page_up"), Description: "page down / up"},
	}
}

// CapturesTextInput implements InputCapturer.
func (s SystemScreen) CapturesTextInput() bool { return false }

// Update implements Screen.
func (s SystemScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	state := s.state
	if event, ok := msg.(systemEvent); ok {
		if event.run != state.run {
			if state.running {
				return s, systemTick(event.run)
			}
			return s, nil
		}
		state.running = false
		state.cancel = nil
		state.inventory = event.inventory
		state.loaded = true
		state.offset = 0
		state.status = "Inventory collected at " + time.Now().Format("15:04:05") + "."
		return s, nil
	}
	if tick, ok := msg.(systemTickMsg); ok {
		if tick.run != state.run || !state.running {
			return s, nil
		}
		state.spinner++
		return s, systemTick(tick.run)
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	return s.handleKey(key)
}

func (s SystemScreen) handleKey(key tea.KeyMsg) (Screen, tea.Cmd) {
	state := s.state
	switch state.options.Keys.Resolve("system", key.String()) {
	case "r", "R":
		return s, s.start()
	case "j", "down":
		state.offset++
	case "k", "up":
		if state.offset > 0 {
			state.offset--
		}
	case "g", "home":
		state.offset = 0
	case "G", "end":
		state.offset = 1 << 20
	case "pgdown":
		state.offset += 10
	case "pgup":
		if state.offset > 10 {
			state.offset -= 10
		} else {
			state.offset = 0
		}
	}
	return s, nil
}

func (s SystemScreen) start() tea.Cmd {
	state := s.state
	if state.cancel != nil {
		state.cancel()
	}
	state.run++
	run := state.run
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	state.running = true
	state.spinner = 0
	state.status = "Collecting the hardware inventory..."
	collect := state.options.Collect
	return tea.Batch(
		func() tea.Msg {
			return systemEvent{run: run, inventory: collect(ctx)}
		},
		systemTick(run),
	)
}

func systemTick(run int) tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(time.Time) tea.Msg {
		return systemTickMsg{run: run}
	})
}

// View implements Screen.
func (s SystemScreen) View(styles theme.Styles, width, height int) string {
	width = clampWidth(width)
	state := s.state

	lines := []string{styles.Title.Render("System")}
	if state.running {
		frame := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[state.spinner%10]
		lines = append(lines, styles.Muted.Render(truncatePlain(frame+" "+state.status, width)))
	} else {
		lines = append(lines, styles.Muted.Render(truncatePlain(state.status, width)))
	}
	lines = append(lines, "")

	visible := height - len(lines) - 2
	if visible < 1 {
		visible = 1
	}
	body := s.bodyLines(styles, width)
	maxOffset := maxInt(0, len(body)-visible)
	if state.offset > maxOffset {
		state.offset = maxOffset
	}
	if state.offset < 0 {
		state.offset = 0
	}
	end := state.offset + visible
	if end > len(body) {
		end = len(body)
	}
	lines = append(lines, body[state.offset:end]...)
	lines = append(lines, styles.Muted.Render(truncatePlain(
		"r refresh  j/k scroll  g/G top/bottom", width)))
	if len(lines) > height {
		lines = lines[:maxInt(1, height)]
	}
	return strings.Join(lines, "\n")
}

func (s SystemScreen) bodyLines(styles theme.Styles, width int) []string {
	state := s.state
	if !state.loaded {
		if state.running {
			return []string{styles.Muted.Render("Reading the platform inventory...")}
		}
		return []string{styles.Body.Render("Press r to collect the hardware inventory.")}
	}
	inventory := state.inventory
	lines := make([]string, 0, 64)

	lines = appendSection(lines, styles, "Host")
	host := inventory.Host
	lines = appendField(lines, width, "Hostname", host.Hostname)
	lines = appendField(lines, width, "OS", host.OS)
	lines = appendField(lines, width, "Kernel", host.Kernel)
	lines = appendField(lines, width, "Architecture", host.Arch)
	if host.UptimeKnown {
		lines = appendField(lines, width, "Uptime", formatUptime(host.Uptime))
	}
	lines = appendNote(lines, styles, width, host.Note)

	lines = appendSection(lines, styles, "CPU")
	cpu := inventory.CPU
	lines = appendField(lines, width, "Model", cpu.Model)
	lines = appendField(lines, width, "Sockets", countValue(cpu.Sockets))
	lines = appendField(lines, width, "Physical cores", countValue(cpu.PhysicalCores))
	lines = appendField(lines, width, "Logical threads", countValue(cpu.LogicalCores))
	if cpu.FrequencyMHz > 0 {
		lines = appendField(lines, width, "Frequency", fmt.Sprintf("%d MHz", cpu.FrequencyMHz))
	}
	lines = appendNote(lines, styles, width, cpu.Note)

	lines = appendSection(lines, styles, "Memory")
	memory := inventory.Memory
	lines = appendField(lines, width, "Total", bytesValue(memory.Total))
	lines = appendField(lines, width, "Available", bytesValue(memory.Available))
	lines = appendField(lines, width, "Used", bytesValue(memory.Used))
	lines = appendField(lines, width, "Swap total", bytesValue(memory.SwapTotal))
	lines = appendField(lines, width, "Swap used", bytesValue(memory.SwapUsed))
	lines = appendNote(lines, styles, width, memory.Note)

	lines = appendSection(lines, styles, "GPUs")
	for index, gpu := range inventory.GPUs {
		if index > 0 {
			lines = append(lines, "")
		}
		lines = appendField(lines, width, "Name", gpu.Name)
		lines = appendField(lines, width, "Vendor", gpu.Vendor)
		if gpu.Memory > 0 {
			lines = appendField(lines, width, "Memory", bytesValue(gpu.Memory))
		}
		if gpu.Driver != "" {
			lines = appendField(lines, width, "Driver", gpu.Driver)
		}
		lines = appendNote(lines, styles, width, gpu.Note)
	}
	if len(inventory.GPUs) == 0 {
		lines = append(lines, styles.Muted.Render("  No graphics adapters were reported."))
	}

	lines = appendSection(lines, styles, "Disks and volumes")
	for index, disk := range inventory.Disks {
		if index > 0 {
			lines = append(lines, "")
		}
		mount := disk.Mount
		if mount == "" {
			mount = disk.Device
		}
		lines = appendField(lines, width, "Mount", mount)
		if disk.Device != "" && disk.Device != mount {
			lines = appendField(lines, width, "Device", disk.Device)
		}
		lines = appendField(lines, width, "Filesystem", disk.Filesystem)
		if disk.Total > 0 {
			lines = appendField(lines, width, "Capacity", fmt.Sprintf("%s free of %s (%.0f%%)",
				info.FormatSize(int64(disk.Free)), info.FormatSize(int64(disk.Total)),
				100*float64(disk.Total-disk.Free)/float64(disk.Total)))
		}
		var flags []string
		if disk.ReadOnly {
			flags = append(flags, "read-only")
		}
		if disk.Removable {
			flags = append(flags, "removable")
		}
		if len(flags) > 0 {
			lines = appendField(lines, width, "Flags", strings.Join(flags, ", "))
		}
		if disk.Model != "" {
			lines = appendField(lines, width, "Model", disk.Model)
		}
		if disk.Serial != "" {
			lines = appendField(lines, width, "Serial", disk.Serial)
		}
		lines = appendNote(lines, styles, width, disk.Note)
	}
	if len(inventory.Disks) == 0 {
		lines = append(lines, styles.Muted.Render("  No volumes were reported."))
	}

	lines = appendSection(lines, styles, "Network interfaces")
	for index, network := range inventory.Networks {
		if index > 0 {
			lines = append(lines, "")
		}
		lines = appendField(lines, width, "Name", network.Name)
		lines = appendField(lines, width, "MAC", network.MAC)
		lines = appendField(lines, width, "Addresses", strings.Join(network.Addresses, ", "))
		state := "down"
		if network.Up {
			state = "up"
		}
		if network.Loopback {
			state += ", loopback"
		}
		lines = appendField(lines, width, "State", state)
		lines = appendField(lines, width, "MTU", countValue(network.MTU))
		lines = appendNote(lines, styles, width, network.Note)
	}
	if len(inventory.Networks) == 0 {
		lines = append(lines, styles.Muted.Render("  No network interfaces were reported."))
	}

	lines = appendSection(lines, styles, "Health and temperatures")
	for _, temperature := range inventory.Health.Temperatures {
		lines = appendField(lines, width, temperature.Source, fmt.Sprintf("%.1f °C", temperature.Celsius))
	}
	for index, smart := range inventory.Health.SMART {
		if index > 0 {
			lines = append(lines, "")
		}
		lines = appendField(lines, width, "Device", smart.Device)
		lines = appendField(lines, width, "Health", smart.Health)
		lines = appendNote(lines, styles, width, smart.Note)
	}
	lines = appendNote(lines, styles, width, inventory.Health.TemperatureNote)
	lines = appendNote(lines, styles, width, inventory.Health.SMARTNote)
	if len(inventory.Health.Temperatures) == 0 && len(inventory.Health.SMART) == 0 &&
		inventory.Health.TemperatureNote == "" && inventory.Health.SMARTNote == "" {
		lines = append(lines, styles.Muted.Render("  No health data is available."))
	}

	return lines
}

func appendSection(lines []string, styles theme.Styles, title string) []string {
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	return append(lines, styles.Accent.Bold(true).Render(title))
}

func appendField(lines []string, width int, label, value string) []string {
	if value == "" {
		return lines
	}
	return append(lines, truncatePlain(fmt.Sprintf("  %-17s %s", label, value), width))
}

func appendNote(lines []string, styles theme.Styles, width int, note string) []string {
	if note == "" {
		return lines
	}
	return append(lines, styles.Muted.Render(truncatePlain("  "+note, width)))
}

func countValue(value int) string {
	if value <= 0 {
		return ""
	}
	return fmt.Sprintf("%d", value)
}

func bytesValue(value uint64) string {
	if value == 0 {
		return ""
	}
	return info.FormatSize(int64(value))
}

func formatUptime(uptime time.Duration) string {
	if uptime < 0 {
		uptime = 0
	}
	days := int(uptime.Hours()) / 24
	hours := int(uptime.Hours()) % 24
	minutes := int(uptime.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%d d %d h %d min", days, hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%d h %d min", hours, minutes)
	default:
		return fmt.Sprintf("%d min", minutes)
	}
}
