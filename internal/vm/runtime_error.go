package vm

import (
	"errors"
	"fmt"
	"strings"
)

type NonRecoverableError struct {
	wrapped error
}

func (e *NonRecoverableError) Error() string {
	return e.wrapped.Error()
}

func (e *NonRecoverableError) Unwrap() error {
	return e.wrapped
}

func MakeNonRecoverableError(err error) error {
	return &NonRecoverableError{wrapped: err}
}

type RuntimeError struct {
	Err         error
	ErrValue    Value
	Stack       []FrameInfo
	Recoverable bool

	// injected is set by SignalError, on the errors it creates: see Injected.
	injected bool
}

var _ error = (*RuntimeError)(nil)

// Injected reports whether the error was injected into the program from outside,
// by SignalError (an interrupt, a debugger terminating the program), rather than
// raised by the program itself. A debugger uses it in Debugger.OnError to tell
// the two apart: the hook is called for an injected error like for any other,
// when the interpreter raises it, but it is not a fault of the program.
//
// It is a property of the error, so it holds for as long as the error lives: a
// program that catches an injected error and rethrows it still has the same one.
// It is false for the error a native function returns because SignalError
// cancelled it (a cancelled sleep returns context.Canceled): that one is raised
// by the native function, and the injected error replaces it right after.
func (e *RuntimeError) Injected() bool {
	return e.injected
}

// wrapRuntimeError makes *err a *RuntimeError, creating one if it is not one,
// and returns it. The first time it sees an error it captures the stack of the
// running coroutine, which is where the error was raised: the error is raised
// here, and not where it travels afterwards, so that is also when a debugger is
// told (Debugger.OnError). Every later wrap of the same error, as it propagates
// from frame to frame, through native functions, iterators and catch blocks that
// rethrow it, finds the stack set and does nothing more.
//
// It runs before the frames of the error are unwound and before defers run, so
// the hook sees the failing frame, its locals and its operand stack as the failing
// instruction left them. Each call site must therefore call it before it does
// anything that can run Bag3l code, closing an iterator included.
//
// The hook is not called while a debugger evaluation runs (DebugEvaluating): an
// error stop is disabled for it. The stack is captured all the same.
func wrapRuntimeError(vm *VM, err *error, recoverable bool) *RuntimeError {
	if *err == nil {
		return nil
	}
	rerr := newRuntimeError(*err, recoverable)
	*err = rerr
	if rerr.Stack == nil {
		rerr.Stack = vm.GetStackInfo()
		if vm.dbg != nil && !vm.DebugEvaluating() {
			vm.dbg.OnError(vm, rerr)
		}
	}
	return rerr
}

// newRuntimeError returns the *RuntimeError for err, without capturing a stack
// trace: err itself if it is or wraps one, otherwise a new one around err.
// recoverable is the recoverability of a new one, except that an err that wraps
// a *NonRecoverableError is never recoverable.
func newRuntimeError(err error, recoverable bool) *RuntimeError {
	var rerr *RuntimeError
	if errors.As(err, &rerr) {
		return rerr
	}
	rerr = &RuntimeError{
		Err:         err,
		Recoverable: recoverable,
	}
	// A base NonRecoverableError error overrides `recoverable`.
	var nre *NonRecoverableError
	if errors.As(err, &nre) {
		rerr.Recoverable = false
	}
	return rerr
}

// newInjectedRuntimeError returns the *RuntimeError that SignalError hands to the
// program for err: a new recoverable one, marked as injected, unless err is or
// wraps a *RuntimeError already, which is then returned as it is. SignalError
// runs on any goroutine, so it must not write to an error the program may be
// reading.
func newInjectedRuntimeError(err error) *RuntimeError {
	var existing *RuntimeError
	if errors.As(err, &existing) {
		return existing
	}
	rerr := newRuntimeError(err, true /* recoverable */)
	rerr.injected = true
	return rerr
}

func (e *RuntimeError) Index(k Value) (Value, bool, error) {
	k, ok := k.(String)
	if !ok {
		return nil, false, fmt.Errorf("RuntimeError does not have field %v", k)
	}

	switch k.String() {
	case "error":
		errValue := e.ErrValue
		if errValue == nil {
			errValue = NewString(e.Err.Error())
		}
		return errValue, true, nil

	default:
		return nil, false, fmt.Errorf("RuntimeError does not have field %v", k)
	}
}

func (e *RuntimeError) SetIndex(k, value Value) error {
	return fmt.Errorf("RuntimeError is read-only")
}

func (e *RuntimeError) String() string { return e.Error() }
func (e *RuntimeError) Type() string   { return "error" }
func (e *RuntimeError) Traits() Traits { return TraitNone }

func (e *RuntimeError) Message() string {
	if e.Err != nil {
		return e.Err.Error()
	} else if e.ErrValue != nil {
		return e.ErrValue.String()
	} else {
		return "<no message>"
	}
}

func (e *RuntimeError) Error() string {
	str := strings.Builder{}
	str.WriteString(e.Message())

	// Elide the middle of very deep stacks (e.g. runaway recursion).
	const maxShown = 20
	for i, f := range e.Stack {
		if len(e.Stack) > maxShown && i == maxShown/2 {
			fmt.Fprintf(&str, "\n ... %v frames omitted ...", len(e.Stack)-maxShown)
		}
		if len(e.Stack) > maxShown && i >= maxShown/2 && i < len(e.Stack)-maxShown/2 {
			continue
		}
		fmt.Fprintf(&str, "\n %v", f.String())
	}

	return str.String()
}

func (e *RuntimeError) Unwrap() error {
	return e.Err
}

var ErrCannotCallNil = errors.New("cannot evaluate function call because target is nil")
var ErrIsNotIterable = errors.New("is not iterable")
var ErrIsNotReadable = errors.New("is not readable")
var ErrDivideByZero = errors.New("divide by zero")

// ErrStackOverflow is returned when a coroutine exhausts its operand stack or
// exceeds the maximum call depth. It cannot be caught by try/catch.
var ErrStackOverflow = MakeNonRecoverableError(errors.New("stack overflow"))

// ErrIteratorRunning is returned when an iterator is resumed or closed while
// its body is running: from inside that body, or from another coroutine while
// the body is blocked. It cannot be caught by try/catch.
var ErrIteratorRunning = MakeNonRecoverableError(errors.New("iterator is already running"))
