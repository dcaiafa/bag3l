package vm

import (
	"errors"
	"fmt"
	"strings"
)

// RuntimeError is the one representation of an error and of a fault: the value
// that an error type creates (NewError), the value that a catch block binds, and
// the Go error that propagates through the frames. A try statement can catch it
// if and only if it has a type (Recoverable); one with no type is a fault, which
// no clause of the program catches, and which ends the program after the defers
// of every frame it leaves have run and the iterator of every for loop it leaves
// has been closed.
type RuntimeError struct {
	// Err is the Go error: of a fault (what a builtin or the interpreter
	// returned, an injected error), or the one that a typed error wraps
	// (WrapError). It is nil for an error that NewError created.
	Err error

	Stack []FrameInfo

	// errType, detail and data are what NewError sets: the type of the error, the
	// detail that it was created with (together with the description of the type,
	// the message) and its data. WrapError sets errType and data, but not detail:
	// the message of the error it creates is the text of Err. They are zero for
	// a fault, whose errType is nil.
	errType *Type
	detail  string
	data    Value

	// injected is set by SignalError, on the errors it creates: see Injected.
	injected bool
}

var _ error = (*RuntimeError)(nil)

// NewError returns an error of type t, which a try statement can catch, with no
// stack: wrapRuntimeError captures it, and calls the OnError hook, when the error
// is first raised. A nil t is RootErrorType. detail is the part of the message
// that the type does not give, and data is any value that the error carries,
// which may be nil.
//
// A builtin returns an error of a type of its own by returning NewError(t, ...):
// the VM raises that error as it is, and not another around it (newRuntimeError).
// Any other error that a builtin returns, one that no type describes, is a fault.
func NewError(t *Type, detail string, data Value) *RuntimeError {
	if t == nil {
		t = RootErrorType
	}
	return &RuntimeError{
		errType: t,
		detail:  detail,
		data:    data,
	}
}

// WrapError returns an error of type t, which a try statement can catch, around
// the Go error err, with no stack: wrapRuntimeError captures it, and calls the
// OnError hook, when the error is first raised. A nil t is RootErrorType, and
// data is any value that the error carries, which may be nil.
//
// The message of the error is the text of err, without the description of t, and
// Unwrap returns err, so errors.Is and errors.As see through it from Go. When err
// is itself a *RuntimeError, the message is err.Message(), which leaves out its
// stack.
//
// WrapError always creates a new error, also when err is or wraps a *RuntimeError
// (one that a callback threw, or a fault): that error is replaced. The program
// sees type t, with the message of the inner error, the stack of the native that
// wrapped it, and the debugger is told again. A wrapped fault becomes catchable.
// A builtin that means to pass an error of Bag3l code through returns it as it is.
func WrapError(t *Type, err error, data Value) *RuntimeError {
	if t == nil {
		t = RootErrorType
	}
	return &RuntimeError{
		Err:     err,
		errType: t,
		data:    data,
	}
}

// Recoverable reports whether a try statement can catch the error: whether it has
// a type. An error that has none is a fault (a plain Go error that a builtin or
// the interpreter returned, an interrupt), which no clause catches, not even one
// of RootErrorType.
func (e *RuntimeError) Recoverable() bool {
	return e.errType != nil
}

