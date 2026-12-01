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

// RuntimeError is the one representation of an error: the value that an error
// type creates (NewError), the value that a catch block binds, and the Go error
// that propagates through the frames.
type RuntimeError struct {
	// Err is the Go error of a builtin, of a fault or of an injected error. It is
	// nil for an error that a type created.
	Err error

	// ErrValue is the value that throw was given, when that was not an error: a
	// string, which also becomes the detail of an error of type RootErrorType, or
	// any other value, which is wrapped as it is. It is the field "error" of the
	// error, which is the message when ErrValue is nil.
	//
	// Interim: it goes, with the field "error", when throw stops accepting a value
	// that is neither an error nor a string (docs/errors.md, section 3.3).
	ErrValue Value

	Stack       []FrameInfo
	Recoverable bool

	// errType, detail and data are what NewError sets: the type of the error, the
	// detail that it was created with (together with the description of the type,
	// the message) and its data. They are zero for any other error.
	errType *ErrorType
	detail  string
	data    Value

	// injected is set by SignalError, on the errors it creates: see Injected.
	injected bool
}

var _ error = (*RuntimeError)(nil)

// NewError returns a recoverable error of type t, with no stack: wrapRuntimeError
// captures it, and calls the OnError hook, when the error is first raised. A nil
// t is RootErrorType. detail is the part of the message that the type does not
// give, and data is any value that the error carries, which may be nil.
//
// A builtin returns an error of a type of its own by returning NewError(t, ...):
// the VM raises that error as it is, and not another around it (newRuntimeError).
func NewError(t *ErrorType, detail string, data Value) *RuntimeError {
	if t == nil {
		t = RootErrorType
	}
	return &RuntimeError{
		Recoverable: true,
		errType:     t,
		detail:      detail,
		data:        data,
	}
}

// ErrType returns the type of the error: the one it was created with, or
// RootErrorType for any other recoverable error (what a builtin returns, an
// injected error), or nil for a non-recoverable one, which no type describes.
func (e *RuntimeError) ErrType() *ErrorType {
	switch {
	case e.errType != nil:
		return e.errType
	case e.Recoverable:
		return RootErrorType
	default:
		return nil
	}
}

// Data returns the data that the error was created with, nil if it has none.
func (e *RuntimeError) Data() Value {
	return e.data
}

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
// error stop is disabled for it. The stack is captured all the same, but on a
// copy of the error. The error may be a value that the program holds and has not
// thrown yet (T("detail") creates an error without throwing it), and the stack
// that an evaluation gave it would stay: when the program threw it later, it
// would keep the trace of the evaluation and the debugger would not be told.
func wrapRuntimeError(vm *VM, err *error, recoverable bool) *RuntimeError {
	if *err == nil {
		return nil
	}
	rerr := newRuntimeError(*err, recoverable)
	if rerr.Stack == nil && vm.DebugEvaluating() {
		raised := *rerr
		rerr = &raised
	}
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

// Index serves the fields of an error: message, a string; type, the ErrorType of
// the error, which is nil for a non-recoverable one; data, the data that the error
// was created with, or nil; and, until throw becomes strict, error. Any other
// field is an error.
func (e *RuntimeError) Index(k Value) (Value, bool, error) {
	name, ok := k.(String)
	if !ok {
		return nil, false, fmt.Errorf("RuntimeError does not have field %v", ToString(k))
	}

	switch name.String() {
	case "message":
		return NewString(e.Message()), true, nil

	case "type":
		t := e.ErrType()
		if t == nil {
			// An untyped nil: a nil *ErrorType in the interface would not be the
			// nil of the language.
			return nil, true, nil
		}
		return t, true, nil

	case "data":
		return e.data, true, nil

	case "error":
		// Interim: the value that throw was given, or the message of the error.
		errValue := e.ErrValue
		if errValue == nil {
			errValue = NewString(e.Message())
		}
		return errValue, true, nil

	default:
		return nil, false, fmt.Errorf("RuntimeError does not have field %v", name)
	}
}

func (e *RuntimeError) SetIndex(k, value Value) error {
	return fmt.Errorf("RuntimeError is read-only")
}

func (e *RuntimeError) String() string { return e.Error() }
func (e *RuntimeError) Type() string   { return "error" }
func (e *RuntimeError) Traits() Traits { return TraitNone }

// Message returns the message of the error, without the stack. For an error that
// a type created it is the description of the type and the detail joined by ": ",
// leaving out whichever is empty, and "<no message>" when both are. For any other
// error it is the text of Err or, if the error has none, the thrown ErrValue.
func (e *RuntimeError) Message() string {
	switch {
	case e.errType != nil:
		return joinMessage(e.errType.desc, e.detail)
	case e.Err != nil:
		return e.Err.Error()
	case e.ErrValue != nil:
		return e.ErrValue.String()
	default:
		return "<no message>"
	}
}

// joinMessage returns the message of an error whose type has the description desc
// and that was created with the detail detail.
func joinMessage(desc, detail string) string {
	switch {
	case desc == "" && detail == "":
		return "<no message>"
	case desc == "":
		return detail
	case detail == "":
		return desc
	default:
		return desc + ": " + detail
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
