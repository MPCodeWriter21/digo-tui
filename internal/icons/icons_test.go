package icons

import (
	"testing"

	"github.com/MPCodeWriter21/digo-tui/internal/special"
)

func TestFileIcons(t *testing.T) {
	tests := map[string]string{
		"main.go":         goIcon,
		"script.PY":       "\ue606",
		"notes.md":        "\uf48a",
		"Dockerfile":      "\uf0868",
		"go.mod":          goIcon,
		"archive.tar.gz":  "\uf410",
		"unknown.zzz":     FileIcon,
		"noextension":     FileIcon,
		"settings.toml":   "\ue6b2",
		"README.markdown": "\uf48a",
	}
	for name, want := range tests {
		if got := File(name); got != want {
			t.Fatalf("File(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestForUsesSpecialKind(t *testing.T) {
	if got := For(".git", true, special.Git); got != gitIcon {
		t.Fatalf("git icon = %q", got)
	}
	if got := For("venv", true, special.PythonVenv); got != pythonIcon {
		t.Fatalf("venv icon = %q", got)
	}
	if got := For("src", true, special.None); got != FolderIcon {
		t.Fatalf("folder icon = %q", got)
	}
	if got := For("main.go", false, special.None); got != goIcon {
		t.Fatalf("file icon = %q", got)
	}
}

func TestEveryKindHasIcon(t *testing.T) {
	kinds := []special.Kind{
		special.Git, special.PythonVenv, special.NodeProject, special.NodeModules,
		special.GoModule, special.RustProject, special.VSCode, special.ChromeProfile,
		special.FirefoxProfile, special.IPythonProfile, special.CargoTarget, special.Cache,
	}
	for _, kind := range kinds {
		if icon, ok := kindIcons[kind]; !ok || icon == "" {
			t.Fatalf("kind %q has no icon", kind)
		}
	}
}
