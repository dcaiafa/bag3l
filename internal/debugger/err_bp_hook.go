package debugger

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is what the engine does when the VM tells it that the program has raised an
// error: it decides, from the filters (err_bp.go), whether the program stops there, and
// stops it. The hook itself, OnError, is in engine_hooks.go.

// stopAtError is OnError. It runs on the fiber of the coroutine that raised rerr, at the
// raise site, with every frame still on the call stack. If one of the filters that are
// on is for the error it stops the world (stopHere), with the reason StopException, and
// returns when the stop has ended, and the VM then goes on with the error as it would
// have.
//
// The paths that do not stop allocate nothing, and the common one, no filter on, costs
// an atomic load: the hook is called for every error of the program, caught ones
// included. What it checks, in this order:
//
//   - No filter is on, or the error was injected (Injected): it is not a fault of the
//     program, whatever the filters say. The engine injects an error only to end the
//     program (Terminate).
//   - The filters of the error: see classifyError.
//   - The engine is terminating, which also covers the errors that the termination
//     causes without injecting them (the cancellation error of a native function that
//     was woken up, which is raised first and is not marked as injected). The check is
//     made with the engine lock held, which is what makes it exact against a Terminate
//     that is racing with the error, as in OnBreak: the error is either reported, when
//     it got the lock before Terminate did, or ignored.
//   - The world is stopped already, which is code that the engine runs itself on a
//     fiber of its own, an evaluation, for which the VM does not call this hook: this is
//     only the net under that, since stopHere panics when it is called in a stop.
//
// A request that is in flight (a Pause, a safepoint that waits for the world to stop)
// is answered by the stop, as it is for a breakpoint: stopHere finds its record, and
// the one stop that results is reported as the error's (see OnBreak).
func (e *Engine) stopAtError(m *vm.VM, rerr *vm.RuntimeError) {
	on := e.errbp.Filters()
	if on == 0 || rerr.Injected() {
		return
	}

	filter, willBeCaught, ok := classifyError(m, rerr, on)
	if !ok {
		return
	}
	info := &ErrorInfo{
		Filter:       filter,
		Message:      e.errorMessageOf(rerr),
		Recoverable:  rerr.Recoverable,
		WillBeCaught: willBeCaught,
		err:          rerr,
	}

	e.mu.Lock()
	if e.terminating.Load() || (e.cur != nil && e.cur.established) {
		e.mu.Unlock()
		return
	}
	e.stopHere(m, stopRequest{reason: StopException, visible: true, err: info})
}

// classifyError says which of the filters that are on stops the program at the error,
// and whether a try block of the program will catch it. The rules are those of spec 9.4:
//
//   - an error that is not recoverable is for runtime alone, and no try block can
//     catch it;
//   - one that is recoverable is for throw, and, when no try block of the program will
//     catch it (VM.DebugWillCatch), for uncaught too. If both are on the stop is for
//     uncaught, the more specific.
//
// It must be called from the hook, with the coroutine that raised the error running.
func classifyError(
	m *vm.VM,
	rerr *vm.RuntimeError,
	on errorFilterSet,
) (filter ErrorFilter, willBeCaught, ok bool) {
	if !rerr.Recoverable {
		return FilterRuntime, false, on.Has(FilterRuntime)
	}
	if !on.Has(FilterUncaught) && !on.Has(FilterThrow) {
		return 0, false, false
	}

	willBeCaught = m.DebugWillCatch(rerr)
	switch {
	case !willBeCaught && on.Has(FilterUncaught):
		return FilterUncaught, willBeCaught, true
	case on.Has(FilterThrow):
		return FilterThrow, willBeCaught, true
	}
	return 0, willBeCaught, false
}

// errorMessageOf returns the message of the error for ErrorInfo. It is computed in the
// hook, which must not panic, and from a value of the program: it does not ask a thrown
// collection for its String, which does not return for one that contains itself
// (valueRenderer.errorMessage), and it survives an error whose Error panics.
func (e *Engine) errorMessageOf(rerr *vm.RuntimeError) (msg string) {
	defer func() {
		p := recover()
		if p != nil {
			msg = "<the message of the error panicked: " + panicText(p) + ">"
		}
	}()
	return cutRunes(e.values.errorMessage(rerr, ValueFormat{}, false), maxFullTextRunes)
}
