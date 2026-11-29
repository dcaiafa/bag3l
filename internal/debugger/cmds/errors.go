package cmds

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

var (
	// ErrNotAvailableYet is wrapped by the error of a command that the debugger does
	// not implement yet: the globals of a package that is not the selected frame's.
	ErrNotAvailableYet = errors.New("not available yet")

	// ErrNotWatchable is wrapped by the error of watch for a location that the debuggee
	// says cannot be watched: a function, an expression that is not a variable, an
	// element or an entry, a local of a generator. The text says why.
	ErrNotWatchable = errors.New("the location cannot be watched")

	// ErrNoSuchDisplay is wrapped by the error of undisplay with the number of a display
	// expression that there is none of.
	ErrNoSuchDisplay = errors.New("no such display")

	// ErrLaunchOnly is wrapped by the error of a command that only works when the
	// debugger launched the debuggee (restart, signal, stdin), when the executor has
	// no Launch.
	ErrLaunchOnly = errors.New("only available in launch mode")

	// ErrAttachOnly is wrapped by the error of a command that only works when the
	// debugger attached to the debuggee (reconnect), when the executor has no Reconnect.
	ErrAttachOnly = errors.New("only available in attach mode")

	// ErrTUIOnly is wrapped by the error of a command that is about what the TUI shows
	// (layout, focus): line mode, which has nothing to lay out or to focus, gets it
	// from the executor, and the TUI does these itself.
	ErrTUIOnly = errors.New("only available in the TUI")

	// errStopNotFetched is the error of a command that needs the stack of the stop
	// when the stop has been announced and the stack is not in the session: it is
	// still being fetched, or it could not be.
	errStopNotFetched = errors.New("the stack of the stop is not available (it is still being fetched, or could not be)")
)

// Error is the error of a command that failed. Command is its canonical name, and
// Err the cause, which a front end tells apart with errors.Is: the classes of the
// client (client.ErrNotStopped when the command needs a stop and the program runs,
// client.ErrNotStarted, client.ErrExited, client.ErrConnectionLost and
// client.ErrClosed when there is no connection, client.ErrNoSuchFrame,
// client.ErrNoSuchCoroutine, client.ErrNoSuchBreakpoint), ErrNoSuchDisplay,
// ErrNotAvailableYet, ErrNotWatchable (watch), ErrLaunchOnly, ErrAttachOnly, ErrTUIOnly, and
// context.Canceled or context.DeadlineExceeded when the context of the command ended: a
// wait that was cancelled is no failure of the session, which is as it was and can be used
// at once. The commands that evaluate an expression (print, set, whatis, display, and
// watch, which evaluates the container of an element) also fail with the classes of an
// evaluation, client.ErrEvalCompile, client.ErrEvalRuntime and the
// others of the client, and client.ErrStale if the program ran meanwhile.
type Error struct {
	Command string
	Err     error
}

func (e *Error) Error() string {
	return e.Command + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error {
	return e.Err
}

// causeError is a cause with its own text, which is also one of the classes of error
// of the client.
type causeError struct {
	text  string
	class error
}

func (e *causeError) Error() string { return e.text }
func (e *causeError) Unwrap() error { return e.class }

// stateCause is the cause of a command that the run state does not allow: the
// program runs (the running-state rule of spec 14), or has not started, or has
// exited, or there is no connection. It is never nil.
func stateCause(st client.RunState) error {
	switch st.Kind {
	case client.StateRunning:
		return &causeError{`the program is running; "pause" stops it`, client.ErrNotStopped}
	case client.StateNotStarted:
		return &causeError{"the program has not started", client.ErrNotStarted}
	case client.StateExited:
		return &causeError{fmt.Sprintf("the program has exited with code %d", st.ExitCode), client.ErrExited}
	case client.StateDisconnected:
		return &causeError{"not connected to the debuggee: " + st.Err.Error(), st.Err}
	default:
		return errors.New("the program is stopped")
	}
}

// failure is the error of the command for an error of one of its operations. The
// errors that the session makes for the state it was in are made again from the state
// as it is now, which says the same in the words of this package.
func failure(command string, err error) error {
	var typed *Error
	if errors.As(err, &typed) {
		return err
	}
	var state *client.StateError
	if errors.As(err, &state) {
		err = stateCause(state.State)
	}
	return &Error{Command: command, Err: err}
}
