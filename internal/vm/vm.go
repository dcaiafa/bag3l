package vm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/fiber"
)

var ErrIteratorClosed = errors.New("iterator is closed")

const (
	// initialStackSize is the number of operand-stack slots a coroutine
	// starts with. Stacks grow on demand; see coroutine.Reserve.
	initialStackSize = 256

	// maxStackSize is the largest a single operand stack may grow to.
	maxStackSize = 1 << 20

	// maxCallDepth limits the number of nested frames in a coroutine. Every
	// call recurses on the Go stack, and an iterator brings its own operand
	// stack, so maxStackSize alone does not bound recursion.
	maxCallDepth = 10000
)

type Op byte

const (
	OpUMinus Op = iota
	OpAdd
	OpSub
	OpMult
	OpDiv
	OpMod
	OpLT
	OpLE
	OpGT
	OpGE
	OpEq
	OpNE

	// OpMatch is the test of a value pattern: whether the left operand, the
	// value, matches the right one, the pattern: whether they are equal, the
	// pattern is a type that the value is of, or it is a regex that finds a match
	// in the value.
	OpMatch

	// OpIs is the operator `is`: whether the left operand is of the type, or has
	// the capability, that the right one is. The right one must be a type.
	OpIs
)

// lengthMatches says whether a list or a map of n elements has the length that a
// pattern asks for: exactly want, or at least want if the pattern is open.
func lengthMatches(n, want int, open bool) bool {
	if open {
		return n >= want
	}
	return n == want
}

type FrameCrumb struct {
	fn    *Fn
	ip    int
	extFn Value
}

func (c *FrameCrumb) IsZero() bool {
	return c.fn == nil && c.extFn == nil
}

type FrameInfo struct {
	Filename string
	Line     int
	Func     string
}

func (i FrameInfo) String() string {
	var loc string
	if i.Filename != "" {
		loc = fmt.Sprintf("%v:%v", i.Filename, i.Line)
	} else {
		loc = "<builtin>"
	}
	return fmt.Sprintf("%v  %v", loc, i.Func)
}

// deferMode says whether a frame is running its defers, and why. It matters to
// the debugger only (DebugWillCatch): the interpreter never reads it.
type deferMode uint8

const (
	// notDeferring: the frame is not running its defers.
	notDeferring deferMode = iota

	// deferringOnReturn: the function returned and runDefers is calling its
	// defers. An error that escapes one of them leaves the frame and goes on to
	// the frames below as itself.
	deferringOnReturn

	// deferringOnError: an error is unwinding the frame and runDefers is calling
	// its defers. An error that escapes one of them does not go on, unless it is
	// a fault and the one that is unwinding is not (CleanupError): resume
	// composes its message into the one that is unwinding, which carries on
	// instead.
	deferringOnError
)

type frame struct {
	nRet       int
	nArg       int // arguments the caller actually provided.
	argSlots   int // parameter slots in the frame (>= nArg; padded for omitted params).
	nLocals    int
	iter       *ILIterator
	fn         *Fn
	extFn      Value
	caps       []ValueRef
	tryCatches []tryCatch
	defers     []*Closure
	ip         int
	bp         int

	// deferring is set when runDefers starts calling the frame's defers, and
	// never cleared: the frame is popped as soon as they are done, and popping
	// zeroes it. It is not set for a frame that has no defers.
	deferring deferMode

	// hostStack and hostSp are set only on the frame that resumeILIterator pushes
	// for the body of a generator (iter is not nil), and say where the frames below
	// it are. The body runs on the generator's own operand stack, which is
	// coroutine.stack for as long as it runs, so the stack of whoever resumed it is
	// otherwise held only in a Go local of resumeILIterator. hostStack is that
	// stack, and hostSp the host's sp when the generator was resumed: the end of
	// the region of the frame below. The inspection API resolves the slots of every
	// frame below an iterator body through them (see inspect.go). Nothing in the
	// interpreter reads them. They are valid while the frame is on the call stack,
	// and popping the frame clears them.
	hostStack []Value
	hostSp    int
}

type VM struct {
	userData     map[interface{}]interface{}
	prog         *Program
	shuttingDown bool
	sched        *fiber.Scheduler
	co           *coroutine
	closers      map[Closer]struct{}
	errLogger    func(err error)
	firstErr     error

	mu          sync.Mutex
	interrupt   int32 // intrError | intrDebug, accessed atomically; see debug.go.
	injectedErr error

	// nativeCallHook is what SetNativeCallHook last set: callExtFn calls
	// Debugger.OnNativeCall when it is true and a debugger is attached. It is
	// false unless a debugger asked for it, so that a native call that is not
	// being debugged tests this one field and nothing else. It is plain state,
	// not an atomic: see SetNativeCallHook.
	nativeCallHook bool

	// eval is the debugger evaluation in progress, or nil: DebugEval sets it for
	// the duration of the call. The slow paths that call the hooks read it to stay
	// silent during an evaluation (DebugEvaluating), and the interrupt slow path to
	// deliver the abort of the evaluation to its coroutine.
	eval atomic.Pointer[debugEval]

	// dbg is the attached debugger, or nil. SetDebugger sets it before Run.
	//
	// It must stay the last field: the interpreter loop reads co and interrupt
	// on every instruction, and a field added before them would move them.
	dbg Debugger
}

func NewVM(prog *Program) *VM {
	vm := &VM{
		prog:      prog,
		userData:  make(map[interface{}]interface{}),
		sched:     fiber.NewScheduler(),
		closers:   make(map[Closer]struct{}),
		errLogger: func(err error) { fmt.Fprintln(os.Stderr, err) },
	}
	for _, pkg := range prog.Packages {
		pkg.globals = make([]Value, pkg.numGlobals)
	}
	return vm
}

func (m *VM) SetUserData(key, value interface{}) {
	m.userData[key] = value
}

func (m *VM) GetUserData(key interface{}) interface{} {
	return m.userData[key]
}

func (m *VM) SetParam(n string, v Value) error {
	mainPkg := m.prog.MainPackage()
	param := mainPkg.params[n]
	if param == nil {
		return fmt.Errorf("invalid parameter: %s", n)
	}
	mainPkg.globals[param.global] = v
	return nil
}

