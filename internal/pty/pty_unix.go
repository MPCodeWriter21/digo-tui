//go:build !windows

package pty

import (
	"errors"
	"os"
	"os/exec"
	"sync"

	creack "github.com/creack/pty"
)

const available = true

// Start runs the command on a new pseudo-terminal.
func Start(spec Spec) (Session, error) {
	if len(spec.Command) == 0 {
		return nil, errors.New("pty: empty command")
	}
	cmd := exec.Command(spec.Command[0], spec.Command[1:]...)
	cmd.Dir = spec.Dir
	if spec.Env != nil {
		cmd.Env = spec.Env
	}
	file, err := creack.StartWithSize(cmd, winsize(spec.Size))
	if err != nil {
		return nil, err
	}
	return &unixSession{file: file, cmd: cmd}, nil
}

// unixSession adapts a Unix pty file and its process to Session.
type unixSession struct {
	file      *os.File
	cmd       *exec.Cmd
	closeOnce sync.Once
	closeErr  error
}

func (s *unixSession) Read(p []byte) (int, error) {
	return s.file.Read(p)
}

func (s *unixSession) Write(p []byte) (int, error) {
	return s.file.Write(p)
}

func (s *unixSession) Resize(size Size) error {
	return creack.Setsize(s.file, winsize(size))
}

func (s *unixSession) Pid() int {
	if s.cmd.Process == nil {
		return 0
	}
	return s.cmd.Process.Pid
}

func (s *unixSession) Wait() error {
	return s.cmd.Wait()
}

func (s *unixSession) Kill() error {
	if s.cmd.Process == nil {
		return nil
	}
	return s.cmd.Process.Kill()
}

func (s *unixSession) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.file.Close()
	})
	return s.closeErr
}

// winsize converts a Size into a kernel window size, clamping empty sizes so a
// zero row or column never reaches the pty.
func winsize(size Size) *creack.Winsize {
	cols, rows := size.Cols, size.Rows
	if cols < 1 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	return &creack.Winsize{Cols: uint16(cols), Rows: uint16(rows)} //nolint:gosec // clamped to positive
}
