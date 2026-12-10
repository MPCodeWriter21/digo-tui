package screens

import (
	"errors"
	"strings"
	"testing"
)

func TestCopyCommandJoinsPaths(t *testing.T) {
	var copied string
	command := copyCommand(Temp, []string{"/a.txt", "/b.txt"}, func(text string) error {
		copied = text
		return nil
	})
	if command == nil {
		t.Fatal("copy command is nil")
	}
	event, ok := command().(copyDoneEvent)
	if !ok {
		t.Fatalf("copy returned %T", command())
	}
	if event.owner != Temp || len(event.paths) != 2 || event.err != nil {
		t.Fatalf("event = %+v", event)
	}
	if copied != "/a.txt\n/b.txt" {
		t.Fatalf("copied = %q", copied)
	}
}

func TestCopyCommandReportsError(t *testing.T) {
	want := errors.New("no clipboard")
	command := copyCommand(Explorer, []string{"/a"}, func(string) error {
		return want
	})
	event := command().(copyDoneEvent)
	if !errors.Is(event.err, want) {
		t.Fatalf("error = %v", event.err)
	}
	if got := copyStatus(event); !strings.Contains(got, "Copy failed") {
		t.Fatalf("status = %q", got)
	}
}

func TestCopyStatusCountsPaths(t *testing.T) {
	single := copyStatus(copyDoneEvent{paths: []string{"/a"}})
	if !strings.Contains(single, "/a") {
		t.Fatalf("single status = %q", single)
	}
	many := copyStatus(copyDoneEvent{paths: []string{"/a", "/b"}})
	if !strings.Contains(many, "2 paths") {
		t.Fatalf("multiple status = %q", many)
	}
}
