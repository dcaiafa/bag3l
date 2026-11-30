package vm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// This file runs the expressions of the debugger. The debugger compiles what the
// user types into a closure (compiler.CompileEval, NewClosure) and DebugEval runs
// it on a scratch coroutine while the program is stopped, without disturbing the
// coroutines that are stopped.

var (
	// ErrNotRunning is returned by DebugEval when the program is not running:
	// Run has not started, or has returned, or is about to because the last
	// coroutine has exited. The evaluation did not run.
	ErrNotRunning = errors.New("the program is not running")

	// ErrEvalInProgress is returned by DebugEval when another evaluation is in
	// progress. The evaluation did not run.
	ErrEvalInProgress = errors.New("an evaluation is already in progress")

	// ErrEvalAborted is in the chain of the error of an evaluation that was
	// aborted because its context ended. The error also wraps what the context
	// says, so errors.Is finds context.Canceled or context.DeadlineExceeded (or
	// the cause the context was cancelled with) as well.
	ErrEvalAborted = errors.New("evaluation aborted")
)

// DebugEval calls callable(args...) on a scratch coroutine while the world is
// stopped, and returns its nret results, or the error the call ended with. It is
// how the debugger evaluates an expression: callable is the closure that
// compiler.CompileEval produced, with the variables it names bound to boxes. The
// results are those of VM.Call: a nil slice for nret 0, and a function that returns
// fewer values than nret fails. They are values, copied off the scratch
// coroutine's stack; the heap values among them (lists, maps, closures) are the
// program's own and outlive the evaluation.
//
// # Preconditions
//
// The world is stopped, and the caller holds it for the whole call. DebugEval
// does not take a hold of the scheduler and does not release one: the caller has
// called fiber.Scheduler.Hold, so that no coroutine is dispatched, and either the
// coroutine that was active is parked inside a debugger hook or no coroutine is
// active (every coroutine is blocked in native code; the idle channel of Hold is
// closed). The caller must not release the last hold before DebugEval returns:
// Release panics if it would, which is how an engine that resumes the program
// during an evaluation finds out. To resume, abort the evaluation (cancel ctx) and
// wait for DebugEval to return first. Without a hold DebugEval panics, and a
// caller that has not stopped the world (a coroutine is executing Bag3l code)
// deadlocks the program: neither can be detected.
//
// It can be called on the goroutine of the parked coroutine, from inside its hook,
// and on any other goroutine that is ordered after the park (a channel operation,
// a mutex) or, with no coroutine active, after the receive from the idle channel.
// The caller waits until the evaluation has finished.
//
// One evaluation runs at a time: a call made while another is in progress, from
// another goroutine or from a native function that an evaluation called, returns
// ErrEvalInProgress without running anything. If the program is not running it
// returns ErrNotRunning. Both are errors of the call and not of the callable.
//
// # The scratch coroutine
//
// The call runs on a new coroutine and a new fiber, with their own operand stack
// and call stack, under fiber.Scheduler.RunExclusive. An error, a stack overflow
// or a Go panic unwinds the scratch coroutine alone. VM.co points at it for the
// duration of the call, and is restored, inside its fiber, before the scheduler
// hands the active slot back to the parked coroutine; nothing else reads it while
// the world is stopped, which is why the inspection API takes coroutines
// explicitly. The scratch coroutine is not one of the program's: DebugCoroutines
// does not list it, and DebugCurrentCoroutine reports no coroutine in a hook that
// runs on it. Its fiber takes an id like any other, so the ids of the coroutines
// that start later skip it.
//
// The program's coroutines stay held. If the call blocks (sleep, I/O) DebugEval
// waits, and no program coroutine is dispatched meanwhile. A coroutine the call
// starts runs until it first blocks or finishes and is then held like the others;
// it belongs to the program, and keeps going when the program is released. It
// inherits the values of ctx but neither its cancellation nor its deadline, so it
// survives the end and the abort of the evaluation. If it never blocks and never
// finishes, the evaluation does not return: an abort addresses the scratch
// coroutine alone, and the scratch coroutine does not run while its child does.
//
// # Hooks
//
// While the call runs (DebugEvaluating is true) the VM does not call OnTrap,
// OnError or OnNativeCall, for the scratch coroutine and for the program
// coroutines it starts and that run meanwhile: breakpoints, stepping and error
// stops are disabled. The debug bit may stay set. OnBreak is still called at a
// patched site, because only the debugger knows the original instruction, and
// must return it at once without stopping. OnCoroutineStart and OnCoroutineExit
// are not called for the scratch coroutine, and are for the program coroutines the
// call starts. OnExit is not affected.
//
// # Errors
//
// A failure of the callable is the *RuntimeError that it raised (errors.As), with
// the scratch coroutine's stack; stack overflow and the faults of the runtime are
// among them, and are not recoverable like everywhere. Nothing is logged, and the
// program's exit status is not touched: only the errors of program coroutines count
// for it. A Go panic inside the call is recovered where the scratch fiber begins
// and returned as a non-recoverable error; the scheduler is not affected, and the
// program is not lost to a bug in a native function the expression happened to
// reach. (A panic inside the function a native function passes to VM.Block leaves
// the fiber blocked, and is not contained.) Apart from the effects the expression
// had, the program's coroutines are as they were: the same frames and slots, and no
// error pending. (A blocked coroutine whose operation ends while the evaluation
// waits is ready instead of blocked, as it would be without the evaluation.)
//
// An error injected with SignalError while the call runs (the engine terminating
// the program) fails the evaluation as well, and reaches the program's coroutines
// as it does when the world is stopped.
//
// # Cancellation
//
// ctx aborts the evaluation. When it is done the scratch coroutine gets an error
// that is not recoverable, so that a try in the expression cannot swallow it, and
// that carries no stack until the scratch coroutine raises it; it is published
// first, and the blocking context of the scratch coroutine is cancelled second.
// A cancelled sleep returns an error of its own, which a try could catch; with the
// abort already pending the interpreter replaces it. Only the scratch coroutine is
// affected, unlike SignalError, which reaches every coroutine and cancels every
// blocked operation: the program's coroutines keep their pending errors, their
// contexts and their blocked operations. The error satisfies errors.Is for
// ErrEvalAborted and for what ctx says (context.Canceled, context.DeadlineExceeded
// or its cause). A ctx that is done when DebugEval is called fails the call without
// running anything. An abort that arrives as the evaluation completes gives one
// outcome or the other, the results or the abort, and leaves nothing behind: it
// cannot reach the next evaluation or the program.
func (m *VM) DebugEval(
	ctx context.Context,
	callable Value,
	args []Value,
	nret int,
) (rets []Value, err error) {
	// The scratch coroutine's blocking operations observe blockCtx. It is not a
	// child of ctx on purpose: when ctx is done the abort must publish the error
	// before it cancels blockCtx (see abortEval), and a child would be cancelled by
	// the context package first, before the error is published. It carries ctx's
	// values and none of its cancellation.
	base := context.WithoutCancel(ctx)
	blockCtx, cancelBlocked := context.WithCancel(base)
	defer cancelBlocked()

	co := &coroutine{
		scratch: true,
		stack:   make([]Value, initialStackSize),
		// What the evaluation starts belongs to the program: it must not inherit
		// blockCtx, which is cancelled when the evaluation ends or is aborted.
		childCtx: base,
	}
	co.PushContext(blockCtx)

	e := newDebugEval(co, cancelBlocked)
	if !m.eval.CompareAndSwap(nil, e) {
		return nil, ErrEvalInProgress
	}
	defer m.eval.Store(nil)

	// An evaluation that is cancelled before it starts must not run, whatever
	// the race between the abort and a fast evaluation would decide.
	if ctx.Err() != nil {
		return nil, abortError(ctx)
	}

	co.fiber = m.sched.NewFiber(func() {
		// m.co is whatever was current when the world stopped: the parked
		// coroutine, or a stale value if every coroutine is blocked. Nothing reads
		// it meanwhile except the code that runs on the scratch coroutine. It is
		// restored here, in the fiber's function, so that it is back before the
		// fiber's termination hands the active slot to the parked coroutine.
		saved := m.co
		m.co = co
		defer func() { m.co = saved }()

		// A Go panic reached through the expression would take the whole debuggee
		// down. The scratch coroutine is disposable, so the panic is the failure of
		// the evaluation. Recovering here keeps the scheduler consistent: the
		// fiber's function returns, and the fiber terminates through its usual
		// handler. This runs before the restore of m.co above.
		defer func() {
			r := recover()
			if r != nil {
				rets = nil
				err = MakeNonRecoverableError(fmt.Errorf("panic during evaluation: %v", r))
			}
		}()

		rets, err = m.Call(callable, args, nret)

		// An error addressed to this coroutine that the interpreter did not
		// surface: the callable is a native function, which never runs the loop
		// that delivers it, or the error arrived after the last instruction. It
		// fails the evaluation all the same.
		m.takeInterruptError()
		if co.pendingErr != nil {
			rets, err = nil, co.pendingErr
			co.pendingErr = nil
		}
		if err != nil {
			rets = nil
			// Whatever failed is a *RuntimeError, also a callable that could not
			// be called (nil, an int).
			wrapRuntimeError(m, &err, false /* recoverable */)
		}
	})
	co.fiber.Data = co

	stop := context.AfterFunc(ctx, func() {
		m.abortEval(e, abortError(ctx))
	})
	defer func() {
		stop()
		// An abort that races with the completion must not leave anything behind.
		e.Finish()
	}()

	if !m.sched.RunExclusive(co.fiber) {
		return nil, ErrNotRunning
	}

	// The fiber's function wrote rets and err before the fiber terminated, and
	// RunExclusive returns after that: the scheduler's mutex orders the two.
	return rets, err
}