func (m *VM) Run(args []Value) error {
	mainPkg := m.prog.MainPackage()

	co := m.newCoroutine()
	co.PushContext(context.Background())
	err := co.Reserve(len(args))
	if err != nil {
		if m.dbg != nil {
			m.dbg.OnExit(m, err)
		}
		return err
	}
	copy(co.stack, args)
	co.sp = len(args)

	f := co.NewFrame()
	f.fn = mainPkg.Literals[mainPkg.MainFnNdx].(*Fn)
	f.nArg = len(args)
	f.argSlots = len(args)
	f.bp = len(args)

	co.PushFrame(f)
	m.sched.Run(co.fiber)
	m.shutdown()

	if m.dbg != nil {
		m.dbg.OnExit(m, m.firstErr)
	}
	return m.firstErr
}

func (m *VM) newCoroutine() *coroutine {
	co := &coroutine{}
	co.fiber = m.sched.NewFiber(func() {
		m.co = co
		if m.dbg != nil {
			m.dbg.OnCoroutineStart(m, co.fiber.ID())
		}
		err := m.resume()
		if err != nil {
			m.errLogger(err)
		}
		if m.firstErr == nil {
			m.firstErr = err
		}
		if m.dbg != nil {
			m.dbg.OnCoroutineExit(m, co.fiber.ID(), err)
		}
	})
	co.fiber.Data = co
	co.stack = make([]Value, initialStackSize)
	return co
}

func (m *VM) StartCoroutine(callable Value) error {
	co := m.newCoroutine()
	co.PushContext(m.co.StartContext())

	f := co.NewFrame()

	switch callable := callable.(type) {
	case *Closure:
		f.fn = callable.fn
		f.caps = callable.caps

	case *Fn:
		f.fn = callable

	default:
		return fmt.Errorf("cannot start coroutine with %v", TypeName(callable))
	}

	co.PushFrame(f)
	prev := m.co
	m.sched.SwitchToNew(co.fiber)
	m.co = prev

	return nil
}

func (m *VM) Context() context.Context {
	return m.co.TopContext()
}

func (m *VM) PushContext(ctx context.Context) {
	m.co.PushContext(ctx)
}

func (m *VM) PopContext() context.Context {
	return m.co.PopContext()
}

// Block runs f, a blocking operation of a native function, on the running
// coroutine's fiber while the other coroutines go on. The context f gets is
// cancelled by SignalError, which is how an injected error cuts the operation
// short: f returns, usually with an error of its own, and the interpreter
// replaces it with the injected one (see "Interrupts and shutdown" in
// specs/vm.md).
//
// An injected error that has not reached the coroutine yet cannot be left to
// SignalError's cancellation, which only reaches the fibers that are blocked when
// it runs. A fiber that enters Block later, such as one that was stopped in a
// debugger hook when the error arrived and is about to call sleep, would block
// for as long as the operation lasts. So Block looks for such an error itself,
// and if there is one, f gets a context that is already cancelled and returns at
// once. There are two places the error can be:
//
//   - Published by SignalError and not taken yet (injectedErrorPending). The
//     check is made after the fiber has joined the blocked list, which makes it
//     lose no wake-up in either order with SignalError.
//   - Taken, by a coroutine that ran while this one was not running: it is in
//     pendingErr, waiting for the next instruction boundary, which a native
//     function that blocks twice has not reached.
func (m *VM) Block(f func(ctx context.Context)) {
	self := m.co

	// Read here, while this fiber is still the active one: once it has blocked
	// another fiber runs, and writes pendingErr when it takes an error.
	pending := self.pendingErr != nil

	m.sched.Block(self.TopContext(), func(ctx context.Context) {
		// The fiber is in the blocked list by now.
		if pending || m.injectedErrorPending() {
			ctx = cancelledContext(ctx)
		}
		f(ctx)
	})
	m.co = self
}

// cancelledContext returns a child of ctx that is already cancelled.
func cancelledContext(ctx context.Context) context.Context {
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	return ctx
}

// injectedErrorPending reports whether SignalError has published an error that no
// coroutine has taken yet. See Block, which calls it from a blocked fiber.
//
// SignalError publishes the error and cancels the blocked fibers inside one
// critical section of m.mu, so this, which takes m.mu, is either entirely before
// it or entirely after. If it is before, the fiber that asks is in the blocked
// list (it asks after joining it) when SignalError cancels the blocked fibers,
// and is cancelled by it. If it is after, either the error is still published,
// and is found here, or a coroutine has taken it. That coroutine ran after this
// fiber blocked, because this one was the active fiber until then, and
// takeInjectedError cancels the blocked fibers when it takes an error, this one
// included. A coroutine that took the error before this fiber became active has
// left it in this coroutine's pendingErr, which Block reads first.
//
// It takes m.mu, so it must not be called with the scheduler's mutex held:
// SignalError takes the scheduler's mutex while it holds m.mu.
func (m *VM) injectedErrorPending() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.injectedErr != nil
}

// Call calls callable with args and returns nret results. It leaves the operand
// stack as it was, also when it fails: the native that called it may handle the
// error and go on.
func (m *VM) Call(callable Value, args []Value, nret int) ([]Value, error) {
	err := m.co.Reserve(len(args) + nret)
	if err != nil {
		return nil, err
	}
	sp := m.co.sp
	copy(m.co.stack[m.co.sp:], args)
	m.co.sp += len(args)
	err = m.call(callable, len(args), nret)
	if err != nil {
		m.co.sp = sp
		return nil, err
	}
	var ret []Value
	if nret > 0 {
		ret = make([]Value, nret)
	}
	copy(ret, m.co.stack[m.co.sp-nret:])
	m.co.sp = sp
	return ret, nil
}

func (m *VM) RegisterCloser(c Closer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closers[c] = struct{}{}
}

func (m *VM) UnregisterCloser(c Closer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.closers, c)
}

