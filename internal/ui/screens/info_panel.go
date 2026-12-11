package screens

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/MPCodeWriter21/digo-tui/internal/info"
	"github.com/MPCodeWriter21/digo-tui/internal/ui/theme"
)

type infoProbeEvent struct {
	owner   ID
	run     int
	path    string
	content info.Content
}

type infoHashEvent struct {
	owner ID
	run   int
	path  string
	hash  string
	err   error
}

// infoPanel shows filesystem metadata and asynchronous content probes for one
// path. The metadata is read synchronously; probes and hashing never block the
// UI and their results are discarded when the panel moved to another path.
type infoPanel struct {
	owner    ID
	path     string
	metadata info.Metadata
	metaErr  error
	content  info.Content
	probing  bool
	run      int

	hash    string
	hashing bool
	hashErr error
	status  string
}

func newInfoPanel(owner ID, path string) (*infoPanel, tea.Cmd) {
	panel := &infoPanel{owner: owner, path: path, probing: true}
	panel.metadata, panel.metaErr = info.Collect(path)
	return panel, panel.probeCommand(owner)
}

func (p *infoPanel) probeCommand(owner ID) tea.Cmd {
	p.run++
	p.probing = true
	p.content = info.Content{}
	run := p.run
	path := p.path
	return func() tea.Msg {
		return infoProbeEvent{owner: owner, run: run, path: path, content: info.Probe(path)}
	}
}

func (p *infoPanel) applyProbe(event infoProbeEvent) {
	if event.run != p.run || event.path != p.path {
		return
	}
	p.content = event.content
	p.probing = false
}

func (p *infoPanel) startHash() (tea.Cmd, bool) {
	if p.hash != "" || p.hashing || p.metadata.Mode.IsDir() {
		return nil, false
	}
	p.hashing = true
	p.hashErr = nil
	p.status = "Computing SHA-256..."
	run := p.run
	path := p.path
	return func() tea.Msg {
		value, err := info.SHA256(path)
		return infoHashEvent{owner: p.owner, run: run, path: path, hash: value, err: err}
	}, true
}

func (p *infoPanel) applyHash(event infoHashEvent) {
	if event.run != p.run || event.path != p.path {
		return
	}
	p.hashing = false
	p.hash = event.hash
	p.hashErr = event.err
	if event.err != nil {
		p.status = "Hash failed: " + event.err.Error()
		return
	}
	p.status = "SHA-256 computed."
}

func (p *infoPanel) view(styles theme.Styles, width, height int) string {
	boxWidth := width - 8
	if boxWidth > 96 {
		boxWidth = 96
	}
	if boxWidth < 40 {
		boxWidth = maxInt(28, width-2)
	}
	textWidth := maxInt(16, boxWidth-4)

	lines := []string{styles.Title.Render("File info")}
	if p.metaErr != nil {
		lines = append(lines, styles.Error.Render(truncatePlain(p.metaErr.Error(), textWidth)))
	} else {
		lines = append(lines, styles.Muted.Render(truncatePlain(filepath.ToSlash(p.metadata.Path), textWidth)))
		lines = append(lines, "")
		lines = append(lines, p.metadataLines(textWidth)...)
	}

	lines = append(lines, "", styles.Muted.Bold(true).Render("Content"))
	switch {
	case p.probing:
		lines = append(lines, styles.Muted.Render("Probing..."))
	case p.content.Message != "" && len(p.content.Fields) == 0:
		lines = append(lines, styles.Warning.Render(truncatePlain(p.content.Message, textWidth)))
	default:
		if p.content.Kind != "" || p.content.MIME != "" {
			kind := p.content.Kind
			if kind == "" {
				kind = "File"
			}
			lines = append(lines, infoLine(textWidth, "Kind", kind))
		}
		if p.content.MIME != "" {
			lines = append(lines, infoLine(textWidth, "MIME", p.content.MIME))
		}
		for _, field := range p.content.Fields {
			lines = append(lines, infoLine(textWidth, field.Label, field.Value))
		}
		if p.content.Message != "" {
			lines = append(lines, styles.Muted.Render(truncatePlain(p.content.Message, textWidth)))
		}
	}

	lines = append(lines, "", styles.Muted.Bold(true).Render("Checksum"))
	if p.hashing {
		lines = append(lines, styles.Muted.Render("Hashing..."))
	} else if p.hash != "" {
		lines = append(lines, styles.Body.Render(truncatePlain(p.hash, textWidth)))
	} else {
		lines = append(lines, styles.Muted.Render("h  compute SHA-256"))
	}

	if p.status != "" {
		lines = append(lines, "", styles.Warning.Render(truncatePlain(p.status, textWidth)))
	}
	lines = append(lines, "", styles.Muted.Render(truncatePlain(
		"h hash  j/k next entry  esc/i close", textWidth)))
	if len(lines) > maxInt(1, height-2) {
		lines = lines[:maxInt(1, height-2)]
	}
	return styles.Popup.Width(boxWidth).Render(strings.Join(lines, "\n"))
}

