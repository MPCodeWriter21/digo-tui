// Package terminal keeps interactive shell sessions alive for the TUI. One
// session owns a pseudo-terminal, a cvt emulator that renders its output, and a
// bounded scrollback buffer. The manager is safe for concurrent use: the UI
// reads snapshots while background goroutines pump output.
package terminal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"

	"github.com/MPCodeWriter21/digo-tui/internal/pty"
)

const (
	// DefaultScrollback is the number of lines kept above the visible screen.
	DefaultScrollback = 2000
	// tailLimit bounds how much raw output is kept for the session switcher.
	tailLimit = 4096
)

// Options configure a Manager.
type Options struct {
	// Shell is the command to run, as argv. Empty uses DefaultShell.
	Shell []string
	// Scrollback is the scrollback line limit. Zero uses DefaultScrollback.
	Scrollback int
	// Start overrides the pty starter. Tests use it to inject a fake.
	Start func(pty.Spec) (pty.Session, error)
}

// Info is a snapshot of one session for the UI.
type Info struct {
	ID         int
	Command    string
	Dir        string
	Running    bool
	ExitErr    error
	LastOutput string
	Started    time.Time
}

// Manager owns every session in the process.
type Manager struct {
	options Options

	mu       sync.Mutex
	sessions []*Session
	active   int
	nextID   int
	closed   bool

	events chan struct{}
	done   chan struct{}
}

// NewManager builds a manager. No process starts until Start is called.
func NewManager(options Options) *Manager {
	if len(options.Shell) == 0 {
		options.Shell = DefaultShell()
	}
	if options.Scrollback <= 0 {
		options.Scrollback = DefaultScrollback
	}
	if options.Start == nil {
		options.Start = pty.Start
	}
	return &Manager{
		options: options,
		events:  make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
}

// Start launches a shell in dir and returns its snapshot. The new session
// becomes active.
func (m *Manager) Start(dir string, cols, rows int) (Info, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Info{}, fmt.Errorf("terminal manager is closed")
	}
	id := m.nextID + 1
	m.nextID = id
	m.mu.Unlock()

	session := &Session{
		ID:      id,
		Command: append([]string(nil), m.options.Shell...),
		Dir:     dir,
		Started: time.Now(),
		emu:     cvt.NewSafeEmulator(clampSize(cols, 80), clampSize(rows, 24)),
		cols:    clampSize(cols, 80),
		rows:    clampSize(rows, 24),
	}
	session.emu.SetScrollbackSize(m.options.Scrollback)

	process, err := m.options.Start(pty.Spec{
		Command: session.Command,
		Dir:     dir,
		Env:     sessionEnv(),
		Size:    pty.Size{Cols: session.cols, Rows: session.rows},
	})
	if err != nil {
		_ = session.emu.Close()
		return Info{}, err
	}
	session.proc = process
	session.running = true

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		session.shutdown()
		return Info{}, fmt.Errorf("terminal manager is closed")
	}
	m.sessions = append(m.sessions, session)
	m.active = id
	m.mu.Unlock()

	go m.readLoop(session)
	go m.inputLoop(session)
	return session.Info(), nil
}

// List returns every session in stable ID order.
func (m *Manager) List() []Info {
	m.mu.Lock()
	sessions := append([]*Session(nil), m.sessions...)
	m.mu.Unlock()
	infos := make([]Info, 0, len(sessions))
	for _, session := range sessions {
		infos = append(infos, session.Info())
	}
	return infos
}

// Get returns one session snapshot.
func (m *Manager) Get(id int) (Info, bool) {
	session := m.session(id)
	if session == nil {
		return Info{}, false
	}
	return session.Info(), true
}

// Active returns the foreground session ID, or zero when none.
func (m *Manager) Active() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

// SetActive makes a session foreground. It reports false for unknown IDs.
func (m *Manager) SetActive(id int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.find(id) == nil {
		return false
	}
	m.active = id
	return true
}