func (m *VM) callExtFn(
	extFn Value,
	caps []ValueRef,
	narg int,
	nret int,
) (err error) {
	// OpInitCallFrame checks the functions of a program, and natives can call
	// each other without one: sort(l, sort), where l holds sort and itself.
	if len(m.co.callStack) > maxCallDepth {
		return ErrStackOverflow
	}

	f := m.co.NewFrame()
	f.nRet = nret
	f.nArg = narg
	f.argSlots = narg
	f.extFn = extFn
	f.caps = caps
	f.bp = m.co.sp

	m.co.PushFrame(f)

	// The only cost of the debugger to a native call: when it is not asking for
	// native calls, one test of one field. The hook runs with the native frame
	// on the call stack, and before args is taken, so that the native function
	// sees the arguments as the hook left them.
	if m.nativeCallHook {
		m.callNativeCallHook(extFn)
	}

	args := m.co.stack[m.co.sp-narg : m.co.sp]

	var rets []Value
	// The function of a builtin is called directly, only for speed.
	nativeFn, ok := extFn.(*NativeFn)
	if ok {
		rets, err = nativeFn.Call(m, args, nret)
	} else {
		rets, err = extFn.Type().traits.Call(m, extFn, args, nret)
	}
	if err != nil {
		wrapRuntimeError(m, &err)
		m.co.PopFrame()
		return err
	}

	if len(rets) < nret {
		err = fmt.Errorf(
			"external function was expected to return at least %v values, "+
				"but it returned only %v values", nret, len(rets))
		wrapRuntimeError(m, &err)
		m.co.PopFrame()
		return err
	}

	if nret > 0 {
		copy(m.co.stack[m.co.sp-narg:], rets[:nret])
	}

	m.co.sp = m.co.sp - narg + nret

	m.co.PopFrame()
	return nil
}

// callNativeCallHook calls Debugger.OnNativeCall for a native function whose
// frame callExtFn has just pushed. It is a function of its own, and kept out of
// line, so that callExtFn gains one test and no call sequence: it is only called
// when m.nativeCallHook is set. It also checks for a debugger, because
// SetNativeCallHook can be called before SetDebugger, and for a debugger
// evaluation, during which the hook is not called (DebugEvaluating).
//
//go:noinline
func (m *VM) callNativeCallHook(extFn Value) {
	if m.dbg != nil && !m.DebugEvaluating() {
		m.dbg.OnNativeCall(m, extFn)
	}
}

func (m *VM) call(callable Value, narg int, nret int) error {
	switch callable := callable.(type) {
	case *Closure:
		f := m.co.NewFrame()
		f.fn = callable.fn
		f.caps = callable.caps
		f.nArg = narg
		f.argSlots = narg
		f.nRet = nret
		return m.runFrame(f)

	case *Fn:
		f := m.co.NewFrame()
		f.fn = callable
		f.nArg = narg
		f.argSlots = narg
		f.nRet = nret
		return m.runFrame(f)

	case *NativeFn:
		return m.callExtFn(callable, nil, narg, nret)

	case nil:
		return ErrCannotCallNil

	default:
		if callable.Type().traits.Call == nil {
			return fmt.Errorf("cannot call %q", TypeName(callable))
		}
		return m.callExtFn(callable, nil, narg, nret)
	}
}

func (m *VM) IterNext(iter Iterator, nret int) ([]Value, error) {
	sp := m.co.sp
	ok, err := m.iterNext(iter, nret)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	ret := make([]Value, nret)
	copy(ret, m.co.stack[m.co.sp-nret:])
	m.co.sp = sp
	return ret, nil
}

func (m *VM) IterClose(iter Iterator) error {
	return iter.Close(m)
}

func (m *VM) ShuttingDown() bool {
	return m.shuttingDown
}

func (m *VM) iterNext(iter Iterator, nret int) (bool, error) {
	if iter.IsClosed() {
		return false, ErrIteratorClosed
	}

	err := m.co.Reserve(nret)
	if err != nil {
		return false, err
	}

	switch iter := iter.(type) {
	case *NativeIterator:
		f := m.co.NewFrame()
		f.nRet = nret
		f.extFn = iter.extFn
		f.bp = m.co.sp
		m.co.PushFrame(f)

		rets, err := iter.extFn.Call(m, nil, nret)
		if err != nil {
			wrapRuntimeError(m, &err)
			m.co.PopFrame()
			return false, m.closeAfterError(iter, err)
		}

		if len(rets) == 0 {
			m.co.PopFrame()
			return false, iter.Close(m)
		}

		if len(rets) < nret {
			err = fmt.Errorf(
				"native iterator was expected to return at least %v values, "+
					"but it returned only %v values", nret, len(rets))
			// The wrap comes first: it is where the error is raised as far as a
			// debugger is concerned, and closing the iterator can run defers.
			wrapRuntimeError(m, &err)
			err = m.closeAfterError(iter, err)
			m.co.PopFrame()
			return false, err
		}

		copy(m.co.stack[m.co.sp:], rets[:nret])
		m.co.sp = m.co.sp + nret
		m.co.PopFrame()
		return true, nil

	case *ILIterator:
		if iter.ip == -1 {
			return false, nil
		}
		return m.resumeILIterator(iter, nret)

	default:
		if iter == nil {
			return false, ErrCannotCallNil
		}
		return false, fmt.Errorf("cannot call %q", TypeName(iter))
	}
}

// closeAfterError closes iter, whose next function failed with err, and returns
// the error that goes on: err, unless the close fails with a fault and err is not
// one (CleanupError). err has been wrapped already, before anything that can run
// Bag3l code: closing the iterator can, because it runs the defers of a generator.
// The error of the close is wrapped here, after the close, which is where it is
// raised when it goes on instead of err; a close that fails with an error that the
// VM has raised already (a defer of a generator) leaves it as it is.
func (m *VM) closeAfterError(iter Iterator, err error) error {
	err = CleanupError(err, iter.Close(m))
	wrapRuntimeError(m, &err)
	return err
}

