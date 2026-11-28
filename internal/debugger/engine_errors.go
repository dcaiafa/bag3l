package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// The errors of the engine's methods. Test for them with errors.Is: they may be
// wrapped.
var (
	// ErrInvalidConfig is returned by New for a Config that cannot be used.
	ErrInvalidConfig = errors.New("debugger: invalid configuration")

	// ErrNotStarted is returned by an operation that needs the program to have
	// started: the VM has not been run yet (state Created), or it is parked at the
	// start gate, before its first instruction (state Waiting). Start is what opens
	// the gate.
	ErrNotStarted = errors.New("debugger: the program has not started")

	// ErrNotStopped is returned by an operation that needs the program to be
	// stopped (Continue, WhileStopped) when it is running, or is being stopped but
	// has not stopped yet.
	ErrNotStopped = errors.New("debugger: the program is not stopped")

	// ErrExited is returned by an operation that cannot be done once VM.Run has
	// returned: Continue, Pause and Start.
	ErrExited = errors.New("debugger: the program has exited")

	// ErrAlreadyStarted is returned by Start when it has been called before.
	ErrAlreadyStarted = errors.New("debugger: Start was already called")

	// ErrTerminating is returned by Pause once Terminate has been called: nothing
	// is gained by stopping a program that is being ended.
	ErrTerminating = errors.New("debugger: the program is being terminated")

	// ErrReentrant is returned when a method that waits for the stopped world is
	// called from the goroutine that the wait depends on: from inside the function
	// that AtSafepoint or WhileStopped is running, which runs on the goroutine that
	// owns the stop, or, for Wait, from the event handler. The call would deadlock,
	// so it fails instead. It is a detection that costs a little, made where it
	// can matter: it does not cover every way to call the engine from a place it
	// must not be called from (a VM hook, in particular, is not detected).
	ErrReentrant = errors.New("debugger: called from the goroutine that the call would wait for")

	// ErrTerminated is the error that Terminate injects into the program with
	// VM.SignalError. Run returns it, wrapped, so Exited.Err satisfies
	// errors.Is(err, ErrTerminated) when Terminate ended the program.
	//
	// It is not recoverable: a try/catch of the program does not catch it, since a
	// program that could swallow the termination could not be terminated. Its defers
	// do run as it unwinds.
	ErrTerminated = vm.MakeNonRecoverableError(errors.New("terminated by the debugger"))

	errNilFunc = errors.New("debugger: nil function")
)

// PanicError is the error that AtSafepoint and WhileStopped return when the
// function they ran panicked. The panic is recovered, the engine is left
// consistent and the world is resumed or kept stopped as if the function had
// returned.
type PanicError struct {
	// Value is what the function passed to panic.
	Value any

	// Stack is the stack of the goroutine that panicked, from debug.Stack.
	Stack []byte
}

func (e *PanicError) Error() string {
	return fmt.Sprintf("debugger: the function panicked: %v", e.Value)
}
