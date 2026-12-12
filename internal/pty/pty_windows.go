//go:build windows

package pty

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/UserExistsError/conpty"
)

var available = conpty.IsConPtyAvailable()

// Start runs the command on a new ConPTY pseudo-console.
func Start(spec Spec) (Session, error) {
	if len(spec.Command) == 0 {
		return nil, errors.New("pty: empty command")
	}
	options := []conpty.ConPtyOption{
		conpty.ConPtyDimensions(clamp(spec.Size.Cols, 80), clamp(spec.Size.Rows, 24)),
	}
	if spec.Dir != "" {
		options = append(options, conpty.ConPtyWorkDir(spec.Dir))
	}
	if spec.Env != nil {
		options = append(options, conpty.ConPtyEnv(spec.Env))
	}
	console, err := conpty.Start(quoteCommand(spec.Command), options...)
	if err != nil {
		return nil, err
	}
	return &windowsSession{console: console}, nil
}

// windowsSession adapts a ConPTY pseudo-console to Session.
type windowsSession struct {
	console   *conpty.ConPty
	closeOnce sync.Once
	closeErr  error
}

func (s *windowsSession) Read(p []byte) (int, error) {
	return s.console.Read(p)
}

func (s *windowsSession) Write(p []byte) (int, error) {
	return s.console.Write(p)
}

func (s *windowsSession) Resize(size Size) error {
	return s.console.Resize(clamp(size.Cols, 80), clamp(size.Rows, 24))
}

func (s *windowsSession) Pid() int {
	return s.console.Pid()
}

func (s *windowsSession) Wait() error {
	code, err := s.console.Wait(context.Background())
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("process exited with code %d", code)
	}
	return nil
}

func (s *windowsSession) Kill() error {
	process, err := os.FindProcess(s.console.Pid())
	if err != nil {
		return err
	}
	return process.Kill()
}

func (s *windowsSession) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.console.Close()
	})
	return s.closeErr
}

func clamp(value, fallback int) int {
	if value < 1 {
		return fallback
	}
	return value
}

// quoteCommand joins argv into one Windows command line. Arguments that would
// otherwise be split are quoted with the backslash rules CommandLineToArgvW
// uses, so paths with spaces survive.
func quoteCommand(argv []string) string {
	quoted := make([]string, 0, len(argv))
	for _, argument := range argv {
		quoted = append(quoted, quoteWindowsArg(argument))
	}
	return strings.Join(quoted, " ")
}

func quoteWindowsArg(argument string) string {
	if argument != "" && !strings.ContainsAny(argument, " \t\n\v\"") {
		return argument
	}
	var builder strings.Builder
	builder.WriteByte('"')
	backslashes := 0
	for _, char := range argument {
		switch char {
		case '\\':
			backslashes++
		case '"':
			builder.WriteString(strings.Repeat("\\", backslashes*2+1))
			builder.WriteRune(char)
			backslashes = 0
		default:
			builder.WriteString(strings.Repeat("\\", backslashes))
			builder.WriteRune(char)
			backslashes = 0
		}
	}
	builder.WriteString(strings.Repeat("\\", backslashes*2))
	builder.WriteByte('"')
	return builder.String()
}