// resumeILIterator runs iter's body on the iterator's own operand stack until
// it yields or finishes. iter must not be finished (iter.ip != -1) and the
// current stack must have room for nret values.
//
// If the body yields, the nret yielded values are pushed onto the current
// stack and the result is true. If the body finishes, or fails, the current
// stack is left as it was.
//
// Resuming an iterator whose body is already running fails with
// ErrIteratorRunning: a second activation would start from the state saved at
// the last yield and run on the same stack slots as the first.
func (m *VM) resumeILIterator(iter *ILIterator, nret int) (bool, error) {
	if iter.running {
		return false, ErrIteratorRunning
	}

	rsp := m.co.sp
	rstack := m.co.stack

	f := m.co.NewFrame()
	f.fn = iter.fn
	f.iter = iter
	f.caps = iter.captures
	f.tryCatches = iter.tryCatches
	f.defers = iter.defers
	f.nRet = nret
	f.nLocals = iter.nlocals
	f.ip = iter.ip
	f.bp = iter.bp

	// The body is about to run on iter.stack, so the stack of the frames below
	// is only reachable through the frame from here on: record it, for the
	// inspection API.
	f.hostStack = rstack
	f.hostSp = rsp

	m.co.stack = iter.stack
	m.co.sp = iter.sp

	iter.running = true
	iter.resumes++
	err := m.runFrame(f)
	iter.running = false
	if err != nil {
		m.co.stack = rstack
		m.co.sp = rsp
		return false, err
	}

	if iter.ip == -1 {
		m.co.stack = rstack
		m.co.sp = rsp
		return false, nil
	}

	copy(rstack[rsp:], m.co.stack[m.co.sp-nret:m.co.sp])
	iter.sp = m.co.sp - nret
	iter.stack = m.co.stack // It may have grown.
	m.co.stack = rstack
	m.co.sp = rsp + nret
	return true, nil
}

func (m *VM) runFrame(frame *frame) error {
	m.co.PushFrame(frame)
	return m.resume()
}

func (m *VM) resume() (err error) {
	for {
		err := m.resumeWithoutRecovery()
		if err == nil {
			iter := m.co.frame.iter
			if iter != nil && iter.ip != -1 {
				// Iterator yielded; defers persist on the iterator and run
				// only at end-of-life (OpIterRet, error escape, or Close).
				m.co.PopFrame()
				return nil
			}
			err = m.runDefers(deferringOnReturn)
			if iter != nil {
				iter.closed = true
			}
			m.co.PopFrame()
			return err
		}

		// Update the current frame's ip so that the stack trace created by
		// wrapRuntimeError will reflect the current position.
		m.co.frame.ip = m.co.ip
		rerr := wrapRuntimeError(m, &err)
		err = rerr

		// An error with a type is caught by the first clause that catches it, in
		// the innermost try that has one (see findCatch). A fault, an error with no
		// type, is never offered to a clause of the program: only to the entries
		// that the compiler added around the for loops, whose handlers close the
		// iterator and throw the same fault again (see findImplicitCatch). It goes
		// on to the next one, and then to the caller, so it closes the iterator of
		// every loop that it leaves.
		var tc tryCatch
		var base int
		var caught bool
		if rerr.Recoverable() {
			tc, base, caught = findCatch(m.co.frame, len(m.co.frame.tryCatches), rerr)
		} else {
			tc, base, caught = findImplicitCatch(m.co.frame, len(m.co.frame.tryCatches))
		}

		if !caught {
			derr := m.runDefers(deferringOnError)
			if derr != nil {
				// A defer failed while the error unwinds the frame: CleanupError says
				// which of the two goes on. When the error that was unwinding does,
				// the error of the defer is folded into its text, and the next frame
				// up collapses the pair back to the original (specs/vm.md, "Bugs and
				// quirks"). When the fault of the defer does, it is the error of the
				// frame as it is: it has been raised and wrapped already, in the
				// frame of the defer.
				kept := CleanupError(err, derr)
				if kept == err {
					err = fmt.Errorf(
						"defer threw error:\n%v\n"+
							"while handling error:\n%w",
						derr, err)
				} else {
					err = kept
				}
			}
			if iter := m.co.frame.iter; iter != nil {
				iter.ip = -1
				iter.closed = true
				iter.defers = nil
			}
			m.co.PopFrame()
			return err
		}

		// The try statement that caught the error is left, and so are the ones
		// inside it that did not catch it: their entries are above base.
		m.co.frame.tryCatches = m.co.frame.tryCatches[:base]
		m.co.ip = tc.CatchAddr
		m.co.sp = m.co.frame.bp + m.co.frame.nLocals + 1
		m.co.stack[m.co.sp-1] = rerr
	}
}

// runDefers calls the defers of the current frame, last first, and returns the
// error of the first one that fails, which leaves the rest uncalled. mode says
// why: the frame is marked with it while its defers run, because that decides
// what DebugWillCatch makes of an error raised in them. The frame's try blocks
// are not consulted for such an error, whatever mode is: the frame is leaving
// (resume pops it as soon as runDefers returns), so an error that escapes a
// defer goes to the frame's caller, or, if the frame was unwinding an error of
// its own, is absorbed by that one, unless it is a fault and that one is not
// (CleanupError).
func (m *VM) runDefers(mode deferMode) error {
	f := m.co.frame
	if len(f.defers) == 0 {
		return nil
	}
	f.deferring = mode
	for i := len(f.defers) - 1; i >= 0; i-- {
		deferred := f.defers[i]
		_, err := m.Call(deferred, nil, 0)
		if err != nil {
			return err
		}
	}
	return nil
}

// processInterrupt runs before every instruction. The fast path is one atomic
// load and one compare with zero, and it must stay small enough for the
// compiler to inline it into the interpreter loop: when it was a single
// function it did not inline, and every instruction paid for a call. Anything
// that makes it more expensive belongs in processInterruptSlow. A test guards
// that it still inlines.
func (m *VM) processInterrupt() {
	if atomic.LoadInt32(&m.interrupt) != 0 {
		m.processInterruptSlow()
	}
}

// processInterruptSlow handles the bits processInterrupt saw set. The injected
// error is delivered first. Then, if the debug bit is set and a debugger is
// attached, OnTrap is called, unless the delivery left an error pending for the
// running coroutine: the loop is about to return that error instead of executing
// the instruction, so there is nothing to trap before. OnTrap is not called
// either while a debugger evaluation runs (DebugEvaluating), whichever coroutine
// is the running one: the debug bit may stay set through an evaluation, and this
// is where its effect is held off.
func (m *VM) processInterruptSlow() {
	bits := atomic.LoadInt32(&m.interrupt)
	if bits&intrError != 0 {
		m.takeInjectedError()
	}
	if bits&intrDebug != 0 && m.dbg != nil && m.co.pendingErr == nil && !m.DebugEvaluating() {
		m.dbg.OnTrap(m)
	}
}

