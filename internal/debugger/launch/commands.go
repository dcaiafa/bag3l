package launch

import (
	"context"
	"errors"
	"fmt"
	"syscall"
)

// This file is what a Launcher does for the commands of launch mode: restart, signal and
// stdin (specs/debugger.md section 15). A *Launcher is the Launch of internal/debugger/cmds.

var errClosed = errors.New("the launcher is closed")

// Restart ends the debuggee, starts the program again with the same arguments, attaches
// the session to the new debuggee, which sends it the breakpoints and the error filters
// (Session.Reattach), and starts the program (Session.Start), with a stop at the entry if
// Config.StopOnEntry says so. The old debuggee is killed, and what it wrote has been delivered when the new
// one is started. If the new one ends before the session can attach to it (the file has
// an error now), the error is an *ExitError, and the session is as it was, with a
// connection that has ended; restart can be tried again.
//
// A breakpoint that cannot be set in the new debuggee does not stop the program from
// starting: the breakpoint is listed as not verified, and the error says so.
func (l *Launcher) Restart(ctx context.Context) error {
	l.life.Lock()
	defer l.life.Unlock()
	l.mu.Lock()
	closed := l.closed
	l.mu.Unlock()
	if closed {
		return errClosed
	}

	l.current().End(0)
	conn, err := l.launch(ctx)
	if err != nil {
		return err
	}
	attachErr := l.sess.Reattach(ctx, conn)
	if attachErr != nil && l.sess.Conn() != conn {
		// It is not attached: the sources of the new debuggee could not be listed, or the
		// session was closed meanwhile. The connection is the caller's then.
		_ = conn.Close()
		l.current().End(0)
		return fmt.Errorf("attaching the session to the new debuggee: %w", attachErr)
	}
	err = l.sess.Start(ctx)
	if err != nil {
		return fmt.Errorf("starting the program again: %w", err)
	}
	if attachErr != nil {
		return fmt.Errorf("the program was started again, but %w", attachErr)
	}
	return nil
}

// Signal sends SIGINT or SIGTERM to the process group of the debuggee: the process and
// what it has started that is still in the group. They are the signals that make the
// debuggee end its program, as they do for a program that is not debugged.
func (l *Launcher) Signal(ctx context.Context, name string) error {
	var sig syscall.Signal
	switch name {
	case "SIGINT":
		sig = syscall.SIGINT
	case "SIGTERM":
		sig = syscall.SIGTERM
	default:
		return fmt.Errorf("%s cannot be sent: only SIGINT and SIGTERM can", name)
	}
	return l.current().Signal(sig)
}

// Stdin writes text to the standard input of the debuggee. It fails if that is a file
// (Config.StdinFile), and if the debuggee has ended. A write that waits, because the
// program does not read its input and the pipe is full, ends when ctx does.
func (l *Launcher) Stdin(ctx context.Context, text string) error {
	return l.current().WriteStdin(ctx, text)
}