// DebugEvaluating reports whether a debugger evaluation is in progress: a
// DebugEval call that has begun and not returned. It is for the hooks of the
// Debugger, which run while it is, on the scratch coroutine or on a program
// coroutine that the evaluation started, and which must not stop the world then:
// OnBreak has to return the original instruction at once, and OnCoroutineStart
// and OnCoroutineExit (called for the coroutines the evaluation starts and not
// for the scratch coroutine) have to let the coroutine go. It is safe to call
// from any goroutine.
func (m *VM) DebugEvaluating() bool {
	return m.eval.Load() != nil
}

// abortEval makes the evaluation e fail with err. It is what DebugEval's context
// does when it is done, on a goroutine of its own, and it does nothing to the
// coroutines of the program.
//
// The error is published first and the blocking context is cancelled second. A
// cancelled native function such as sleep returns an ordinary error, which a
// try/catch can swallow. With the injected error published first, it is already
// pending when the native function returns, and the deferred check at the end of
// the interpreter loop replaces the native function's error with it. The other
// order would leave a window where the native function returns before the abort
// is there.
//
// It does not use SignalError, which injects into every coroutine and cancels
// every blocked fiber, and would poison the program. It carries no stack trace
// either: wrapRuntimeError reads VM.co, which is safe only on the goroutine that
// runs the interpreter, so the stack is left nil and the interpreter fills it in
// where it raises the error.
//
// A coroutine that is about to block needs no extra care, unlike for SignalError:
// the blocking context of the scratch coroutine is cancelled once and for all, and
// every blocking operation derives from it, so one that starts later is cancelled
// from the start.
func (m *VM) abortEval(e *debugEval, err error) {
	published := e.Publish(&RuntimeError{Err: MakeNonRecoverableError(err)})
	if !published {
		return
	}
	atomic.OrInt32(&m.interrupt, intrError)

	e.Cancel()
}