// Running reports whether the session's process is still alive.
func (m *Manager) Running(id int) bool {
	session := m.session(id)
	if session == nil {
		return false
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	return session.running
}

// Render draws one session's visible screen as styled text.
func (m *Manager) Render(id int) (string, bool) {
	session := m.session(id)
	if session == nil {
		return "", false
	}
	return session.emu.Render(), true
}

// Scrollback reports how many lines the session keeps above the visible screen.
func (m *Manager) Scrollback(id int) int {
	session := m.session(id)
	if session == nil {
		return 0
	}
	return session.emu.ScrollbackLen()
}

// SetScrollback changes the scrollback limit for the live sessions and for
// sessions started later. Zero restores DefaultScrollback.
func (m *Manager) SetScrollback(lines int) {
	if lines <= 0 {
		lines = DefaultScrollback
	}
	m.mu.Lock()
	m.options.Scrollback = lines
	sessions := append([]*Session(nil), m.sessions...)
	m.mu.Unlock()
	for _, session := range sessions {
		session.emu.SetScrollbackSize(lines)
	}
}

// EnsureSize resizes the session's pty and emulator when the view size changes.
func (m *Manager) EnsureSize(id, cols, rows int) {
	session := m.session(id)
	if session == nil {
		return
	}
	cols = clampSize(cols, 80)
	rows = clampSize(rows, 24)
	session.mu.Lock()
	if !session.running || (session.cols == cols && session.rows == rows) {
		session.mu.Unlock()
		return
	}
	session.cols, session.rows = cols, rows
	process := session.proc
	session.mu.Unlock()

	session.emu.Resize(cols, rows)
	_ = process.Resize(pty.Size{Cols: cols, Rows: rows})
}

// SendText types printable text into a session.
func (m *Manager) SendText(id int, text string) {
	session := m.session(id)
	if session == nil || text == "" {
		return
	}
	session.emu.SendKey(cvt.KeyPressEvent{Text: text})
}

// SendKey forwards one encoded key event to a session.
func (m *Manager) SendKey(id int, key cvt.KeyPressEvent) {
	session := m.session(id)
	if session == nil {
		return
	}
	session.emu.SendKey(key)
}

// Paste sends pasted text, honouring the program's bracketed-paste mode.
func (m *Manager) Paste(id int, text string) {
	session := m.session(id)
	if session == nil || text == "" {
		return
	}
	session.emu.Paste(text)
}

// Close terminates one session and drops it from the list. Closing an unknown
// ID is not an error.
func (m *Manager) Close(id int) error {
	m.mu.Lock()
	session := m.find(id)
	if session == nil {
		m.mu.Unlock()
		return nil
	}
	sessions := make([]*Session, 0, len(m.sessions))
	for _, candidate := range m.sessions {
		if candidate != session {
			sessions = append(sessions, candidate)
		}
	}
	m.sessions = sessions
	if m.active == id {
		m.active = m.newActiveLocked()
	}
	m.mu.Unlock()

	session.shutdown()
	return nil
}

// CloseAll terminates every session. Later Start calls fail.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	sessions := append([]*Session(nil), m.sessions...)
	m.sessions = nil
	m.active = 0
	close(m.done)
	m.mu.Unlock()

	for _, session := range sessions {
		session.shutdown()
	}
}

// Wait blocks until a session produces output or exits, or the manager closes.
func (m *Manager) Wait() {
	select {
	case <-m.events:
	case <-m.done:
	}
}

func (m *Manager) notify() {
	select {
	case m.events <- struct{}{}:
	default:
	}
}

func (m *Manager) readLoop(session *Session) {
	// Wait runs beside the read loop. A Windows ConPTY keeps the output pipe
	// open after the shell exits, so waiting only once Read fails would never
	// notice `exit` and the pane would stay dead forever.
	go func() {
		waitErr := session.proc.Wait()
		session.finish(waitErr)
		m.notify()
	}()

	buffer := make([]byte, 32*1024)
	for {
		count, err := session.proc.Read(buffer)
		if count > 0 {
			_, _ = session.emu.Write(buffer[:count])
			session.appendTail(buffer[:count])
			m.notify()
		}
		if err != nil {
			break
		}
	}
}

func (m *Manager) inputLoop(session *Session) {
	_, _ = io.Copy(session.proc, session.emu)
}

func (m *Manager) session(id int) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.find(id)
}

