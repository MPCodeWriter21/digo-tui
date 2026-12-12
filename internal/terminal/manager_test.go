package terminal

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/cvt"

	"github.com/MPCodeWriter21/digo-tui/internal/pty"
	"github.com/MPCodeWriter21/digo-tui/internal/pty/ptyfake"
)

// newTestManager builds a manager with a fake pty per session.
func newTestManager(t *testing.T, options Options) (*Manager, *[]*ptyfake.Session) {
	t.Helper()
	started := make([]*ptyfake.Session, 0, 1)
	if options.Start == nil {
		options.Start = func(spec pty.Spec) (pty.Session, error) {
			session := ptyfake.New(spec.Size)
			started = append(started, session)
			return session, nil
		}
	}
	if len(options.Shell) == 0 {
		options.Shell = []string{"/bin/sh"}
	}
	return NewManager(options), &started
}

// waitRender waits until the session renders text containing want.
func waitRender(t *testing.T, manager *Manager, id int, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rendered, ok := manager.Render(id)
		if ok && strings.Contains(rendered, want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	rendered, _ := manager.Render(id)
	t.Fatalf("render never contained %q:\n%s", want, rendered)
}

func TestStartSession(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	info, err := manager.Start(t.TempDir(), 80, 24)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if info.ID != 1 || !info.Running || info.Dir == "" {
		t.Fatalf("info = %+v", info)
	}
	if manager.Active() != 1 {
		t.Fatalf("active = %d", manager.Active())
	}
	if len(*started) != 1 {
		t.Fatalf("started %d sessions", len(*started))
	}
	if size := (*started)[0].Size(); size.Cols != 80 || size.Rows != 24 {
		t.Fatalf("pty size = %+v", size)
	}
}

func TestSessionRendersOutput(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	(*started)[0].Emit("hello\x1b[0m world\r\n")
	waitRender(t, manager, 1, "hello world")
}

func TestSessionExit(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	(*started)[0].Exit(errors.New("exit 2"))

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		info, _ := manager.Get(1)
		if !info.Running {
			if info.ExitErr == nil || !strings.Contains(info.ExitErr.Error(), "exit 2") {
				t.Fatalf("exit error = %v", info.ExitErr)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("session never exited")
}

func TestInputForwarding(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	manager.SendText(1, "ls\r")
	manager.SendKey(1, cvt.KeyPressEvent{Code: cvt.KeyUp})
	manager.Paste(1, "pasted")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		input := string((*started)[0].Input())
		if strings.Contains(input, "ls\r") && strings.Contains(input, "\x1b[A") &&
			strings.Contains(input, "pasted") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("input = %q", (*started)[0].Input())
}

func TestResizePropagation(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	manager.EnsureSize(1, 120, 40)
	manager.EnsureSize(1, 120, 40)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if size := (*started)[0].Size(); size.Cols == 120 && size.Rows == 40 {
			if len((*started)[0].Resizes()) != 1 {
				t.Fatalf("resized %d times, want 1", len((*started)[0].Resizes()))
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("pty size = %+v", (*started)[0].Size())
}

func TestCloseSession(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := manager.Close(1); err != nil {
		t.Fatalf("close: %v", err)
	}
	if !(*started)[0].Killed() {
		t.Fatal("close did not kill the process")
	}
	if len(manager.List()) != 0 || manager.Active() != 0 {
		t.Fatalf("sessions = %d active = %d", len(manager.List()), manager.Active())
	}
}

func TestCloseAllKillsEverything(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	manager.CloseAll()
	for index, session := range *started {
		if !session.Killed() {
			t.Fatalf("session %d survived", index)
		}
	}
	if _, err := manager.Start(t.TempDir(), 80, 24); err == nil {
		t.Fatal("start succeeded after CloseAll")
	}
}

func TestScrollbackIsBounded(t *testing.T) {
	manager, started := newTestManager(t, Options{Scrollback: 3})
	defer manager.CloseAll()

	if _, err := manager.Start(t.TempDir(), 20, 5); err != nil {
		t.Fatalf("start: %v", err)
	}
	for index := 0; index < 40; index++ {
		(*started)[0].Emit(strings.Repeat("x", 10) + "\r\n")
	}
	waitRender(t, manager, 1, "x")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if manager.Scrollback(1) <= 3 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("scrollback = %d, want at most 3", manager.Scrollback(1))
}

func TestListOrderAndLastOutput(t *testing.T) {
	manager, started := newTestManager(t, Options{})
	defer manager.CloseAll()

	first, err := manager.Start(t.TempDir(), 80, 24)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, err := manager.Start(t.TempDir(), 80, 24); err != nil {
		t.Fatalf("start: %v", err)
	}
	(*started)[0].Emit("\x1b[32mfirst output\x1b[0m\r\n")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		list := manager.List()
		if len(list) != 2 || list[0].ID != first.ID || list[1].ID != first.ID+1 {
			t.Fatalf("list = %+v", list)
		}
		if list[0].LastOutput == "first output" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("last output = %q", manager.List()[0].LastOutput)
}

func TestWaitUnblocksOnClose(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	done := make(chan struct{})
	go func() {
		manager.Wait()
		close(done)
	}()
	manager.CloseAll()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Wait did not return after CloseAll")
	}
}

func TestSessionExitDetectedWhileReadBlocks(t *testing.T) {
	fake := &stickySession{closed: make(chan struct{})}
	manager := NewManager(Options{
		Start: func(spec pty.Spec) (pty.Session, error) {
			fake.Session = ptyfake.New(spec.Size)
			return fake, nil
		},
	})
	defer manager.CloseAll()

	info, err := manager.Start(t.TempDir(), 80, 24)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	fake.Session.(*ptyfake.Session).Exit(errors.New("exit 1"))

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !manager.Running(info.ID) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if manager.Running(info.ID) {
		t.Fatal("the session stayed running after the shell exited")
	}
	snapshot, ok := manager.Get(info.ID)
	if !ok || snapshot.ExitErr == nil {
		t.Fatalf("exit error not recorded: %+v", snapshot)
	}
}

// stickySession models a Windows ConPTY: Wait reports the process exit while
// the output read keeps blocking until the pty is closed.
type stickySession struct {
	pty.Session
	closed chan struct{}
	once   sync.Once
}

func (s *stickySession) Read([]byte) (int, error) {
	<-s.closed
	return 0, io.EOF
}

func (s *stickySession) Kill() error {
	s.stop()
	return s.Session.Kill()
}

func (s *stickySession) Close() error {
	s.stop()
	return s.Session.Close()
}

func (s *stickySession) stop() {
	s.once.Do(func() { close(s.closed) })
}

func TestShellNameAndDefaultShell(t *testing.T) {
	if got := ShellName([]string{"/usr/bin/bash"}); got != "bash" {
		t.Fatalf("shell name = %q", got)
	}
	if got := DefaultShell(); len(got) == 0 || got[0] == "" {
		t.Fatalf("default shell = %v", got)
	}
}