// takeInjectedError hands the errors injected from outside to the coroutines that
// are to surface them: the one SignalError injected, to every coroutine, and the
// one that the abort of a debugger evaluation addressed to its scratch coroutine
// alone (debugEval.Take). It clears only intrError: intrDebug is sticky.
//
// When it takes the error of SignalError it also cancels the blocked fibers, as
// SignalError itself did. SignalError reached only the fibers that were blocked
// at that moment; one that blocked afterwards, and before this took the error,
// would otherwise be left to finish its operation. See Block.
func (m *VM) takeInjectedError() {
	atomic.AndInt32(&m.interrupt, ^intrError)

	var err error
	m.mu.Lock()
	if m.injectedErr != nil {
		err = m.injectedErr
		m.injectedErr = nil
	}
	m.mu.Unlock()

	if err != nil {
		m.sched.ForEachFiber(func(f *fiber.Fiber) {
			co := f.Data.(*coroutine)
			co.pendingErr = err
		})
		m.sched.CancelBlocked()
	}

	// After the other, so that the abort of an evaluation, which is not
	// recoverable, is what the scratch coroutine surfaces when both are there.
	e := m.eval.Load()
	if e != nil {
		co, evalErr := e.Take()
		if evalErr != nil {
			co.pendingErr = evalErr
		}
	}
}

// takeInterruptError is processInterrupt for the places where the interpreter
// loop ends. It delivers an injected error but never traps: no instruction
// follows, and co.ip is the stale ip of the one that just ran, so a trap would
// report it a second time.
func (m *VM) takeInterruptError() {
	if atomic.LoadInt32(&m.interrupt)&intrError != 0 {
		m.takeInjectedError()
	}
}

