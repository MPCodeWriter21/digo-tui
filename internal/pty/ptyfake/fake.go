// Package ptyfake provides an in-memory pty.Session for tests. It never starts
// a real process, so tests run the same on every platform.
package ptyfake

import (
	"io"
	"sync"

	"github.com/MPCodeWriter21/digo-tui/internal/pty"
)

// Session is a fake pseudo-terminal. Output written with Emit is read back as
// program output; every Write, Resize, and Kill call is recorded.
type Session struct {
	output *io.PipeReader
	write  *io.PipeWriter

	mu       sync.Mutex
	input    []byte
	size     pty.Size
	resizes  []pty.Size
	kill     bool
	exited   chan struct{}
	exitOnce sync.Once
	exitErr  error
}

var _ pty.Session = (*Session)(nil)

// New starts a fake session. An optional size records the initial geometry.
func New(size ...pty.Size) *Session {
	reader, writer := io.Pipe()
	session := &Session{output: reader, write: writer, exited: make(chan struct{})}
	if len(size) > 0 {
		session.size = size[0]
	}
	return session
}

// Emit sends text to the session's reader, as a program would print it.
func (s *Session) Emit(text string) {
	_, _ = io.WriteString(s.write, text)
}

// Read implements pty.Session.
func (s *Session) Read(p []byte) (int, error) {
	return s.output.Read(p)
}

// Write implements pty.Session and records program input.
func (s *Session) Write(p []byte) (int, error) {
	s.mu.Lock()
	s.input = append(s.input, p...)
	s.mu.Unlock()
	return len(p), nil
}

// Resize implements pty.Session and records the requested size.
func (s *Session) Resize(size pty.Size) error {
	s.mu.Lock()
	s.size = size
	s.resizes = append(s.resizes, size)
	s.mu.Unlock()
	return nil
}

// Pid implements pty.Session.
func (s *Session) Pid() int { return 4242 }

// Wait implements pty.Session and blocks until the session is closed.
func (s *Session) Wait() error {
	<-s.exited
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitErr
}

// Kill implements pty.Session.
func (s *Session) Kill() error {
	s.mu.Lock()
	s.kill = true
	s.mu.Unlock()
	s.finish(nil)
	return nil
}

// Close implements pty.Session.
func (s *Session) Close() error {
	s.finish(nil)
	return nil
}

// Exit makes the session look like the program ended with err.
func (s *Session) Exit(err error) {
	s.finish(err)
}

func (s *Session) finish(err error) {
	s.exitOnce.Do(func() {
		s.mu.Lock()
		if err != nil {
			s.exitErr = err
		}
		s.mu.Unlock()
		_ = s.write.Close()
		close(s.exited)
	})
}

// Input returns a copy of everything written to the session.
func (s *Session) Input() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.input...)
}

// Size returns the last size passed to Resize.
func (s *Session) Size() pty.Size {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.size
}

// Resizes returns every size passed to Resize, in order.
func (s *Session) Resizes() []pty.Size {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]pty.Size(nil), s.resizes...)
}

// Killed reports whether Kill was called.
func (s *Session) Killed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kill
}
