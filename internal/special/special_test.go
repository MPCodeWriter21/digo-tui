package special

import (
	"os"
	"path/filepath"
	"testing"
)

func touch(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
}

func TestDetectGitRepository(t *testing.T) {
	root := t.TempDir()
	touch(t, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/main\n")
	mkdir(t, filepath.Join(root, ".git", "objects"))
	if got := Detect(root); got != Git {
		t.Fatalf("repo root = %q, want %q", got, Git)
	}
	if got := Detect(filepath.Join(root, ".git")); got != Git {
		t.Fatalf(".git directory = %q, want %q", got, Git)
	}

	worktree := t.TempDir()
	touch(t, filepath.Join(worktree, ".git"), "gitdir: /elsewhere\n")
	if got := Detect(worktree); got != Git {
		t.Fatalf("worktree root = %q, want %q", got, Git)
	}
}

func TestDetectProjectMarkers(t *testing.T) {
	tests := []struct {
		name   string
		kind   Kind
		layout func(t *testing.T, dir string)
	}{
		{"venv", PythonVenv, func(t *testing.T, dir string) {
			touch(t, filepath.Join(dir, "pyvenv.cfg"), "home = /usr/bin\n")
		}},
		{"go", GoModule, func(t *testing.T, dir string) {
			touch(t, filepath.Join(dir, "go.mod"), "module example.com/x\n")
		}},
		{"rust", RustProject, func(t *testing.T, dir string) {
			touch(t, filepath.Join(dir, "Cargo.toml"), "[package]\nname = \"x\"\n")
		}},
		{"node", NodeProject, func(t *testing.T, dir string) {
			touch(t, filepath.Join(dir, "package.json"), `{"name":"x","scripts":{"test":"go test"}}`)
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), test.name)
			test.layout(t, dir)
			if got := Detect(dir); got != test.kind {
				t.Fatalf("Detect = %q, want %q", got, test.kind)
			}
		})
	}

	nodeModules := filepath.Join(t.TempDir(), "node_modules")
	mkdir(t, nodeModules)
	if got := Detect(nodeModules); got != NodeModules {
		t.Fatalf("node_modules = %q", got)
	}
}

func TestDetectEditorAndBrowserProfiles(t *testing.T) {
	t.Run("vscode workspace", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), ".vscode")
		touch(t, filepath.Join(dir, "settings.json"), "{}")
		if got := Detect(dir); got != VSCode {
			t.Fatalf("Detect = %q, want %q", got, VSCode)
		}
	})

	t.Run("vscode user", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "User")
		touch(t, filepath.Join(dir, "settings.json"), "{}")
		touch(t, filepath.Join(dir, "keybindings.json"), "[]")
		if got := Detect(dir); got != VSCode {
			t.Fatalf("Detect = %q, want %q", got, VSCode)
		}
	})

	t.Run("chrome profile", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "Default")
		touch(t, filepath.Join(dir, "Preferences"), "{}")
		touch(t, filepath.Join(dir, "History"), "")
		if got := Detect(dir); got != ChromeProfile {
			t.Fatalf("Detect = %q, want %q", got, ChromeProfile)
		}
	})

	t.Run("chrome user data", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "chrome-profile")
		touch(t, filepath.Join(dir, "Local State"), "{}")
		touch(t, filepath.Join(dir, "Default", "History"), "")
		if got := Detect(dir); got != ChromeProfile {
			t.Fatalf("Detect = %q, want %q", got, ChromeProfile)
		}
	})

	t.Run("chrome user data without profile", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "chrome-profile")
		touch(t, filepath.Join(dir, "Local State"), "{}")
		if got := Detect(dir); got != None {
			t.Fatalf("Detect = %q, want %q", got, None)
		}
	})

	t.Run("firefox profile", func(t *testing.T) {
		dir := t.TempDir()
		touch(t, filepath.Join(dir, "prefs.js"), "// prefs\n")
		touch(t, filepath.Join(dir, "places.sqlite"), "")
		if got := Detect(dir); got != FirefoxProfile {
			t.Fatalf("Detect = %q, want %q", got, FirefoxProfile)
		}
	})

	t.Run("ipython", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), ".ipython")
		mkdir(t, filepath.Join(dir, "profile_default"))
		if got := Detect(dir); got != IPythonProfile {
			t.Fatalf("Detect = %q, want %q", got, IPythonProfile)
		}
	})
}

func TestDetectCargoTargetAndCache(t *testing.T) {
	target := filepath.Join(t.TempDir(), "target")
	touch(t, filepath.Join(target, "CACHEDIR.TAG"), "Signature: 8a477f597d28d172789f06886806bc55\n")
	mkdir(t, filepath.Join(target, "debug"))
	if got := Detect(target); got != CargoTarget {
		t.Fatalf("cargo target = %q, want %q", got, CargoTarget)
	}

	cache := t.TempDir()
	touch(t, filepath.Join(cache, "CACHEDIR.TAG"), "Signature: 8a477f597d28d172789f06886806bc55\n")
	if got := Detect(cache); got != Cache {
		t.Fatalf("cache = %q, want %q", got, Cache)
	}
}

func TestDetectNegativeCases(t *testing.T) {
	plain := t.TempDir()
	touch(t, filepath.Join(plain, "notes.txt"), "hello")
	if got := Detect(plain); got != None {
		t.Fatalf("plain directory = %q", got)
	}

	brokenManifest := t.TempDir()
	touch(t, filepath.Join(brokenManifest, "package.json"), "{not json")
	if got := Detect(brokenManifest); got != None {
		t.Fatalf("invalid manifest = %q", got)
	}

	target := filepath.Join(t.TempDir(), "target")
	mkdir(t, filepath.Join(target, "debug"))
	if got := Detect(target); got != None {
		t.Fatalf("plain target = %q", got)
	}

	file := filepath.Join(t.TempDir(), "file.txt")
	touch(t, file, "x")
	if got := Detect(file); got != None {
		t.Fatalf("file = %q", got)
	}
	if got := Detect(filepath.Join(t.TempDir(), "missing")); got != None {
		t.Fatalf("missing = %q", got)
	}
}

func TestKindLabel(t *testing.T) {
	for _, kind := range []Kind{Git, PythonVenv, NodeProject, NodeModules, GoModule, RustProject, VSCode, ChromeProfile, FirefoxProfile, IPythonProfile, CargoTarget, Cache} {
		if kind.Label() == "" {
			t.Fatalf("kind %q has no label", kind)
		}
	}
	if None.Label() != "" {
		t.Fatal("None has a label")
	}
}