func (m *VM) resumeWithoutRecovery() (err error) {
	defer func() {
		m.takeInterruptError()
		if m.co.pendingErr != nil {
			err = m.co.pendingErr
			m.co.pendingErr = nil
		}
	}()

	for {
		m.processInterrupt()
		if m.co.pendingErr != nil {
			return m.co.pendingErr
		}

		instr := m.co.instrs[m.co.ip]

	dispatch:
		switch instr.opc {
		case OpNop:

		case OpJump:
			m.co.ip = int(instr.op1) - 1

		case OpJumpIfTrue:
			v := m.co.stack[m.co.sp-1]
			m.co.sp--
			b := CoerceToBool(v)
			if b {
				m.co.ip = int(instr.op1) - 1
			}

		case OpJumpIfFalse:
			v := m.co.stack[m.co.sp-1]
			m.co.sp--
			b := CoerceToBool(v)
			if !b {
				m.co.ip = int(instr.op1) - 1
			}

		case OpDup:
			m.co.stack[m.co.sp] = m.co.stack[m.co.sp-1]
			m.co.sp++

		case OpPop:
			m.co.sp -= int(instr.op1)

		case OpCall:
			nret := int(instr.op2)
			narg := int(instr.op1 & CallArgCountMask)
			expand := (instr.op1 & CallExpandFlag) != 0

			if expand {
				if narg == 0 {
					return fmt.Errorf("assert: zero arguments in expansion")
				}
				lastArg := m.co.stack[m.co.sp-1]
				if lastArg != nil {
					arr, ok := lastArg.(*List)
					if !ok {
						return fmt.Errorf("cannot expand %v argument", TypeName(lastArg))
					}
					// The expanded arguments are not part of the frame's
					// statically computed bound.
					err = m.co.Reserve(len(arr.list) + nret)
					if err != nil {
						return err
					}
					copy(m.co.stack[m.co.sp-1:], arr.list)
					m.co.sp += len(arr.list) - 1
					narg += len(arr.list) - 1
				} else {
					m.co.sp--
					narg--
				}
			}

			callable := m.co.stack[m.co.sp-narg-1]
			rsp := m.co.sp - narg - 1 + nret
			err = m.call(callable, narg, nret)
			if err != nil {
				return err
			}
			if nret > 0 {
				rets := m.co.stack[m.co.sp-nret : m.co.sp]
				copy(m.co.stack[rsp-nret:], rets)
			}
			m.co.sp = rsp

		case OpNil:
			m.co.stack[m.co.sp] = nil
			m.co.sp++

		case OpNewClosure:
			capN := int(instr.op2)
			fn := int(instr.op1)

			var caps []ValueRef
			if capN > 0 {
				caps = make([]ValueRef, capN)
				for i, capture := range m.co.stack[m.co.sp-capN : m.co.sp] {
					caps[i] = capture.(ValueRef)
				}
				m.co.sp -= capN
			}

			closure := &Closure{
				fn:   m.co.frame.fn.pkg.Literals[fn].(*Fn),
				caps: caps,
			}
			m.co.stack[m.co.sp] = closure
			m.co.sp++

		case OpNewIter:
			capN := int(instr.op2)
			fn := int(instr.op1 & 0x00ffffff)
			iterNRet := int(instr.op1 & 0xff000000 >> 24)

			var caps []ValueRef
			if capN > 0 {
				caps = make([]ValueRef, capN)
				for i, capture := range m.co.stack[m.co.sp-capN : m.co.sp] {
					caps[i] = capture.(ValueRef)
				}
				m.co.sp -= capN
			}

			iter := &ILIterator{
				fn:       m.co.frame.fn.pkg.Literals[fn].(*Fn),
				captures: caps,
				iterNRet: iterNRet,
			}

			m.co.stack[m.co.sp] = iter
			m.co.sp++

		case OpNewInt:
			m.co.stack[m.co.sp] = NewInt(int64(instr.op1))
			m.co.sp++

		case OpNewBool:
			m.co.stack[m.co.sp] = NewBool(instr.op1 != 0)
			m.co.sp++

		case OpNewMap:
			m.co.stack[m.co.sp] = NewMap()
			m.co.sp++

		case OpNewArray:
			m.co.stack[m.co.sp] = NewList()
			m.co.sp++

		case OpLoadGlobal:
			m.co.stack[m.co.sp] = m.co.globals[int(instr.op1)]
			m.co.sp++

		case OpLoadPkgGlobal:
			pkg := m.co.pkg.Deps[int(instr.op2)]
			m.co.stack[m.co.sp] = pkg.globals[int(instr.op1)]
			m.co.sp++

		case OpLoadLocal:
			m.co.stack[m.co.sp] = m.co.stack[m.co.frame.bp+int(instr.op1)]
			m.co.sp++

		case OpLoadLocalDeref:
			m.co.stack[m.co.sp] = *m.co.stack[m.co.frame.bp+int(instr.op1)].(ValueRef).Ref
			m.co.sp++

		case OpLoadArg:
			m.co.stack[m.co.sp] = m.co.stack[m.co.frame.bp-m.co.frame.argSlots+int(instr.op1)]
			m.co.sp++

		case OpLoadArgDeref:
			m.co.stack[m.co.sp] = *m.co.stack[m.co.frame.bp-m.co.frame.argSlots+int(instr.op1)].(ValueRef).Ref
			m.co.sp++

		case OpLoadCapture:
			m.co.stack[m.co.sp] = *m.co.frame.caps[int(instr.op1)].Ref
			m.co.sp++

		case OpLoadCaptureBox:
			m.co.stack[m.co.sp] = m.co.frame.caps[int(instr.op1)]
			m.co.sp++

		case OpLoadLiteral:
			pkg := m.co.pkg.Deps[int(instr.op2)]
			m.co.stack[m.co.sp] = pkg.Literals[int(instr.op1)]
			m.co.sp++

		case OpEvalBinOp:
			// The operator of a type can run code, which uses the stack above sp
			// and can replace the stack: sp stays above the operands until it has
			// returned, and the result is written to the stack as it is then.
			// OpUnaryMinus, OpLoadIndex and OpStoreIndex do the same.
			op := Op(instr.op1)
			res, err := m.EvalOp(op, m.co.stack[m.co.sp-2], m.co.stack[m.co.sp-1])
			if err != nil {
				return err
			}
			m.co.stack[m.co.sp-2] = res
			m.co.sp--

		case OpMatchList:
			list, ok := m.co.stack[m.co.sp-1].(*List)
			m.co.stack[m.co.sp-1] = NewBool(
				ok && lengthMatches(list.Len(), int(instr.op1), instr.op2 != 0))

		case OpMatchMap:
			mp, ok := m.co.stack[m.co.sp-1].(*Map)
			m.co.stack[m.co.sp-1] = NewBool(
				ok && lengthMatches(mp.Len(), int(instr.op1), instr.op2 != 0))

		case OpMatchKey:
			// The compiler emits this only after an OpMatchMap that gave true, so
			// the assertion needs no check. A missing key and a key with nil differ
			// in the Bool only, which is why both are pushed.
			mp := m.co.stack[m.co.sp-2].(*Map)
			value, ok := mp.Get(m.co.stack[m.co.sp-1])
			m.co.stack[m.co.sp-2] = NewBool(ok)
			m.co.stack[m.co.sp-1] = value

		case OpNot:
			term := m.co.stack[m.co.sp-1]
			m.co.stack[m.co.sp-1] = NewBool(!CoerceToBool(term))

		case OpUnaryMinus:
			res, err := m.EvalOp(OpUMinus, m.co.stack[m.co.sp-1], nil)
			if err != nil {
				return err
			}
			m.co.stack[m.co.sp-1] = res

		case OpMapPutNoPop:
			mp := m.co.stack[m.co.sp-3].(*Map)
			key := m.co.stack[m.co.sp-2]
			val := m.co.stack[m.co.sp-1]
			mp.Put(key, val)
			m.co.sp -= 2

		case OpLoadIndex:
			res, err := m.Index(
				m.co.stack[m.co.sp-2],
				m.co.stack[m.co.sp-1],
				instr.op2&OptionalIndexFlag != 0)
			if err != nil {
				return err
			}
			m.co.stack[m.co.sp-2] = res
			m.co.sp--

		case OpArrayAppendNoPop:
			array := m.co.stack[m.co.sp-2].(*List)
			value := m.co.stack[m.co.sp-1]
			array.Add(value)
			m.co.sp--

		case OpArrayExpandElemNoPop:
			array := m.co.stack[m.co.sp-2].(*List)
			iterValue := m.co.stack[m.co.sp-1]
			m.co.sp--

			iter, err := MakeIterator(m, iterValue)
			if err != nil {
				return err
			}
			err = array.AddIter(m, iter)
			if err != nil {
				return err
			}

		case OpRet:
			nret := m.co.sp - (m.co.frame.bp + m.co.frame.nLocals)
			if m.co.frame.nRet > nret {
				return fmt.Errorf(
					"function was expected to return at least %v values, "+
						"but returned only %v",
					m.co.frame.nRet, nret)
			}
			if nret > m.co.frame.nRet {
				m.co.sp -= (nret - m.co.frame.nRet)
			}
			return nil

		case OpStoreLocal:
			m.co.sp--
			m.co.stack[m.co.frame.bp+int(instr.op1)] = m.co.stack[m.co.sp]

		case OpStoreLocalDeref:
			m.co.sp--
			*m.co.stack[m.co.frame.bp+int(instr.op1)].(ValueRef).Ref = m.co.stack[m.co.sp]

		case OpStoreArg:
			m.co.sp--
			m.co.stack[m.co.frame.bp-m.co.frame.argSlots+int(instr.op1)] = m.co.stack[m.co.sp]

		case OpStoreArgDeref:
			m.co.sp--
			*m.co.stack[m.co.frame.bp-m.co.frame.argSlots+int(instr.op1)].(ValueRef).Ref = m.co.stack[m.co.sp]

		case OpStoreGlobal:
			m.co.sp--
			m.co.globals[int(instr.op1)] = m.co.stack[m.co.sp]

		case OpStoreCapture:
			m.co.sp--
			*m.co.frame.caps[int(instr.op1)].Ref = m.co.stack[m.co.sp]

		case OpStoreIndex:
			err = m.SetIndex(
				m.co.stack[m.co.sp-2],
				m.co.stack[m.co.sp-1],
				m.co.stack[m.co.sp-3])
			if err != nil {
				return err
			}
			m.co.sp -= 3

		case OpInitCallFrame:
			// Pad declared parameters the caller omitted with nil so every
			// parameter owns a stack slot and behaves like a local that
			// defaults to nil and can be assigned freely. nArg keeps the
			// caller-provided count (reported by narg()/args()); argSlots is
			// the padded width used to address parameters relative to bp.
			//
			// This is also the only place bytecode pushes are checked for
			// overflow: the frame's whole operand-stack need is known up
			// front (see computeMaxStack).
			fn := m.co.frame.fn
			nLocals := int(instr.op1)
			padding := max(fn.minArgs-m.co.frame.argSlots, 0)
			if len(m.co.callStack) > maxCallDepth {
				return ErrStackOverflow
			}
			err = m.co.Reserve(padding + nLocals + fn.maxStack)
			if err != nil {
				return err
			}
			for nParams := fn.minArgs; m.co.frame.argSlots < nParams; m.co.frame.argSlots++ {
				m.co.stack[m.co.sp] = nil
				m.co.sp++
			}
			m.co.frame.nLocals = nLocals
			m.co.frame.bp = m.co.sp
			m.co.sp += m.co.frame.nLocals
			for i := m.co.frame.bp; i < m.co.sp; i++ {
				m.co.stack[i] = nil
			}

		case OpMakeIter:
			v := m.co.stack[m.co.sp-1]
			switch v.(type) {
			case Iterator:
				// Ready to go.
			case nil:
				m.co.stack[m.co.sp-1] = NewIterator(emptyIter, nil, 1)
			default:
				iterate := v.Type().traits.Iterate
				if iterate == nil {
					return fmt.Errorf(
						"cannot iterate over value of type %q", TypeName(v))
				}
				iter, err := iterate(m, v)
				if err != nil {
					return err
				}
				m.co.stack[m.co.sp-1] = iter
			}

		case OpBeginTry:
			// op2 is the number of entries that the same try statement has pushed
			// before this one, so the statement's entries start that far down.
			tryCatches := m.co.frame.tryCatches
			m.co.frame.tryCatches = append(tryCatches,
				newTryCatch(int(instr.op1), nil, len(tryCatches)-int(instr.op2)))

		case OpBeginTryIs:
			errType, ok := m.co.stack[m.co.sp-1].(*Type)
			if !ok {
				return fmt.Errorf("catch: a value of type %v is not an error type",
					TypeName(m.co.stack[m.co.sp-1]))
			}
			if !errType.IsErrorType() {
				return fmt.Errorf("catch: %v is not an error type", errType)
			}
			m.co.sp--
			tryCatches := m.co.frame.tryCatches
			m.co.frame.tryCatches = append(tryCatches,
				newTryCatch(int(instr.op1), errType, len(tryCatches)-int(instr.op2)))

		case OpEndTry:
			// The entries of this try statement are on top, and they start at the
			// base of any of them.
			tryCatches := m.co.frame.tryCatches
			m.co.frame.tryCatches = tryCatches[:tryCatches[len(tryCatches)-1].Base()]
			m.co.ip = int(instr.op1) - 1

		case OpSwap:
			i1 := m.co.sp - 1
			i2 := i1 - int(instr.op1)
			m.co.stack[i1], m.co.stack[i2] = m.co.stack[i2], m.co.stack[i1]

		case OpThrow:
			errVal := m.co.stack[m.co.sp-1]
			m.co.sp--
			switch v := errVal.(type) {
			case *RuntimeError:
				return v
			case String:
				// throw "s" is throw error.Error("s").
				return NewError(RootErrorType, v.String(), nil)
			default:
				// A fault: a plain error, so that no clause catches it.
				return fmt.Errorf("cannot throw %q: throw takes an error or a string",
					TypeName(errVal))
			}

		case OpDefer:
			deferClosure, ok := m.co.stack[m.co.sp-1].(*Closure)
			if !ok {
				return fmt.Errorf("cannot defer %q", TypeName(m.co.stack[m.co.sp-1]))
			}
			m.co.sp--
			m.co.frame.defers = append(m.co.frame.defers, deferClosure)

		case OpSlice:
			res, err := m.Slice(
				m.co.stack[m.co.sp-3],
				m.co.stack[m.co.sp-2],
				m.co.stack[m.co.sp-1])
			if err != nil {
				return err
			}
			m.co.stack[m.co.sp-3] = res
			m.co.sp -= 2

		case OpIterYield:
			nret := m.co.sp - (m.co.frame.bp + m.co.frame.nLocals)
			if nret < m.co.frame.nRet {
				return fmt.Errorf(
					"iterator was expected to yield at least %v values, "+
						"but yielded only %v",
					m.co.frame.nRet, nret)
			}

			iter := m.co.frame.iter
			iter.tryCatches = m.co.frame.tryCatches
			iter.defers = m.co.frame.defers
			iter.nlocals = m.co.frame.nLocals
			iter.bp = m.co.frame.bp
			iter.ip = m.co.ip + 1

			if nret > m.co.frame.nRet {
				m.co.sp -= (nret - m.co.frame.nRet)
			}

			return nil

		case OpIterRet:
			m.co.frame.iter.ip = -1
			return nil

		case OpLiftArg:
			slot := m.co.frame.bp - m.co.frame.argSlots + int(instr.op1)
			lifted := ValueRef{new(Value)}
			*lifted.Ref = m.co.stack[slot]
			m.co.stack[slot] = lifted

		case OpInitLocal:
			m.co.stack[m.co.frame.bp+int(instr.op1)] = nil

		case OpInitLiftedLocal:
			m.co.stack[m.co.frame.bp+int(instr.op1)] = ValueRef{new(Value)}

		case OpInitGlobal:
			m.co.globals[int(instr.op1)] = nil

		case OpBreak:
			// A breakpoint was patched over this instruction (Fn.PatchBreak), so
			// m.dbg is not nil. OnBreak returns the original, which is dispatched
			// without being fetched again: resuming from a breakpoint needs no
			// unpatching and no single-step, and a program with no patches never
			// looks for one. OnBreak must never return OpBreak: this would loop
			// here forever. instr is declared above the label because this
			// assigns it.
			instr = m.dbg.OnBreak(m)
			goto dispatch

		default:
			panic("invalid instruction")
		}

		if debugStackCheck {
			f := m.co.frame
			if f.fn != nil && m.co.sp > f.bp+f.nLocals+f.fn.maxStack {
				panic(fmt.Sprintf(
					"assert: operand stack exceeds computed bound after %v at ip %v",
					instr.opc, m.co.ip))
			}
		}

		m.co.ip++
	}
}

