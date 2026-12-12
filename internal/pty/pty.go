// Package pty starts pseudo-terminal sessions so interactive programs can run
// inside the TUI. The Unix backend uses a kernel pty; the Windows backend uses
// ConPTY.
package pty

import "io"

// Size is a terminal size in cells.
type Size struct {
	Cols int
	Rows int
}

// Spec describes one process to start on a pseudo-terminal.
type Spec struct {
	// Command is the argv to run. It must not be empty.
	Command []string
	// Dir is the working directory. Empty means the current directory.
	Dir string
	// Env is the complete environment. Nil inherits the parent environment.
	Env []string
	// Size is the initial terminal size.
	Size Size
}

// Session is one running process attached to a pseudo-terminal. Reads return
// program output; writes go to program input.
type Session interface {
	io.ReadWriteCloser
	// Resize changes the terminal size.
	Resize(size Size) error
	// Pid reports the process ID.
	Pid() int
	// Wait blocks until the process exits and reports its error, if any.
	Wait() error
	// Kill terminates the process.
	Kill() error
}

// Available reports whether the platform can start pseudo-terminals.
func Available() bool {
	return available
}
