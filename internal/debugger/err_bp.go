package debugger

import (
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the error breakpoints of the engine (specs/debugger.md, section 9.4): the
// three filters that say which errors of the program stop it, and the description of the
// error that a stop is at. The hook that makes the stop is in err_bp_hook.go, and $error,
// which gives the error to expressions and to the Locals scope, is in err_bp_vars.go.
//
// # The filters
//
// An error is raised once, where the program makes it: a throw, an instruction that
// fails (a division by zero, a call of nil), a native function that returns an error.
// The VM tells the engine at that moment (OnError), before any frame is popped and
// before any defer runs, and the engine decides from the error whether the program stops
// there. Three filters, independent of each other, say which errors do:
//
//	runtime   the error is not recoverable (vm.RuntimeError.Recoverable() is false): a
//	          fault that no try/catch can catch, such as a nil dereference, a division
//	          by zero, a stack overflow, an operation on the wrong type, a builtin used
//	          wrongly, an interrupt, or any plain error that a native function returns
//	uncaught  the error is recoverable, and no try block of the program will catch it
//	          (vm.VM.DebugWillCatch): a throw, or an error that a native function
//	          returns, that is going to leave its coroutine
//	throw     the error is recoverable, caught or not
//
// So an error that cannot be caught is for runtime alone, one that will be caught is for
// throw alone, and one that will not is for uncaught and throw both. When both are on
// and it would stop at the same error, the stop is reported for uncaught, the more
// specific of the two: ErrorInfo.Filter is the filter that stopped the program.
//
// "Will be caught" is the VM's prediction at the raise site (VM.DebugWillCatch): exact
// for a call stack of Bag3l code, and best effort across native functions, which can
// swallow an error or replace it. Only the try blocks of the coroutine that raised the
// error count. A try block whose catch block rethrows the error still catches it, as far
// as the prediction goes: the rethrow is the same error, which is not raised again (see
// "What does not stop").
//
// The filters are state of the engine, all off when it is created. SetErrorFilters
// replaces the set, and ErrorFilters reads it. Neither waits for the program, so they can
// be called in any state (before the program starts, at the start gate, while it runs,
// while it is stopped, after it has exited) and from any goroutine, and the set that was
// set last is the one that the next error is judged by. ClearBreakpoints turns them all
// off with the breakpoints of every other kind, which is what a debugger that detaches
// calls (spec 5): the program that goes on must not stop at an error with no debugger
// left to resume it.
//
// # The stop
//
// The program stops at the raise site, for the coroutine that raised the error: the stop
// has the reason StopException and the id of that coroutine, and StopInfo.Error says what
// error it is and which filter stopped it. Nothing is unwound yet: the frames of the
// coroutine, and their locals and operand stacks, are as the failing instruction left
// them, and Frames, Scopes and Evaluate work on them as at any stop. For an error that a
// native function returned the native frame is still the innermost, with the function
// that called it right below (spec 7.3). The frames of the coroutine are the raise-site
// stack that a client shows for the error.
//
// Continuing resumes the program exactly where the VM was: the error unwinds the frames,
// runs the defers and is caught or not as it would have been with no debugger attached.
// The engine only watches the error go by.
//
// $error is the error, as the program's catch block would get it (err_bp_vars.go).
//
// # What does not stop
//
//   - An error injected from outside (vm.RuntimeError.Injected), which is how Terminate
//     ends the program, and any error that is raised once Terminate has been called: the
//     cancellation error that a native function returns first when it is woken up, or
//     the error a defer raises as the program unwinds. The termination is not a fault of
//     the program, and nobody would resume the stop (Engine.terminating).
//   - An error raised by an expression that the debugger evaluates (spec 11.2): the VM
//     does not call the hook then, and the engine would not stop a program that is
//     stopped already.
//   - An error that is raised again as it passes through a catch block that rethrows it
//     (`catch e { throw e }`), a native function that returns it, or the frames it
//     unwinds: it is the same error, and the VM calls the hook once for an error. A new
//     error is a new raise: `throw e.message`, or an error raised in a catch block or in a
//     defer, is judged by the filters like any other, and may stop the program again.

// ErrorFilter is one of the three filters of the error breakpoints (spec 9.4). The
// constants are the valid values; the zero value is none of them.
type ErrorFilter int

const (
	// FilterRuntime stops at the errors that no try/catch can catch.
	FilterRuntime ErrorFilter = iota + 1

	// FilterUncaught stops at the errors that a try/catch could catch, and that no
	// try block of the program will.
	FilterUncaught

	// FilterThrow stops at every error that a try/catch could catch, caught or not.
	FilterThrow
)

// errorFilters lists the filters in the order that ErrorFilters reports them.
var errorFilters = [...]ErrorFilter{FilterRuntime, FilterUncaught, FilterThrow}

// ErrInvalidErrorFilter is returned by SetErrorFilters for a value that is not one of the
// filters. It is wrapped with the value, so test for it with errors.Is.
var ErrInvalidErrorFilter = errors.New("debugger: invalid error filter")

// String returns the id of the filter in the protocol (spec 13.2): "runtime", "uncaught"
// or "throw".
func (f ErrorFilter) String() string {
	switch f {
	case FilterRuntime:
		return "runtime"
	case FilterUncaught:
		return "uncaught"
	case FilterThrow:
		return "throw"
	default:
		return fmt.Sprintf("ErrorFilter(%d)", int(f))
	}
}

// ParseErrorFilter returns the filter that has the id, as String gives it, and false for
// an id that is none of them.
func ParseErrorFilter(id string) (ErrorFilter, bool) {
	for _, f := range errorFilters {
		if f.String() == id {
			return f, true
		}
	}
	return 0, false
}

// Valid reports whether f is one of the three filters.
func (f ErrorFilter) Valid() bool {
	return f >= FilterRuntime && f <= FilterThrow
}

// errorFilterSet is a set of filters, one bit for each.
type errorFilterSet uint32

// Has reports whether f is in the set.
func (s errorFilterSet) Has(f ErrorFilter) bool {
	return f.Valid() && s&(1<<uint(f)) != 0
}

// With returns the set with f added. f must be valid.
func (s errorFilterSet) With(f ErrorFilter) errorFilterSet {
	return s | 1<<uint(f)
}

// errorBreakpoints is what the engine keeps for the error breakpoints: the filters that
// are on. They are read by the hook, on the VM's goroutine, at every error the program
// raises, and written by any goroutine, so they are an atomic and need no lock. The zero
// value has every filter off.
type errorBreakpoints struct {
	on atomic.Uint32
}

// Filters returns the filters that are on.
func (b *errorBreakpoints) Filters() errorFilterSet {
	return errorFilterSet(b.on.Load())
}

// Set makes s the filters that are on.
func (b *errorBreakpoints) Set(s errorFilterSet) {
	b.on.Store(uint32(s))
}

// Clear turns every filter off.
func (b *errorBreakpoints) Clear() {
	b.on.Store(0)
}

// SetErrorFilters makes filters the error filters that are on, and every other one off:
// it replaces the set, as setExceptionBreakpoints does, so no filters turns them all off.
// A filter that is listed twice is on once. The change takes effect for the next error
// the program raises, whatever the state of the engine, and the call does not wait for
// the program: it is not a safepoint, and may be made from a function that runs in a
// stop, or from the event handler.
//
// A value that is not a filter is an error that matches ErrInvalidErrorFilter, and
// nothing changes.
func (e *Engine) SetErrorFilters(filters ...ErrorFilter) error {
	var set errorFilterSet
	for _, f := range filters {
		if !f.Valid() {
			return fmt.Errorf("%w: %d", ErrInvalidErrorFilter, int(f))
		}
		set = set.With(f)
	}
	e.errbp.Set(set)
	return nil
}

// ErrorFilters returns the error filters that are on, in the order runtime, uncaught,
// throw. There are none until SetErrorFilters turns some on, and ClearBreakpoints turns
// them off.
func (e *Engine) ErrorFilters() []ErrorFilter {
	set := e.errbp.Filters()
	var on []ErrorFilter
	for _, f := range errorFilters {
		if set.Has(f) {
			on = append(on, f)
		}
	}
	return on
}

// ErrorInfo describes the error that a stop with the reason StopException is at, as
// StopInfo.Error and Stopped.Error give it. It is made when the error is raised, and is
// plain data that every copy of the stop and of its event shares, so it must not be
// changed. It holds what a client's exceptionInfo shows (spec 13.3); the raise-site
// stack is the frames of the coroutine that stopped.
type ErrorInfo struct {
	// Filter is the filter that stopped the program: see the documentation at the top
	// of err_bp.go for which one it is when several would have.
	Filter ErrorFilter

	// Message is the message of the error (vm.RuntimeError.Message): the description
	// of the type of an error that a type created, joined to its detail, the text of
	// an error of the VM or of a native function, or the string that a throw threw.
	// It is text of the debuggee, to be sanitized before it is shown, and is cut after
	// 2^20 characters.
	Message string

	// Recoverable says whether a try/catch of the program can catch the error, which
	// it can when the error has a type (vm.RuntimeError.Recoverable()): false for the
	// errors of the runtime filter, the faults (the recoverable flag of spec 9.4, and
	// the catchable of exceptionInfo).
	Recoverable bool

	// WillBeCaught says that a try block of the program will catch the error as it
	// unwinds, as the VM predicted at the raise site (the prediction is best effort
	// across native functions). It is false for an error that is not recoverable. It
	// tells a caught throw from an uncaught one when the throw filter stopped the
	// program.
	WillBeCaught bool

	// err is the error itself, which $error gives to expressions.
	err *vm.RuntimeError
}