// SignalError injects err into the running program: every coroutine surfaces it
// at its next instruction, and every blocked coroutine is woken up so that it
// gets there. It is safe to call from any goroutine; it is the one way into
// the program from outside the VM (Ctrl-C, for instance).
//
// An err that is or wraps a *RuntimeError is delivered as it is: a typed one
// (NewError, WrapError) is catchable by try/catch like a thrown error. Any other
// err is delivered as a fault, marked injected (RuntimeError.Injected): no clause
// catches it, not even catch-all, and the defers of every frame it leaves run. An
// interrupt (Ctrl-C) is such a fault. The error carries no stack trace when it is
// injected: the stack is captured where the interpreter raises it, on the VM's
// goroutine, and is that of the coroutine that raises it first. Capturing it here
// would read the state of the running coroutine from the wrong goroutine. That is
// also the point where Debugger.OnError is called for it, once, and where
// RuntimeError.Injected tells it apart from an error the program raised.
//
// Only one error is kept: if several are injected before the program surfaces
// the first, the last one wins.
//
// The VM takes over a *RuntimeError that it is given: it sets its stack when a
// coroutine raises it, on the VM's goroutine. The caller must not read the value
// or inject it again afterwards; it injects a new error each time.
//
// A coroutine that is stopped in a debugger hook when the error is injected, and
// goes on to call a function that blocks (sleep), is cancelled when it blocks:
// see Block.
func (m *VM) SignalError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.injectedErr = newInjectedRuntimeError(err)
	atomic.OrInt32(&m.interrupt, intrError)
	m.sched.CancelBlocked()
}