func (p *infoPanel) metadataLines(width int) []string {
	m := p.metadata
	lines := []string{
		infoLine(width, "Name", m.Name),
		infoLine(width, "Type", entryTypeLabel(m.Mode)),
		infoLine(width, "Size", fmt.Sprintf("%s (%d bytes)", info.FormatSize(m.Size), m.Size)),
	}
	if m.Extension != "" {
		lines = append(lines, infoLine(width, "Extension", "."+m.Extension))
	}
	lines = append(lines, infoLine(width, "Permissions", m.Mode.String()))
	if m.ReadOnly {
		lines = append(lines, infoLine(width, "Read-only", "yes"))
	}
	lines = append(lines, infoLine(width, "Modified", m.ModTime.Format("2006-01-02 15:04:05")))
	if m.AccessKnown {
		lines = append(lines, infoLine(width, "Accessed", m.AccessTime.Format("2006-01-02 15:04:05")))
	}
	if m.CreateKnown {
		lines = append(lines, infoLine(width, "Created", m.CreateTime.Format("2006-01-02 15:04:05")))
	}
	if m.Owner != "" {
		lines = append(lines, infoLine(width, "Owner", m.Owner))
	}
	if m.Group != "" {
		lines = append(lines, infoLine(width, "Group", m.Group))
	}
	if m.Identity != "" {
		lines = append(lines, infoLine(width, "Identity", m.Identity))
	}
	if m.Links > 0 {
		lines = append(lines, infoLine(width, "Hard links", fmt.Sprintf("%d", m.Links)))
	}
	if m.Symlink {
		target := m.SymlinkTarget
		if m.SymlinkBroken {
			target += " (broken)"
		}
		lines = append(lines, infoLine(width, "Symlink", target))
	}
	return lines
}

func infoLine(width int, label, value string) string {
	return truncatePlain(fmt.Sprintf("%-13s %s", label, value), width)
}

func entryTypeLabel(mode fs.FileMode) string {
	switch {
	case mode.IsDir():
		return "Directory"
	case mode&fs.ModeSymlink != 0:
		return "Symlink"
	case mode.IsRegular():
		return "File"
	default:
		return "Special file"
	}
}

func (d DuplicateFinder) openInfo() (Screen, tea.Cmd) {
	state := d.state
	path, ok := state.focusedPath()
	if !ok {
		state.status = "Focus a file to inspect."
		return d, nil
	}
	panel, command := newInfoPanel(Duplicates, path)
	state.info = panel
	return d, command
}

func (t TempFinder) openInfo() (Screen, tea.Cmd) {
	state := t.state
	path, ok := state.focusedPath()
	if !ok {
		state.status = "Focus an item to inspect."
		return t, nil
	}
	panel, command := newInfoPanel(Temp, path)
	state.info = panel
	return t, command
}
