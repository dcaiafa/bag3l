package dapserver

import (
	"context"
	"io"
	"net"
	"runtime/debug"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
)

// Engine is what the server uses of the debugger engine, and nothing more, so
// that a test can fake it and the engine can grow without the server noticing.
// *debugger.Engine implements it.
//
// None of the methods waits for the program to run or to stop: the server calls
// them from the goroutines that read a client and that deliver events, and a
// call that waited for the program could keep it from seeing a disconnect.
type Engine interface {
	// Start lets the program run: the answer to configurationDone, and, for a
	// client that goes away cleanly, to a program that never started. It returns
	// debugger.ErrAlreadyStarted when it was called before, and
	// debugger.ErrExited after the program has exited.
	Start(opts debugger.StartOptions) error

	// Continue resumes a stopped program, and returns debugger.ErrNotStopped when
	// there is nothing to resume.
	Continue() error

	// Terminate ends the program (disconnect with terminateDebuggee, terminate).
	Terminate() error

	// State is the state of the program, for bag3l/status.
	State() debugger.State

	// CurrentStop describes the stop the user sees, while there is one.
	CurrentStop() (debugger.StopInfo, bool)
}

var _ Engine = (*debugger.Engine)(nil)

// ProgramInfo describes the program being debugged, for bag3l/status. The server
// does not interpret any of it.
type ProgramInfo struct {
	// Path is the program, as the debuggee was given it on its command line.
	Path string

	// Args are the arguments of the program.
	Args []string

	// WorkDir is the working directory of the debuggee. If it is empty the server
	// asks the operating system when bag3l/status is called, so that a program
	// that changes directory is reported where it is.
	WorkDir string

	// VMVersion is the version of the Bag3l VM. If it is empty the server uses the
	// version of the main module in the build information of the binary, or
	// "devel" when there is none (a binary built from a working tree, or a test).
	VMVersion string
}

// Config is the input of New. It is not retained: New copies what it needs.
type Config struct {
	// Engine is the debugger engine. Required.
	Engine Engine

	// Addr is where to listen, as the user typed it after --debug-listen: see
	// ParseAddress for the forms. New opens the listener, so that an error shows up
	// before the program runs. Exactly one of Addr and Listener is required.
	Addr string

	// Listener is a listener that is already open, for tests (an in-memory
	// listener, so that the timers of the server run in a testing/synctest
	// bubble). If New succeeds the server owns it, and closes it in Close; if New
	// fails, it is still the caller's. The non-loopback warning is given only for a
	// TCP listener.
	Listener net.Listener

	// TokenFile is the path of the file that has the session token
	// (--debug-token-file): see the rules in the package documentation. If it is
	// empty the server generates the token, and prints it in the startup line.
	// The token is never printed when it comes from a file.
	TokenFile string

	// Events delivers the engine's events to the server: see EventSink. If it is
	// nil the server is not told of events, and forwards none (a server over a
	// fake engine that a test drives by hand).
	Events *EventSink

	// Program is what bag3l/status says of the program.
	Program ProgramInfo

	// Stderr receives the startup line, the warning for a non-loopback address
	// and one line for each failed authentication attempt. If it is nil they are
	// discarded. Writes are serialized, and every line is one Write.
	Stderr io.Writer

	// Logf receives the internal errors that cannot be returned to anyone: a
	// handler or a hook that panicked, a failed accept. It may be called from any
	// goroutine. If it is nil they are discarded.
	Logf func(format string, args ...any)

	// Sleep waits for d, or until ctx is done, whichever comes first. The server
	// calls it for the pause after a failed authentication attempt, and for the
	// back-off after a failed accept. It is a seam for tests that use real
	// sockets, whose timers a testing/synctest bubble does not control: they
	// observe the pause and release it without waiting. If it is nil the server
	// waits on a timer.
	Sleep func(ctx context.Context, d time.Duration)
}

// defaultVMVersion is the version the server reports when ProgramInfo does not
// say: the version of the main module, or "devel".
func defaultVMVersion() string {
	info, ok := debug.ReadBuildInfo()
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}

// sleepFor is the default Config.Sleep.
func sleepFor(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}