// find returns a session by ID. The caller must hold m.mu.
func (m *Manager) find(id int) *Session {
	for _, session := range m.sessions {
		if session.ID == id {
			return session
		}
	}
	return nil
}

// newActiveLocked picks the newest running session. The caller must hold m.mu.
func (m *Manager) newActiveLocked() int {
	for index := len(m.sessions) - 1; index >= 0; index-- {
		if m.sessions[index].IsRunning() {
			return m.sessions[index].ID
		}
	}
	if len(m.sessions) > 0 {
		return m.sessions[len(m.sessions)-1].ID
	}
	return 0
}

// Session is one shell attached to a pseudo-terminal.
type Session struct {
	ID      int
	Command []string
	Dir     string
	Started time.Time

	emu  *cvt.SafeEmulator
	proc pty.Session

	mu      sync.Mutex
	running bool
	closing bool
	closed  bool
	exitErr error
	tail    []byte
	cols    int
	rows    int
}

// IsRunning reports whether the process is still alive.
func (s *Session) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Info snapshots the session.
func (s *Session) Info() Info {
	s.mu.Lock()
	running, exitErr := s.running, s.exitErr
	tail := append([]byte(nil), s.tail...)
	s.mu.Unlock()
	return Info{
		ID:         s.ID,
		Command:    strings.Join(s.Command, " "),
		Dir:        s.Dir,
		Running:    running,
		ExitErr:    exitErr,
		LastOutput: lastLine(tail),
		Started:    s.Started,
	}
}

// appendTail records the newest raw output for the switcher.
func (s *Session) appendTail(data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tail = append(s.tail, data...)
	if len(s.tail) > tailLimit {
		s.tail = append([]byte(nil), s.tail[len(s.tail)-tailLimit:]...)
	}
}

// finish marks the process as exited. A deliberate close reports no error.
func (s *Session) finish(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.running = false
	if s.closing {
		s.exitErr = nil
		return
	}
	s.exitErr = err
}

// shutdown releases the pty, the emulator, and any goroutines blocked on them.
func (s *Session) shutdown() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.closing = true
	process := s.proc
	s.mu.Unlock()

	if process != nil {
		_ = process.Kill()
		_ = process.Close()
	}
	_ = s.emu.Close()
}

// DefaultShell returns the shell command for this platform.
func DefaultShell() []string {
	if runtime.GOOS == "windows" {
		if shell := strings.TrimSpace(os.Getenv("COMSPEC")); shell != "" {
			return []string{shell}
		}
		for _, candidate := range []string{"pwsh", "powershell", "cmd.exe"} {
			if path, err := exec.LookPath(candidate); err == nil {
				return []string{path}
			}
		}
		return []string{"cmd.exe"}
	}
	if shell := strings.TrimSpace(os.Getenv("SHELL")); shell != "" {
		return []string{shell}
	}
	return []string{"/bin/sh"}
}

// ShellName is the short command name shown in titles.
func ShellName(command []string) string {
	name := strings.Join(command, " ")
	if len(command) > 0 {
		name = filepath.Base(command[0])
	}
	if name == "" {
		return "shell"
	}
	return name
}

// sessionEnv builds the child environment. The pty is a real terminal, so the
// programs need a capable TERM to emit colors.
func sessionEnv() []string {
	env := os.Environ()
	for index, entry := range env {
		if strings.HasPrefix(entry, "TERM=") {
			env[index] = "TERM=xterm-256color"
			return env
		}
	}
	return append(env, "TERM=xterm-256color")
}

// lastLine returns the last non-empty line of raw terminal output, stripped of
// escape sequences and clipped for the switcher.
func lastLine(data []byte) string {
	plain := ansi.Strip(string(data))
	lines := strings.Split(plain, "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		line := strings.TrimSpace(strings.ReplaceAll(lines[index], "\r", ""))
		if line != "" {
			runes := []rune(line)
			if len(runes) > 80 {
				line = "…" + string(runes[len(runes)-79:])
			}
			return line
		}
	}
	return ""
}

func clampSize(value, fallback int) int {
	if value < 1 {
		return fallback
	}
	return value
}
