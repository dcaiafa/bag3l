package debugger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the evaluation of expressions (docs/debugger.md, section 11, and the
// assignments of 10.3): Evaluate runs a Bag3l expression in the scope of a frame of
// the stopped program and gives its value the way the data view gives a variable,
// Assign runs an assignment to an lvalue, and SetChildExpr is SetChild with the new
// value given as an expression. The rules of the data view (frames.go) hold for all
// three: they are valid only while the engine is Stopped, and fail with an error that
// satisfies errors.Is(err, ErrNotStopped) otherwise; they run as a function of
// WhileStopped, and so may be called from any goroutine and not from inside a function
// that WhileStopped or AtSafepoint is running (ErrReentrant); the handles they use and
// give out are good until the program runs again.
//
// # How an expression runs
//
// In the function of WhileStopped, on the goroutine that owns the stop:
//
//  1. the frame is found (evalTarget, eval_bind.go) and the text is compiled in its
//     scope by compiler.CompileEval, which resolves the names from the debug tables.
//     The pseudo-variables in scope are those that the Locals scope shows at the top
//     ($ret after a step out; the error of an error stop, once a task makes them:
//     pseudoVars), so each is evaluable as soon as it is listed;
//  2. the variables that the text names are bound to the closure that it compiled to
//     (evalTarget.bind): a variable that is lifted, and a capture of the frame, by the
//     box it has, so that it is shared with the program; any other variable by copy in
//     and copy out (spec 11.2 step 2), because nothing may point into an operand
//     stack: it is read into a box of its own, and the box is written back to the
//     variable, found again, after the evaluation, whether it failed or not;
//  3. the closure runs with vm.DebugEval, on a scratch coroutine, under a context that
//     the engine can cancel (below) and that has a time limit in some EvalContexts. The
//     engine holds the scheduler for the whole stop, which is what DebugEval needs;
//  4. the values are put in the handle table the way those of a variable are
//     (resultVariable), so a client gets a summary, a type and a handle for the
//     children.
//
// The function holds the stop: Frames, Scopes, Children and every other function that
// waits for the stop wait for the expression, and run after it. While it runs
// breakpoints, watchpoints, stepping and error stops are off (the VM does not call the
// trap and error hooks, and OnBreak returns the original instruction: see OnBreak),
// and a failure of the expression is the error that the call returns: it does not stop
// the program, and it does not count for its exit status. A coroutine that the
// expression starts runs until it first blocks or finishes, and belongs to the program
// from then on. One that never blocks keeps the evaluation from returning, and no
// cancellation reaches it (spec 11.2).
//
// # One at a time, and cancelling
//
// One evaluation exists at a time, whichever of the three methods makes it: a second
// call fails at once with ErrEvalInProgress, from the call until the first returns.
// That includes the time that the first spends waiting for the stop.
//
// An evaluation ends early in these ways, and each fails it with an error that
// satisfies errors.Is(err, vm.ErrEvalAborted) and one of these:
//
//   - the context that the caller passed is done: what the context says;
//   - Pause: ErrEvalCancelled. The stop does not end;
//   - a resume, which is Continue or a step: ErrEvalCancelled. The resume waits for the
//     evaluation to end first, since the evaluation holds the stop. A step that is
//     refused cancels it all the same;
//   - Terminate, which is a resume: ErrTerminated. It also injects that error into the
//     program, and the expression can get it before it gets the abort: the error then
//     satisfies errors.Is(err, ErrTerminated), and is not an abort;
//   - the time limit of the EvalContext: ErrEvalTimeout, and context.DeadlineExceeded.
//
// The abort reaches an expression that is blocked (sleep, I/O) and one that is running
// code of Bag3l. It is not recoverable: a try in the expression does not swallow it.
//
// # What it leaves behind
//
// The side effects of the expression are real, and so are those of a failed one, which
// stop where it failed: the assignments it made, and the copies of the variables that
// are written back. The program's coroutines have the frames and slots they had, and no
// error pending. A closure that the expression makes and that outlives it keeps the
// copy of a variable that was not lifted (spec 11.2), and its code is unknown to the
// program index: a step never stops in it (stepDueLocked).

// EvalContext says what an evaluation is for: the context of DAP's evaluate request,
// which decides how long it may take (spec 11.2). The zero value is not one.
type EvalContext int

const (
	// EvalRepl is an expression that the user typed to have evaluated (print, the debug
	// console). It has no time limit: it ends when it returns, fails, or is cancelled.
	EvalRepl EvalContext = iota + 1

	// EvalWatch is a watch expression, which the client evaluates again at every
	// stop. It is aborted after EvalTimeout.
	EvalWatch

	// EvalHover is the evaluation behind a hover over the source. It is aborted after
	// EvalTimeout.
	EvalHover

	// EvalClipboard is the evaluation that makes the text a client copies. Spec 11.2
	// gives it no limit; the user did not type the expression, so it has the limit of
	// the contexts that run by themselves, EvalTimeout.
	EvalClipboard

	// EvalVariables is the evaluation that a client makes for its variables view, with
	// an evaluate name. Like EvalClipboard it is aborted after EvalTimeout, which spec
	// 11.2 does not say.
	EvalVariables
)

// String returns the name that DAP gives the context: "repl", "watch", "hover",
// "clipboard" or "variables".
func (c EvalContext) String() string {
	switch c {
	case EvalRepl:
		return "repl"
	case EvalWatch:
		return "watch"
	case EvalHover:
		return "hover"
	case EvalClipboard:
		return "clipboard"
	case EvalVariables:
		return "variables"
	default:
		return fmt.Sprintf("EvalContext(%d)", int(c))
	}
}

// EvalTimeout is how long an evaluation may run in every context but EvalRepl before
// it is aborted (spec 11.2). The time is counted from the moment the expression begins
// to run, and not from the call: the time that the call waits for the stop is not part
// of it.
const EvalTimeout = time.Second

// timeLimit returns how long an evaluation of this context may run, 0 for no limit,
// and false if the context is not one.
func (c EvalContext) timeLimit() (limit time.Duration, ok bool) {
	switch c {
	case EvalRepl:
		return 0, true
	case EvalWatch, EvalHover, EvalClipboard, EvalVariables:
		return EvalTimeout, true
	default:
		return 0, false
	}
}

var (
	// ErrInvalidEvalContext is returned by Evaluate for an EvalContext that is none of
	// the five.
	ErrInvalidEvalContext = errors.New("debugger: not an evaluation context")

	// ErrEvalInProgress is returned by Evaluate, Assign and SetChildExpr when another
	// evaluation exists: one runs at a time. It is the error of the VM
	// (vm.ErrEvalInProgress) too, so it is also what a call that the VM refuses gives.
	ErrEvalInProgress = vm.ErrEvalInProgress

	// ErrEvalTimeout is in the chain of the error of an evaluation that took longer than
	// EvalTimeout in a context that has the limit.
	ErrEvalTimeout = errors.New("debugger: the evaluation timed out")

	// ErrEvalCancelled is in the chain of the error of an evaluation that Pause, or a
	// resume of the program, cancelled.
	ErrEvalCancelled = errors.New("debugger: the evaluation was cancelled")

	// ErrNotAnExpression is returned by Evaluate for a text that is an assignment: it
	// has no value, and is made with Assign (or the set command). Nothing ran.
	ErrNotAnExpression = errors.New("debugger: the text is an assignment, not an expression")
)

// evalRun is an evaluation that was asked for and has not returned: the way to cancel
// it. It is guarded by Engine.mu, as Engine.eval is.
type evalRun struct {
	cancel context.CancelCauseFunc
}

// beginEval registers a new evaluation, which fails with ErrEvalInProgress if another
// exists, and returns the context it runs under: ctx, which the engine can cancel.
func (e *Engine) beginEval(ctx context.Context) (context.Context, *evalRun, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.eval != nil {
		return nil, nil, ErrEvalInProgress
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	run := &evalRun{cancel: cancel}
	e.eval = run
	return runCtx, run, nil
}

// endEval forgets the evaluation run, and releases its context.
func (e *Engine) endEval(run *evalRun) {
	e.mu.Lock()
	if e.eval == run {
		e.eval = nil
	}
	e.mu.Unlock()
	run.cancel(nil)
}

// cancelEvalLocked cancels the evaluation that exists, if there is one, with cause:
// the evaluation that runs ends, and one that has not begun to run does not. It does
// not wait. e.mu must be held.
func (e *Engine) cancelEvalLocked(cause error) {
	if e.eval != nil {
		e.eval.cancel(cause)
	}
}

// cancelEval is cancelEvalLocked for a caller that does not hold e.mu.
func (e *Engine) cancelEval(cause error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cancelEvalLocked(cause)
}

// inEvalStop runs fn, which evaluates, in the stop: it registers the evaluation, so
// that a second one fails and Pause and the resumes can cancel it, runs fn as a function
// of WhileStopped, and forgets the evaluation when fn has returned. fn gets the context
// to run under. The error is why the program was not stopped, as inStop gives it, or the
// error of fn.
func (e *Engine) inEvalStop(ctx context.Context, fn func(ctx context.Context) error) error {
	runCtx, run, err := e.beginEval(ctx)
	if err != nil {
		return err
	}
	defer e.endEval(run)

	var ferr error
	err = e.inStop(func() {
		ferr = fn(runCtx)
	})
	if err != nil {
		return err
	}
	return ferr
}

// Evaluate evaluates text, a Bag3l expression, in the scope of a frame of the stopped
// program, and returns its value as a Variable: its summary (Value), its type (Type),
// and, if it has children, the handle to read them with Children and the counts to page
// them by, which the same machinery as a variable's gives. The handle belongs to the
// frame, like the handles of its children, so SetChildExpr evaluates in the same scope.
// It is good until the program runs again. The Variable has the Kind KindResult, and
// the text for its Name; it has no evaluate name, since an expression is not always
// one that gives the same value when it is run again.
//
// frame is a frame id that Frames or Coroutines gave in this stop, and an expression
// sees the variables of that frame at its instruction, its package, the imports of its
// file, and the pseudo-variables of the stop that the frame has: $ret, in the innermost
// frame of the coroutine that a step out stopped (spec 11.1). A frame id of 0 is no
// frame: the scope is the main package alone, as it is for the frame of a native
// function, which has no variables.
//
// The expression is the whole of the language (spec 11.1), with side effects that are
// real, and has exactly one value: a text that is an assignment fails with
// ErrNotAnExpression and does not run, and a call of a function that returns nothing
// fails when it runs, with the language's error. ctx and the time limit of evalCtx
// bound how long it takes, and Pause and the resumes cancel it: see the documentation
// at the top of this file for the errors that come of that.
//
// Failures are returned as they happen, and a caller tells them apart with errors.As and
// errors.Is: the text does not compile (*compiler.EvalError, with the position in the
// text), the expression raises an error (*vm.RuntimeError, which Message and Stack
// describe, a stack overflow included), the evaluation is aborted (vm.ErrEvalAborted
// with ErrEvalTimeout, ErrEvalCancelled, or what ctx says), another one is running
// (ErrEvalInProgress), the program is not stopped (ErrNotStopped), the frame id is
// stale or invalid (ErrStaleHandle, ErrInvalidHandle) or the context is not one
// (ErrInvalidEvalContext). The program is stopped as it was whatever the failure, apart
// from what the expression did before it failed.
func (e *Engine) Evaluate(
	ctx context.Context,
	frame FrameID,
	text string,
	evalCtx EvalContext,
	opts ...ViewOption,
) (Variable, error) {
	limit, ok := evalCtx.timeLimit()
	if !ok {
		return Variable{}, fmt.Errorf("%w: %d", ErrInvalidEvalContext, int(evalCtx))
	}
	o := newViewOptions(opts)

	var result Variable
	err := e.inEvalStop(ctx, func(runCtx context.Context) error {
		ref, err := e.evalFrameRef(frame)
		if err != nil {
			return err
		}
		value, err := e.evalInStop(runCtx, ref, text, evalExpression, limit)
		if err != nil {
			return err
		}
		result = e.resultVariable(ref, text, value, o.format)
		return nil
	})
	if err != nil {
		return Variable{}, err
	}
	return result, nil
}

// Assign evaluates the assignment lvalue = expr in the scope of a frame of the stopped
// program: lvalue is any text that can be assigned to (a variable, `cfg.retries[0]`,
// `xs[i]`, a global), and expr is an expression, which can have side effects. It is the
// assignment of 10.3 for an lvalue that is an expression, and the engine of the set
// command and of setExpression. The scope is that of Evaluate, and frame 0 is no frame
// in the same way; a read-only symbol (a function, an import, a pseudo-variable) is
// refused when the text compiles.
//
// It has no time limit: an assignment is typed by the user, like an expression of
// EvalRepl. Pause and the resumes cancel it, as they do an evaluation. The new value is
// not returned: Evaluate the lvalue to read it, which runs its subexpressions again.
//
// The text that is compiled is lvalue + " = " + expr, so the positions of a compile
// error are in that text. A pair that is not an assignment of that form (an lvalue that
// ends in a comment, say) fails, and nothing runs. The errors are those of Evaluate.
func (e *Engine) Assign(ctx context.Context, frame FrameID, lvalue, expr string) error {
	text := lvalue + " = " + expr
	return e.inEvalStop(ctx, func(runCtx context.Context) error {
		ref, err := e.evalFrameRef(frame)
		if err != nil {
			return err
		}
		_, err = e.evalInStop(runCtx, ref, text, evalAssignment, 0)
		return err
	})
}

// SetChildExpr assigns the value of the expression expr to the child of a handle that
// is called name, which is SetChild with the new value given as an expression, as
// setVariable has it (spec 10.3). The expression is evaluated in the scope of the frame
// that the handle belongs to: the frame of the scope it is, or that the scope that
// the collection was reached from is; the frame an evaluation was made in for the
// collection that Evaluate gave, or no frame. Then the value is assigned as SetChild
// does, in the same stop, and what SetChild returns is returned, with the rules and the
// errors of SetChild: a variable that is read-only, a child that is not there, a value
// that the container refuses.
//
// Nothing is checked before the expression runs, so the side effects of an expression
// are there when the assignment is refused. It has no time limit, like Assign, and is
// cancelled as Evaluate is. A handle that is a frame id is ErrInvalidHandle, and the
// expression does not run. The errors of the evaluation are those of Evaluate.
func (e *Engine) SetChildExpr(
	ctx context.Context,
	h Handle,
	name, expr string,
	opts ...ViewOption,
) (Variable, error) {
	o := newViewOptions(opts)

	var result Variable
	err := e.inEvalStop(ctx, func(runCtx context.Context) error {
		entry, err := e.handles.Lookup(int(h))
		if err != nil {
			return err
		}
		if entry.Kind == hkFrame {
			return fmt.Errorf("%w: %d is a frame id, not a variables reference", ErrInvalidHandle, int(h))
		}
		value, err := e.evalInStop(runCtx, entry.Frame, expr, evalExpression, 0)
		if err != nil {
			return err
		}
		result, err = e.setChildInStop(h, name, value, o.format)
		return err
	})
	if err != nil {
		return Variable{}, err
	}
	return result, nil
}

// evalWant says what kind of text an evaluation takes.
type evalWant int

const (
	// evalExpression is a text that has a value.
	evalExpression evalWant = iota + 1

	// evalAssignment is a text that is an assignment, which has none.
	evalAssignment
)

// errNotAnAssignment is the error of Assign for a text that does not compile to an
// assignment.
var errNotAnAssignment = errors.New("debugger: not an assignment of the form lvalue = expression")

// evalFrameRef returns the frame that a frame id stands for in this stop. Frame 0 is no
// frame.
func (e *Engine) evalFrameRef(frame FrameID) (frameRef, error) {
	if frame == 0 {
		return frameRef{}, nil
	}
	return e.handles.FrameRef(frame)
}

// evalInStop compiles text in the scope of the frame and runs it, in a stop: the body of
// the three methods. It returns the value of an expression, and nil for an assignment.
// ctx is the context to run under, which a limit above 0 bounds in time, from now.
//
// Nothing runs if the text does not compile, is not of the kind that want says, or a
// variable that it names cannot be bound. The variables that were copied in are written
// back whether the expression succeeded or not.
func (e *Engine) evalInStop(
	ctx context.Context,
	ref frameRef,
	text string,
	want evalWant,
	limit time.Duration,
) (vm.Value, error) {
	target, err := e.evalTargetInStop(ref)
	if err != nil {
		return nil, err
	}
	return e.evalIn(ctx, target, text, want, limit)
}

// evalIn is evalInStop for a target that has been found: the scope of a frame of a call
// stack, or that of a generator that is suspended (evalTargetOfGenerator).
func (e *Engine) evalIn(
	ctx context.Context,
	target evalTarget,
	text string,
	want evalWant,
	limit time.Duration,
) (vm.Value, error) {
	prog, err := compiler.CompileEval(target.scope(), text)
	if err != nil {
		return nil, err
	}
	isAssignment := prog.NRet == 0
	switch {
	case want == evalExpression && isAssignment:
		return nil, ErrNotAnExpression
	case want == evalAssignment && !isAssignment:
		return nil, errNotAnAssignment
	}

	closure, copies, err := target.bind(prog)
	if err != nil {
		return nil, err
	}

	if limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, limit, ErrEvalTimeout)
		defer cancel()
	}
	rets, evalErr := e.vm.DebugEval(ctx, closure, nil, prog.NRet)

	// The effects of the expression on the variables are real, also when it failed
	// (spec 11.2 step 2). The exception is the slots of a generator that the expression
	// resumed: what was copied out of them is stale.
	var backErr error
	if !target.resumed() {
		backErr = copies.writeBack(target.df)
	}
	switch {
	case evalErr != nil && backErr != nil:
		return nil, errors.Join(evalErr, backErr)
	case evalErr != nil:
		return nil, evalErr
	case backErr != nil:
		return nil, backErr
	case isAssignment:
		return nil, nil
	}
	return rets[0], nil
}

// resultVariable describes the value of an evaluation as a Variable: what newVariable
// does for a child of a container, with the handle of a collection in the table of
// results, which belongs to the frame the expression ran in.
func (e *Engine) resultVariable(ref frameRef, text string, v vm.Value, f ValueFormat) Variable {
	vr := Variable{
		Name:  text,
		Value: e.values.Summary(v, f),
		Type:  TypeName(v),
		Kind:  KindResult,
	}
	hk, ok := containerKind(v)
	if ok {
		vr.Handle = e.handles.Result(ref, handleEntry{Kind: hk, Value: v})
		vr.NamedCount, vr.IndexedCount = childCounts(v, hk)
	}
	return vr
}
