package theme

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/pelletier/go-toml/v2"
)

func lipglossColor(value string) lipgloss.Color { return lipgloss.Color(value) }

// customTheme is the TOML schema for one file in a custom theme directory.
type customTheme struct {
	Name        string `toml:"name"`
	Description string `toml:"description,omitempty"`
	Background  string `toml:"background"`
	Foreground  string `toml:"foreground"`
	Accent      string `toml:"accent"`
	Muted       string `toml:"muted"`
	Border      string `toml:"border"`
	Selection   string `toml:"selection"`
	Selected    string `toml:"selected"`
	Error       string `toml:"error"`
	Success     string `toml:"success"`
	Warning     string `toml:"warning"`
}

var (
	hexColor  = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?$`)
	themeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// LoadDir reads every *.toml palette in dir. A missing directory is not an
// error. Invalid files are skipped and reported: one problem per bad file, so
// one typo cannot hide the rest of the directory.
func LoadDir(dir string) ([]Palette, []error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{fmt.Errorf("read theme directory %s: %w", dir, err)}
	}

	palettes := make([]Palette, 0, len(entries))
	problems := make([]error, 0)
	seen := make(map[string]string)
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".toml") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		palette, err := loadFile(path)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		lower := strings.ToLower(palette.Name)
		if previous, duplicate := seen[lower]; duplicate {
			problems = append(problems, fmt.Errorf("theme %s: name %q is also used by %s", path, palette.Name, previous))
			continue
		}
		seen[lower] = path
		palettes = append(palettes, palette)
	}
	return palettes, problems
}

func loadFile(path string) (Palette, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Palette{}, fmt.Errorf("theme %s: %w", path, err)
	}
	var raw customTheme
	decoder := toml.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return Palette{}, fmt.Errorf("theme %s: %w", path, err)
	}

	name := strings.TrimSpace(raw.Name)
	if !themeName.MatchString(name) {
		return Palette{}, fmt.Errorf("theme %s: name %q must start with a letter or digit and use only letters, digits, dots, dashes, or underscores", path, raw.Name)
	}

	fields := []struct {
		name  string
		value string
	}{
		{"background", raw.Background},
		{"foreground", raw.Foreground},
		{"accent", raw.Accent},
		{"muted", raw.Muted},
		{"border", raw.Border},
		{"selection", raw.Selection},
		{"selected", raw.Selected},
		{"error", raw.Error},
		{"success", raw.Success},
		{"warning", raw.Warning},
	}
	colors := make(map[string]string, len(fields))
	for _, field := range fields {
		value := strings.TrimSpace(field.value)
		if !hexColor.MatchString(value) {
			return Palette{}, fmt.Errorf("theme %s: %s %q must be a #rgb or #rrggbb color", path, field.name, field.value)
		}
		colors[field.name] = value
	}

	description := strings.TrimSpace(raw.Description)
	if description == "" {
		description = "Custom theme"
	}
	return Palette{
		Name:        name,
		Description: description,
		Background:  lipglossColor(colors["background"]),
		Foreground:  lipglossColor(colors["foreground"]),
		Accent:      lipglossColor(colors["accent"]),
		Muted:       lipglossColor(colors["muted"]),
		Border:      lipglossColor(colors["border"]),
		Selection:   lipglossColor(colors["selection"]),
		Selected:    lipglossColor(colors["selected"]),
		Error:       lipglossColor(colors["error"]),
		Success:     lipglossColor(colors["success"]),
		Warning:     lipglossColor(colors["warning"]),
	}, nil
}