func (m *VM) GetCallerNArg() int {
	if len(m.co.callStack) < 2 {
		return 0
	}
	return m.co.callStack[len(m.co.callStack)-2].nArg
}

// GetArg returns argument i of the native function that is running, as its
// caller gave it, and nil when there are fewer.
func (m *VM) GetArg(i int) Value {
	f := m.co.frame
	if i >= f.nArg {
		return nil
	}
	// The arguments stay below the frame while the function runs, also in the
	// larger stack that a call which it makes can replace this one with.
	return m.co.stack[f.bp-f.argSlots+i]
}

// GetCallerArgs returns the arguments of the function that called the native
// function that is running, in a new slice. A parameter that a closure captured is
// in a box, which never leaves the VM: its value is returned, as it is now.
func (m *VM) GetCallerArgs() []Value {
	if len(m.co.callStack) < 2 {
		return nil
	}
	f := m.co.callStack[len(m.co.callStack)-2]
	base := f.bp - f.argSlots
	args := slices.Clone(m.co.stack[base : base+f.nArg])
	for i, arg := range args {
		ref, ok := arg.(ValueRef)
		if ok {
			args[i] = *ref.Ref
		}
	}
	return args
}

func (m *VM) GetStackInfo() []FrameInfo {
	stack := make([]FrameInfo, 0, len(m.co.callStack))
	for i := 0; i < len(m.co.callStack); i++ {
		stack = append(stack, m.GetFrameInfo(m.GetFrameCrumb(i)))
	}
	return stack
}

func (m *VM) GetFrameCrumb(n int) FrameCrumb {
	if n >= len(m.co.callStack) {
		return FrameCrumb{}
	}
	frame := m.co.callStack[len(m.co.callStack)-n-1]
	return FrameCrumb{
		fn:    frame.fn,
		ip:    frame.ip,
		extFn: frame.extFn,
	}
}

func (m *VM) GetFrameInfo(crumb FrameCrumb) FrameInfo {
	if crumb.fn != nil {
		loc := m.getLocation(crumb.fn, crumb.ip)
		if loc == nil {
			return FrameInfo{
				Filename: "???",
				Line:     0,
				Func:     "???",
			}
		}
		pkg := crumb.fn.pkg
		return FrameInfo{
			Filename: pkg.Literals[loc.filename].(String).String(),
			Line:     loc.lineNum,
			Func:     pkg.Literals[loc.fn].(String).String(),
		}
	}
	if nativeFn, ok := crumb.extFn.(*NativeFn); ok {
		return FrameInfo{
			Func: nativeFn.Name(),
		}
	}
	if crumb.extFn != nil {
		// A callable value that is not a function has no name. The frame of the
		// call of a type is named after the type, and that of any other value,
		// such as a writer, after the type of the value.
		name := TypeName(crumb.extFn)
		t, ok := crumb.extFn.(*Type)
		if ok {
			name = t.String()
		}
		return FrameInfo{
			Func: name,
		}
	}
	return FrameInfo{
		Filename: "???",
		Line:     0,
		Func:     "???",
	}
}

// getLocation returns the position table entry that covers ip: the last entry
// that starts at or before it. It returns nil if the function has no entries or
// if ip is before the first one. The latter cannot happen for a valid ip of a
// compiled function, whose first entry is at ip 0.
func (m *VM) getLocation(fn *Fn, ip int) *Location {
	locs := fn.locations
	// Find the first entry that starts after ip. The entries are sorted by ip.
	i := sort.Search(len(locs), func(i int) bool { return locs[i].ip > ip })
	if i == 0 {
		return nil
	}
	return &locs[i-1]
}

func (m *VM) shutdown() {
	m.mu.Lock()
	m.shuttingDown = true
	closers := make([]Closer, 0, len(m.closers))
	for c := range m.closers {
		closers = append(closers, c)
	}
	m.mu.Unlock()

	// Close outside the lock so a Close that calls back into
	// UnregisterCloser does not deadlock.
	for _, c := range closers {
		c.Close()
	}
}