// abortError is the error of an evaluation that ctx ended: it is ErrEvalAborted
// and what ctx says, for errors.Is. ctx is done.
func abortError(ctx context.Context) error {
	cause := context.Cause(ctx)
	ctxErr := ctx.Err()
	if cause == nil || ctxErr == nil || errors.Is(cause, ctxErr) {
		if cause == nil {
			cause = ctxErr
		}
		return fmt.Errorf("%w: %w", ErrEvalAborted, cause)
	}
	// Cancelled with a cause of its own: both are there for errors.Is.
	return fmt.Errorf("%w: %w: %w", ErrEvalAborted, cause, ctxErr)
}

// debugEval is the state of one evaluation that is shared with the goroutine that
// aborts it and with the interpreter, which delivers the abort. VM.eval holds the
// one in progress.
type debugEval struct {
	// co is the scratch coroutine, and cancelBlocked cancels its blocking
	// context. Both are set when the evaluation is created and never change.
	co            *coroutine
	cancelBlocked context.CancelFunc

	mu sync.Mutex

	// done is set when the evaluation is over: an abort that comes after that
	// does nothing.
	done bool

	// pending is the error the abort published for the scratch coroutine, and the
	// interpreter has not delivered to it yet.
	pending error
}

func newDebugEval(co *coroutine, cancelBlocked context.CancelFunc) *debugEval {
	return &debugEval{co: co, cancelBlocked: cancelBlocked}
}

// Publish records err as the error the scratch coroutine is to surface, and
// reports whether it did: it does not if the evaluation is over. The caller sets
// intrError next, and cancels the blocking context after that (Cancel).
func (e *debugEval) Publish(err error) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.done {
		return false
	}
	e.pending = err
	return true
}

// Take returns the error that was published and not taken yet, if there is one,
// with the coroutine that is to surface it, and forgets it.
func (e *debugEval) Take() (co *coroutine, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	err = e.pending
	e.pending = nil
	return e.co, err
}

// Cancel cancels the blocking context of the scratch coroutine. Everything that
// blocks on the scratch coroutine derives from it.
func (e *debugEval) Cancel() {
	e.cancelBlocked()
}

// Finish marks the evaluation as over and drops an error that was published and
// not taken: the coroutine it was for is gone.
func (e *debugEval) Finish() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.done = true
	e.pending = nil
}