// ErrType returns the type of the error: the one it was created with (NewError,
// WrapError), or nil for a fault, which no type describes.
func (e *RuntimeError) ErrType() *Type {
	return e.errType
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
// Only an error that SignalError created is marked: the fault that it makes of a
// plain error. A *RuntimeError that is given to SignalError is delivered as it
// is, and is not marked. It is a property of the error, so it holds for as long
// as the error lives. It is false for the error a native function returns
// because SignalError cancelled it (a cancelled sleep returns context.Canceled):
// that one is raised by the native function, and the injected error replaces it
// right after.
func (e *RuntimeError) Injected() bool {
	return e.injected
}

// wrapRuntimeError makes *err a *RuntimeError, creating one if it is not one,
// and returns it. A plain Go error becomes a fault, which no try statement
// catches: only an error that is or wraps a *RuntimeError keeps what that one is
// (newRuntimeError). The first time it sees an error it captures the stack of the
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
func wrapRuntimeError(vm *VM, err *error) *RuntimeError {
	if *err == nil {
		return nil
	}
	rerr := newRuntimeError(*err)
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
// trace: err itself if it is or wraps one, with the type it has or lacks,
// otherwise a new fault around err. This is where a plain Go error, which is
// what a builtin or the interpreter returns when something fails, becomes
// uncatchable: a builtin that wants its error caught returns NewError or
// WrapError.
func newRuntimeError(err error) *RuntimeError {
	var rerr *RuntimeError
	if errors.As(err, &rerr) {
		return rerr
	}
	return &RuntimeError{Err: err}
}

// newInjectedRuntimeError returns the *RuntimeError that SignalError hands to the
// program for err: err as it is when it is or wraps a *RuntimeError already, and
// otherwise a new fault, marked as injected (an interrupt is a fault: no clause
// catches it). SignalError runs on any goroutine, so this must not write to an
// error the program may be reading: it only ever writes to the one it creates.
// The VM does write to a *RuntimeError that it was given, later and on its own
// goroutine: the stack, when a coroutine raises it (see SignalError).
func newInjectedRuntimeError(err error) *RuntimeError {
	var existing *RuntimeError
	if errors.As(err, &existing) {
		return existing
	}
	return &RuntimeError{Err: err, injected: true}
}

// IsFault reports whether err is a fault: an error that no try statement can
// catch. A nil err is not one. Any other is, unless it is or wraps a *RuntimeError
// that has a type (Recoverable): the rule of newRuntimeError, which is what the VM
// makes of err when it raises it.
func IsFault(err error) bool {
	if err == nil {
		return false
	}
	var rerr *RuntimeError
	if errors.As(err, &rerr) {
		return !rerr.Recoverable()
	}
	return true
}

// CleanupError returns the error that goes on when cleanup code (a defer, the
// close of an iterator or of a reader) fails with cleanupErr while the error err
// is leaving: err, unless cleanupErr is a fault and err is not. With a nil err it
// is cleanupErr. So the error that was leaving keeps going, and the error of the
// cleanup is dropped, as Go does with the error of a deferred close, except that
// a fault is never lost to an error that a try could catch: a fault ends the
// program, and the error that a try catches would let it go on. When both are
// faults, or both have a type, the first is the one that goes on.
//
// It is the only place that decides which of the two errors goes on. Every site
// of cleanup code that runs while an error is leaving calls it (resume for a
// defer, iterNext, $close_iter, core.CloseIter, the natives that close on an error
// path, and Process.closeStdin), and none of them tests the two errors itself. The
// one exception is not cleanup code: an error with a type that a host injects
// (SignalError) replaces the error that a frame is returning, and the one that the
// handler of a for loop is about to rethrow, without going through it (see "Known
// limitations" in specs/errors.md).
func CleanupError(err, cleanupErr error) error {
	if err == nil {
		return cleanupErr
	}
	if IsFault(cleanupErr) && !IsFault(err) {
		return cleanupErr
	}
	return err
}

// Index serves the fields of an error: message, a string; type, the error type of
// the error, which is nil for a fault; and data, the data that the error was
// created with, or nil. Any other field is an error.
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
			// An untyped nil: a nil *Type in the interface would not be the nil of
			// the language.
			return nil, true, nil
		}
		return t, true, nil

	case "data":
		return e.data, true, nil

	default:
		return nil, false, fmt.Errorf("RuntimeError does not have field %v", name)
	}
}

func (e *RuntimeError) SetIndex(k, value Value) error {
	return fmt.Errorf("RuntimeError is read-only")
}

func (e *RuntimeError) String() string { return e.Error() }
func (e *RuntimeError) Traits() Traits { return TraitNone }

// Type returns the error type of the error, and for a fault, which has none, an
// internal type. ErrType tells the two apart.
func (e *RuntimeError) Type() *Type {
	if e.errType == nil {
		return faultType
	}
	return e.errType
}

// Message returns the message of the error, without the stack. When Err is set it
// is the text of Err, without the stack of a *RuntimeError that Err is or wraps
// (messageOf). For an error that a type created (NewError) it is the description
// of the type and the detail joined by ": ", leaving out whichever is empty, and
// "<no message>" when both are. An error with none of these has the message
// "<no message>".
func (e *RuntimeError) Message() string {
	switch {
	case e.Err != nil:
		return messageOf(e.Err)
	case e.errType != nil:
		return joinMessage(e.errType.Desc(), e.detail)
	default:
		return "<no message>"
	}
}

// messageOf returns the text of err as the message of the error that wraps it:
// err.Error(), without the stack of a *RuntimeError that err is or wraps. The
// Error() of a *RuntimeError ends with its stack, which is not part of a message.
// So the message of WrapError(t, inner, nil) is that of inner, and the message of
// WrapError(t, fmt.Errorf("reading: %w", inner), nil) is "reading: " and that of
// inner.
func messageOf(err error) string {
	var inner *RuntimeError
	if !errors.As(err, &inner) {
		return err.Error()
	}
	if err == error(inner) {
		return inner.Message()
	}
	// err wraps inner, so the text of err has the text of inner in it, with the
	// stack. A wrapper that does not show the text of inner as it is keeps its
	// own text.
	return strings.Replace(err.Error(), inner.Error(), inner.Message(), 1)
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
// exceeds the maximum call depth. It is a plain error, so a fault: try/catch
// cannot catch it.
var ErrStackOverflow = errors.New("stack overflow")

// ErrIteratorRunning is returned when an iterator is resumed or closed while
// its body is running: from inside that body, or from another coroutine while
// the body is blocked. It is a plain error, so a fault: try/catch cannot catch
// it.
var ErrIteratorRunning = errors.New("iterator is already running")
