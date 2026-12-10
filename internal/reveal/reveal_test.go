package reveal

import "testing"

func TestShowCommandPerPlatform(t *testing.T) {
	tests := []struct {
		goos string
		name string
		args []string
	}{
		{goos: "windows", name: "explorer.exe", args: []string{"/select,/tmp/a.txt"}},
		{goos: "darwin", name: "open", args: []string{"-R", "/tmp/a.txt"}},
		{goos: "linux", name: "xdg-open", args: []string{"/tmp"}},
	}
	for _, test := range tests {
		got, ok := showCommand(test.goos, "/tmp/a.txt")
		if !ok {
			t.Fatalf("%s is not supported", test.goos)
		}
		if got.name != test.name {
			t.Fatalf("%s command = %q, want %q", test.goos, got.name, test.name)
		}
		if len(got.args) != len(test.args) {
			t.Fatalf("%s args = %v, want %v", test.goos, got.args, test.args)
		}
		for index := range test.args {
			if got.args[index] != test.args[index] {
				t.Fatalf("%s arg %d = %q, want %q", test.goos, index, got.args[index], test.args[index])
			}
		}
	}
}
