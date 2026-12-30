package vm

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/dcaiafa/bag3l/internal/fiber"
)

// This file is the inspection API of the debugger: read and write access to the
// state of a program that is stopped. It is what the engine uses, from a
// Debugger hook, to list the coroutines, walk their call stacks and read and
// change the variables, the operand stacks, the captures, the globals and the
// generators of the program.
//
// # The world is stopped
//
// Everything here is valid only while the world is stopped: when no goroutine is
// executing Bag3l code. That is the case:
//
//   - Inside a Debugger hook, on the goroutine the hook runs on, which is the
//     goroutine of the coroutine that hit the stop. Nothing else executes: hooks
//     run synchronously, and a hook stops the world by not returning.
//   - On any other goroutine, while the coroutine that hit the stop is parked
//     inside its hook. Something has to order the calls after the park, and the
//     resumption after the calls: a channel operation, a mutex, anything the Go
//     memory model counts. The engine also holds the scheduler
//     (fiber.Scheduler.Hold), so that a coroutine that finishes a blocking
//     operation is not dispatched.
//   - On any goroutine, while the scheduler is held and no fiber is active: every
//     coroutine is blocked in a native function (the idle channel of Hold is
//     closed, and receiving from it orders the calls after everything the
//     coroutines did). The coroutines that are blocked are as inspectable as any
//     other. Releasing the scheduler (fiber.Scheduler.Release) is what orders the
//     calls before they run again.
//
// Nothing here locks, except the enumeration of the coroutines
// (VM.DebugCoroutines), which takes the scheduler's mutex for as long as it takes
// to list the fibers. Called while the program runs, the functions race with the
// interpreter and what they return means nothing. Every handle (DebugCoroutine,
// DebugFrame) and every snapshot is good until the program runs again, and not
// after: the API never checks that a handle still describes what it did.
//
// # Coroutines are explicit
//
// No function here depends on VM.co, the coroutine that is running, except
// VM.DebugCurrentCoroutine, whose job is to report it. Every other function takes
// the coroutine, or a frame of it, as a handle: during a debugger evaluation
// VM.co is a scratch coroutine, and when the world is idle it is stale.
//
// # Slots and backing arrays
//
// The slots of a frame live on an operand stack, a slice that the VM replaces
// when it grows. No function here returns, or keeps, a slice or a pointer into
// one: they read and write by index, through the stack that is current when they
// are called, and hand out copies of the values. A DebugFrame does not remember
// the stack either; it resolves its slots anew on every call, so a handle taken
// before the stack grew writes where the program reads.
//
// Which stack that is depends on the frame. A coroutine runs on its own stack,
// except while the body of a generator runs: it runs on the generator's stack
// (ILIterator.stack), and the stack of the frames below it is held only by the
// frame of the body, which records it (frame.hostStack and frame.hostSp, set by
// resumeILIterator). viewOf walks down the call stack and follows those links, so
// the frames below one generator body, below two nested ones, below a native
// function that resumed a generator, are all resolved against the stack they are
// on.

// Errors returned by the inspection API. They are wrapped with what went wrong (the
// index and the limit, say), so test for them with errors.Is.
var (
	// ErrNoSuchFrame is returned for a frame index that is out of range for the
	// coroutine, and for a handle that is not one.
	ErrNoSuchFrame = errors.New("no such frame")

	// ErrNoSuchSlot is returned for an argument, local or temporary slot that the
	// frame does not have: an index out of range, or an unknown slot kind. A
	// native frame has no locals.
	ErrNoSuchSlot = errors.New("no such slot")

	// ErrNoSuchCapture is returned for a capture index that the frame does not
	// have. A native frame has no captures.
	ErrNoSuchCapture = errors.New("no such capture")

	// ErrNoSuchGlobal is returned for a global index that the package does not
	// have, which includes every index until a VM has been created for the program,
	// since that is what allocates the globals.
	ErrNoSuchGlobal = errors.New("no such global")

	// ErrNoSuchVariable is returned when the debug table of the frame's function
	// declares no parameter or local with that index or slot, and for a VarOrigin
	// of no kind.
	ErrNoSuchVariable = errors.New("no such variable")

	// ErrNativeFrame is returned when a variable is asked of the frame of a
	// native function: it has arguments, which are slots, and nothing else.
	ErrNativeFrame = errors.New("a native frame has no variables")

	// ErrSlotIsBox is returned for a write to a raw slot that currently holds a
	// box (a ValueRef), which is the slot of a lifted variable. Writing it would
	// replace the box that closures share with the frame, and cut the variable
	// off from them. Write the variable (DebugFrame.SetVar) instead.
	ErrSlotIsBox = errors.New("the slot holds a box")

	// ErrUninitialized is returned for a lifted local whose declaration has not
	// run: the slot holds nil, and not yet the box that OpInitLiftedLocal puts
	// there. It has no value and cannot be written.
	ErrUninitialized = errors.New("the variable is not initialized")

	// ErrNotSuspended is returned for the frame of a generator that is not
	// suspended: it has not started, it has finished, or it is running, in which
	// case its body is a frame of the coroutine that runs it.
	ErrNotSuspended = errors.New("the generator is not suspended")

	// ErrInconsistentFrame is returned when the registers of a frame do not
	// describe regions of its operand stack, which only happens if the VM is
	// not where the API assumes it is, or the handle is stale.
	ErrInconsistentFrame = errors.New("the frame's registers are inconsistent")

	// ErrNoBox is returned for the zero ValueRef, which has no cell.
	ErrNoBox = errors.New("the box has no cell")
)

// CoroutineState is the state of a coroutine, as DebugCoroutineInfo reports it.
type CoroutineState int

const (
	// CoroutineRunning is the state of the coroutine that hit the stop: the one the
	// scheduler has as its active fiber, which is parked inside a hook, or the
	// one that is parked underneath an evaluation. When the world is idle, no
	// coroutine is running.
	CoroutineRunning CoroutineState = iota + 1

	// CoroutineReady is the state of a coroutine that is waiting to be
	// dispatched: it started another coroutine (it is inside co.start), or the
	// native function it was blocked in has finished. The world being stopped, it
	// stays there.
	CoroutineReady

	// CoroutineBlocked is the state of a coroutine that is inside a native
	// function that blocks (sleep, I/O, a subprocess), which has not finished.
	CoroutineBlocked
)

// String returns the lower case name of the state, as the debugger shows it. It
// can be called at any time.
func (s CoroutineState) String() string {
	switch s {
	case CoroutineRunning:
		return "running"
	case CoroutineReady:
		return "ready"
	case CoroutineBlocked:
		return "blocked"
	default:
		return fmt.Sprintf("CoroutineState(%d)", int(s))
	}
}

// coroutineStateOf converts the state the scheduler reports for a fiber.
func coroutineStateOf(s fiber.State) CoroutineState {
	switch s {
	case fiber.Running:
		return CoroutineRunning
	case fiber.Ready:
		return CoroutineReady
	case fiber.Blocked:
		return CoroutineBlocked
	default:
		return 0
	}
}

// DebugCoroutine is a handle to a coroutine of the program. It is a small value,
// comparable, and the zero value is not a coroutine: its ID is 0 and it has no
// frames. Get one from VM.DebugCoroutines or VM.DebugCurrentCoroutine. A handle
// is valid only while the world is stopped (see DebugCoroutines): it is no good
// once the program has run, and in particular it does not tell that the
// coroutine has exited, which it shows only as having no frames.
type DebugCoroutine struct {
	co *coroutine

	// state is the state the coroutine had when the handle was made. It is the one
	// thing a handle remembers, because it is not the coroutine's own: it is the
	// scheduler's, and it is read in one go for all coroutines (see
	// fiber.Scheduler.Snapshot).
	state CoroutineState
}

// DebugCoroutineInfo describes a coroutine at the time DebugCoroutine.Info was
// called, except State, which is the state it had when the handle was made.
type DebugCoroutineInfo struct {
	// ID is the id of the coroutine's fiber, which is the id that Debugger.OnCoroutineStart
	// and OnCoroutineExit report for it, and the debugger's thread id. The main
	// coroutine is 1.
	ID uint32

	// State is CoroutineRunning for the coroutine that hit the stop,
	// CoroutineReady for one that is waiting to be dispatched, and CoroutineBlocked
	// for one that is blocked in a native function. A coroutine that is blocked
	// when the world stops can become ready while it is stopped, when its
	// blocking operation finishes: the handle keeps the state it was made with.
	State CoroutineState

	// Entry is the function the coroutine started with: the function of its
	// outermost frame. It is the main function of the program for coroutine 1.
	Entry *Fn

	// BlockedIn is the native function the coroutine is blocked in, which is the
	// callee of its innermost frame, for a coroutine whose State is
	// CoroutineBlocked. For a *NativeFn, Name is the name of its Go function, as in
	// a stack trace. It is nil in every other state. A coroutine can only block in
	// a native function, so the innermost frame of a blocked coroutine is the
	// native frame.
	BlockedIn Value

	// NumFrames is the number of frames on the coroutine's call stack: the call
	// depth.
	NumFrames int
}

// programCoroutine returns the program's coroutine that runs on fiber f, or false
// if the fiber is not one.
//
// It is the one place of the inspection API that knows what a fiber's Data is.
// The debugger runs its evaluations on fibers of its own (VM.DebugEval), whose
// coroutine is a scratch coroutine: it shows up in the scheduler while the
// evaluation runs, and the enumeration must not report it. This is where it is
// told apart.
func programCoroutine(f *fiber.Fiber) (*coroutine, bool) {
	co, ok := f.Data.(*coroutine)
	if !ok || co.scratch {
		return nil, false
	}
	return co, true
}

// DebugCoroutines returns a handle for every coroutine that is alive, ordered by
// id: the one that hit the stop, which is running, those waiting to be dispatched
// and those blocked in native functions. A coroutine that has exited is not in
// it, and neither is one that is exiting: the one inside Debugger.OnCoroutineExit
// has no frames left. The engine learns of exits from that hook. Nor is the
// scratch coroutine of a debugger evaluation (VM.DebugEval) while the evaluation
// runs: it is the debugger's and not the program's. The coroutines that an
// evaluation started are listed like any other.
//
// It is valid only while the world is stopped, which is when no coroutine is
// executing Bag3l code. That is the case inside any Debugger hook (on the hook's
// own goroutine); on another goroutine while the coroutine that hit the stop is
// parked in its hook, provided the call is ordered after the park, and while the
// scheduler is held and no fiber is active. Nothing in the inspection API locks,
// except this function, which takes the scheduler's mutex to list the fibers. At
// any other time it returns what it can see, with the data races that implies.
//
// The states are those of one instant (the scheduler reports them together). They
// do not stay put while the world is stopped: a coroutine that is blocked can
// become ready when its native function returns, which holding the scheduler does
// not prevent.
func (m *VM) DebugCoroutines() []DebugCoroutine {
	var all []DebugCoroutine
	for _, st := range m.sched.Snapshot() {
		co, ok := programCoroutine(st.Fiber)
		if !ok || len(co.callStack) == 0 {
			continue
		}
		all = append(all, DebugCoroutine{co: co, state: coroutineStateOf(st.State)})
	}
	slices.SortFunc(all, func(a, b DebugCoroutine) int {
		return cmp.Compare(a.co.fiber.ID(), b.co.fiber.ID())
	})
	return all
}

// DebugCurrentCoroutine returns the coroutine that the running hook belongs to:
// the one whose fiber the hook is running on. It is the one function of the
// inspection API that reads VM.co, because reporting it is what it is for, and it
// is valid only in a Debugger hook, on the goroutine the hook runs on, while the
// world is stopped: the coroutine is reported as running. In OnCoroutineStart it
// is the new coroutine, with its function's frame and no instruction run; in
// OnCoroutineExit it is the exiting one, with no frames left. In OnExit it is the
// last coroutine that ran, which is stale, and ok is false only if no coroutine
// ever ran.
//
// During a debugger evaluation (VM.DebugEval, VM.DebugEvaluating) VM.co is the
// scratch coroutine, which is not one of the program's: in a hook that runs on it
// (OnBreak, at a site the expression reached) ok is false, and the handle is the
// zero one, so that no handle to the scratch coroutine gets out. In a hook that
// runs on a program coroutine that the evaluation started (OnCoroutineStart,
// OnCoroutineExit, OnBreak) it is that coroutine, as always.
func (m *VM) DebugCurrentCoroutine() (co DebugCoroutine, ok bool) {
	if m.co == nil || m.co.scratch {
		return DebugCoroutine{}, false
	}
	return DebugCoroutine{co: m.co, state: CoroutineRunning}, true
}

// ID returns the id of the coroutine: the id of its fiber. It is 0 for the zero
// handle.
func (c DebugCoroutine) ID() uint32 {
	if c.co == nil {
		return 0
	}
	return c.co.fiber.ID()
}

// Info describes the coroutine. It is valid only while the world is stopped (see
// VM.DebugCoroutines). For the zero handle it returns the zero DebugCoroutineInfo.
func (c DebugCoroutine) Info() DebugCoroutineInfo {
	if c.co == nil {
		return DebugCoroutineInfo{}
	}
	info := DebugCoroutineInfo{
		ID:        c.co.fiber.ID(),
		State:     c.state,
		NumFrames: len(c.co.callStack),
	}
	if info.NumFrames > 0 {
		info.Entry = c.co.callStack[0].fn
		top := c.co.callStack[info.NumFrames-1]
		if c.state == CoroutineBlocked && top.fn == nil {
			info.BlockedIn = top.extFn
		}
	}
	return info
}

// NumFrames returns the number of frames on the coroutine's call stack: its call
// depth, which is len(callStack) and is what the debugger's step commands compare.
// It counts the frames of native functions, and the body of a running generator,
// which is a frame of its own. It is 0 for the zero handle and for a coroutine
// that has exited. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (c DebugCoroutine) NumFrames() int {
	if c.co == nil {
		return 0
	}
	return len(c.co.callStack)
}

// Frame returns the frame at index i of the coroutine's call stack. The index
// counts from the innermost frame, the one that is running or was when the
// coroutine stopped, which is index 0, as the debugger's stack trace shows it
// and as GetFrameCrumb counts. The outermost frame is NumFrames()-1. An index
// that is out of range gives ErrNoSuchFrame. It is valid only while the world is
// stopped (see VM.DebugCoroutines), and so is the frame.
func (c DebugCoroutine) Frame(i int) (DebugFrame, error) {
	n := c.NumFrames()
	if i < 0 || i >= n {
		return DebugFrame{}, fmt.Errorf("%w: %d (the coroutine has %d)", ErrNoSuchFrame, i, n)
	}
	return DebugFrame{co: c.co, index: i}, nil
}

// Frames returns every frame of the coroutine, innermost first: Frames()[i] is
// Frame(i). It is nil for the zero handle and for a coroutine that has exited.
// It is valid only while the world is stopped (see VM.DebugCoroutines), and so
// are the frames.
func (c DebugCoroutine) Frames() []DebugFrame {
	n := c.NumFrames()
	if n == 0 {
		return nil
	}
	frames := make([]DebugFrame, n)
	for i := range frames {
		frames[i] = DebugFrame{co: c.co, index: i}
	}
	return frames
}

// DebugFrame is a handle to a frame of a coroutine's call stack, or to the frame
// of a generator that is suspended (ILIterator.DebugFrame). It reads and writes
// the frame's slots, variables and captures, and is valid only while the world is
// stopped (see VM.DebugCoroutines): it remembers where the frame is, as an index
// into the coroutine's call stack, and nothing about what the frame holds, so
// every call looks at the program as it is when the call is made. That is also
// why a handle taken before the program ran again must not be used: the frame at
// the index may be another one by then, and the API cannot tell. The zero value
// is not a frame, and all of its methods return ErrNoSuchFrame.
type DebugFrame struct {
	co    *coroutine
	index int // From the innermost frame, which is 0.

	// iter is set for the frame of a suspended generator, which is not on any
	// coroutine's call stack: its slots are on the iterator's own stack.
	iter *ILIterator
}

// DebugFrameInfo describes a frame at the time DebugFrame.Info was called. It is
// a copy. The registers are those of the VM, with the exceptions noted on BP
// and SP, which are what the frame's slots are measured from.
type DebugFrameInfo struct {
	// Index is the position of the frame in the coroutine's call stack, counted from
	// the innermost frame, which is 0. It is -1 for the frame of a suspended
	// generator, which is not on a call stack.
	Index int

	// Fn is the Bag3l function the frame runs. For the body of a generator it is
	// the body, a function of kind FnKindIterBody, and not the function the user
	// wrote. Fn is nil for a native frame.
	Fn *Fn

	// Native is the function a native frame runs: a *NativeFn for a builtin, and
	// for the next function of a native iterator, or another value that can be
	// called, such as a writer. It is nil for a Bag3l frame.
	Native Value

	// Iter is the generator whose body the frame runs, when it is the frame of a
	// running generator, or of a suspended one (ILIterator.DebugFrame). It is nil
	// otherwise. A running generator's frame is on the call stack of the coroutine
	// that runs it, so this is how the engine finds it: look for the frame whose
	// Iter is the generator, in the frames of every coroutine.
	Iter *ILIterator

	// IP is the frame's instruction pointer.
	//
	// For the innermost frame of a coroutine it is the coroutine's current ip, which
	// the hook that stopped it leaves as: in OnTrap, the instruction about to
	// execute; in OnBreak, the same, which is the patched site (Instrs shows an
	// OpBreak there); in OnError, the instruction that failed; in
	// OnCoroutineStart, 0. For every other frame it is the ip the frame saved when
	// it made the call that the frame above it is running: the call instruction,
	// and not the one after it, to which the call returns. The frame below a
	// native frame, or below the body of a generator, is the same: the instruction
	// that called the native function, or that resumed the generator (an OpCall).
	//
	// For a suspended generator it is the ip where its body continues, after the
	// yield: the yield instruction is the one before.
	//
	// It is -1 for a native frame, which has no instructions.
	IP int

	// BP is the index of local slot 0 on the operand stack the frame lives on. The
	// frame's arguments are the ArgSlots slots below it, and its temporaries the
	// slots from BP+NLocals up to SP.
	//
	// The VM sets it in the first instruction of a function (OpInitCallFrame), so
	// for the innermost frame of a coroutine that has not run that instruction
	// (IP is 0) the register is stale. BP is then SP, where the first local will be
	// when the frame is set up, so that the arguments, which are all the frame has
	// at that point, are the ArgSlots slots below it, as for any frame. NLocals
	// is 0 until then, and parameters that the caller did not pass have not been
	// given their nil slots yet (ArgSlots is NArg).
	BP int

	// SP is the end of the frame's region of the operand stack: its slots are those
	// from BP-ArgSlots up to, not including, SP.
	//
	// For the innermost frame it is the coroutine's sp. For any other it cannot be
	// read off the frame, since the interpreter keeps sp only for the innermost one,
	// and it is derived from the frame above, where that frame's own region begins.
	// For a frame below a function it is that function's first argument slot
	// (its BP-ArgSlots), so the callable that the call instruction pushed is the
	// last slot of the caller's region, a temporary of the caller, and the arguments
	// belong to the callee. For a frame below the body of a generator it is the sp
	// that the host had when it resumed the generator, which includes what the
	// host had pushed for the call: the arguments of `it(x)`, which the generator
	// ignores, are temporaries of the caller. For a suspended generator it is
	// the sp saved at the yield.
	SP int

	// NArg is the number of arguments the caller passed. It is 0 for a generator
	// body, which takes none. ArgSlots is the number of argument slots the frame
	// has: NArg, or, when the caller passed fewer arguments than the function
	// declares, the declared number, the omitted ones being nil. An argument that
	// the caller passed beyond the declared parameters is a slot too, with an index
	// from the number of parameters on. It is not a parameter: the debug table does
	// not list it, and only the raw view (Slot) reads it.
	NArg, ArgSlots int

	// NLocals is the number of local slots of the frame, which includes the
	// compiler's temporaries (see FnDebugInfo.NumLocals), and is 0 for a native
	// frame.
	NLocals int

	// NRet is the number of values the caller asked the frame to return. For a
	// suspended generator, which has no caller, it is 0. When the instruction about
	// to execute is the OpRet that returns, the values are the NRet slots from
	// BP+NLocals.
	NRet int

	// NCaptures is the number of captures the frame has: those of the closure it
	// runs, or of the generator.
	NCaptures int

	// TryDepth is the number of try blocks that are active in the frame, and
	// PendingDefers the number of defers it has registered and not run. A try
	// block counts once, however many catch clauses it has, and the compiler's
	// own try block of a `for` loop counts as one (see "Try / catch / throw" in
	// specs/vm.md). The pending defers of a suspended generator are the ones saved
	// with it.
	TryDepth, PendingDefers int
}

// frameView is a frame as the API sees it at one moment: its registers and the
// operand stack its slots live on, which is the stack as it is now. It is built
// by each call and not kept, which is what lets a write reach the stack that is
// current.
type frameView struct {
	info  DebugFrameInfo
	stack []Value
	caps  []ValueRef
}

// frameBP returns the bp of f, the k-th frame from the innermost, whose sp is
// sp. It is the register, except for a Bag3l frame that has not run its first
// instruction, OpInitCallFrame, which is what sets it: the innermost frame of a
// coroutine, stopped before its instruction 0. The first local of such a frame is
// where sp is. The body of a generator is excluded: it restores its bp from the
// generator, so the register is right, even at ip 0.
func (co *coroutine) frameBP(f *frame, k, sp int) int {
	if k == 0 && f.fn != nil && f.iter == nil && co.ip == 0 {
		return sp
	}
	return f.bp
}

// viewOf resolves the frame at index i (0 is the innermost) of the coroutine. It
// walks down the call stack from the innermost frame, keeping the operand stack
// that the frame it is passing lives on, and the sp of the frame below it:
//
//   - below an ordinary frame, the stack is the same, and the region of the frame
//     below ends where the arguments of the frame above begin;
//   - below the body of a generator, whose frame recorded the stack of the host
//     and its sp, those are the stack and the end of the region.
//
// It reports false if i is out of range.
func (co *coroutine) viewOf(i int) (frameView, bool) {
	n := len(co.callStack)
	if i < 0 || i >= n {
		return frameView{}, false
	}

	stack, sp := co.stack, co.sp
	for k := 0; k < i; k++ {
		f := co.callStack[n-1-k]
		if f.iter != nil {
			stack, sp = f.hostStack, f.hostSp
		} else {
			sp = co.frameBP(f, k, sp) - f.argSlots
		}
	}

	f := co.callStack[n-1-i]
	v := frameView{stack: stack, caps: f.caps}
	v.info = DebugFrameInfo{
		Index:         i,
		Fn:            f.fn,
		Iter:          f.iter,
		IP:            -1,
		BP:            co.frameBP(f, i, sp),
		SP:            sp,
		NArg:          f.nArg,
		ArgSlots:      f.argSlots,
		NLocals:       f.nLocals,
		NRet:          f.nRet,
		NCaptures:     len(f.caps),
		TryDepth:      tryDepth(f.tryCatches),
		PendingDefers: len(f.defers),
	}
	if f.fn == nil {
		v.info.Native = f.extFn
	} else if i == 0 {
		v.info.IP = co.ip
	} else {
		v.info.IP = f.ip
	}
	return v, true
}

// view resolves the frame.
func (f DebugFrame) view() (frameView, error) {
	if f.iter != nil {
		return f.iter.suspendedView()
	}
	if f.co == nil {
		return frameView{}, fmt.Errorf("%w: the handle is not a frame", ErrNoSuchFrame)
	}
	v, ok := f.co.viewOf(f.index)
	if !ok {
		return frameView{}, fmt.Errorf("%w: %d (the coroutine has %d)",
			ErrNoSuchFrame, f.index, len(f.co.callStack))
	}
	return v, nil
}

// Info describes the frame. It is valid only while the world is stopped (see
// VM.DebugCoroutines). It returns ErrNoSuchFrame if the frame is not there any
// more, which it can tell only if the call stack is shorter than it was. Its cost
// is proportional to the frame's index, since sp is only known for the innermost
// frame, and the others are derived from it.
func (f DebugFrame) Info() (DebugFrameInfo, error) {
	v, err := f.view()
	if err != nil {
		return DebugFrameInfo{}, err
	}
	return v.info, nil
}

// SlotKind says what a slot of a frame is. The kinds partition the frame's
// region of the operand stack, from the first argument to SP.
type SlotKind int

const (
	// SlotArg is an argument: the ArgSlots slots below BP. Its index is the
	// argument's: the parameter index for a declared parameter, and, beyond
	// those, the position of an extra argument. The slot of a parameter that
	// the caller did not pass holds nil.
	SlotArg SlotKind = iota + 1

	// SlotLocal is a local: the NLocals slots from BP. Its index is the slot number
	// of the debug table (LocalInfo.Slot), which also counts the compiler's
	// temporaries that have no name.
	SlotLocal

	// SlotTemp is a temporary of the operand stack: the slots from BP+NLocals up to
	// SP, an expression's operands and the callable and arguments of a call being
	// made. Its index is the distance from BP+NLocals. At a statement boundary
	// there are none.
	SlotTemp
)

// String returns the label of the kind in the debugger's IL stack view: arg,
// local or tmp. It can be called at any time.
func (k SlotKind) String() string {
	switch k {
	case SlotArg:
		return "arg"
	case SlotLocal:
		return "local"
	case SlotTemp:
		return "tmp"
	default:
		return fmt.Sprintf("SlotKind(%d)", int(k))
	}
}

// DebugSlot is a slot of a frame with its raw content, as Slots returns it. It
// is a copy.
type DebugSlot struct {
	Kind SlotKind

	// Index is the index of the slot among those of its Kind, as Slot and SetSlot
	// take it.
	Index int

	// Value is what the slot holds, as the VM stores it: a lifted variable's slot
	// holds its box, a ValueRef, and not the variable's value. The slot of a lifted
	// local that is not initialized yet holds nil.
	Value Value
}

// check verifies that the registers describe regions of the stack, so that
// indexing it cannot go wrong. It fails only if the VM is not in the state the API
// assumes.
func (v *frameView) check() error {
	in := &v.info
	if in.ArgSlots < 0 || in.NLocals < 0 || in.BP-in.ArgSlots < 0 ||
		in.BP+in.NLocals > in.SP || in.SP > len(v.stack) {
		return fmt.Errorf("%w: bp %d, argSlots %d, nLocals %d, sp %d, stack of %d slots",
			ErrInconsistentFrame, in.BP, in.ArgSlots, in.NLocals, in.SP, len(v.stack))
	}
	return nil
}

// slotIndex returns the index into the stack of the slot n of the given kind.
func (v *frameView) slotIndex(kind SlotKind, n int) (int, error) {
	err := v.check()
	if err != nil {
		return 0, err
	}
	in := &v.info
	var start, count int
	switch kind {
	case SlotArg:
		start, count = in.BP-in.ArgSlots, in.ArgSlots
	case SlotLocal:
		start, count = in.BP, in.NLocals
	case SlotTemp:
		start, count = in.BP+in.NLocals, in.SP-(in.BP+in.NLocals)
	default:
		return 0, fmt.Errorf("%w: unknown kind %d", ErrNoSuchSlot, int(kind))
	}
	if n < 0 || n >= count {
		return 0, fmt.Errorf("%w: %s %d (the frame has %d)", ErrNoSuchSlot, kind, n, count)
	}
	return start + n, nil
}

// setRaw stores value in the slot at index i of the stack, unless the slot holds
// a box.
func (v *frameView) setRaw(i int, value Value) error {
	_, isBox := v.stack[i].(ValueRef)
	if isBox {
		return fmt.Errorf("%w: write the variable, not the slot", ErrSlotIsBox)
	}
	v.stack[i] = value
	return nil
}

// Slot returns what slot n of the given kind holds, raw: a lifted variable's slot
// holds its box, which is returned as it is (a ValueRef; see Var for the value). It
// returns ErrNoSuchSlot if the frame has no such slot, which includes any local
// of a native frame, and ErrInconsistentFrame if the registers do not make sense.
// The arguments of a native frame are its slots, and what a hook sees in them is
// what the function will get. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (f DebugFrame) Slot(kind SlotKind, n int) (Value, error) {
	v, err := f.view()
	if err != nil {
		return nil, err
	}
	i, err := v.slotIndex(kind, n)
	if err != nil {
		return nil, err
	}
	return v.stack[i], nil
}

// SetSlot stores value in slot n of the given kind, raw: it is the write of the
// debugger's IL view, which sees the operand stack as it is. A slot that holds
// a box is refused with ErrSlotIsBox: write the variable instead (SetVar). The
// other errors are those of Slot. The write goes to the operand stack that is
// current when SetSlot is called, which is where the program reads, whatever has
// happened to the stack since the handle was made. The API cannot tell what
// the slot is for, and the program is not protected from what is written to a
// temporary: a value of the wrong type for the instruction that will use it
// crashes the VM. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (f DebugFrame) SetSlot(kind SlotKind, n int, value Value) error {
	v, err := f.view()
	if err != nil {
		return err
	}
	i, err := v.slotIndex(kind, n)
	if err != nil {
		return err
	}
	return v.setRaw(i, value)
}

// Slots returns every slot of the frame's region, from the first argument slot
// (BP-ArgSlots) up to SP, in order, each with its kind and the raw content, as the
// IL stack view shows them. The values are copies: a lifted variable's slot holds
// its box. It returns ErrInconsistentFrame if the registers do not make sense, and
// the errors of DebugFrame.Info. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (f DebugFrame) Slots() ([]DebugSlot, error) {
	v, err := f.view()
	if err != nil {
		return nil, err
	}
	err = v.check()
	if err != nil {
		return nil, err
	}
	in := &v.info
	base := in.BP - in.ArgSlots
	slots := make([]DebugSlot, 0, in.SP-base)
	for i := base; i < in.SP; i++ {
		switch {
		case i < in.BP:
			slots = append(slots, DebugSlot{Kind: SlotArg, Index: i - base, Value: v.stack[i]})
		case i < in.BP+in.NLocals:
			slots = append(slots, DebugSlot{Kind: SlotLocal, Index: i - in.BP, Value: v.stack[i]})
		default:
			slots = append(slots, DebugSlot{Kind: SlotTemp, Index: i - in.BP - in.NLocals, Value: v.stack[i]})
		}
	}
	return slots, nil
}

// lookupVar returns whether the parameter or local that o names is lifted, from
// the debug table of the frame's function.
func (v *frameView) lookupVar(o VarOrigin) (lifted bool, err error) {
	switch o.Kind {
	case OriginParam:
		for _, p := range v.info.Fn.debug.params {
			if p.Index == o.Index {
				return p.Lifted, nil
			}
		}
		return false, fmt.Errorf("%w: parameter %d of %s", ErrNoSuchVariable, o.Index, v.fnName())
	case OriginLocal:
		for _, l := range v.info.Fn.debug.locals {
			if l.Slot == o.Index {
				return l.Lifted, nil
			}
		}
		return false, fmt.Errorf("%w: local slot %d of %s", ErrNoSuchVariable, o.Index, v.fnName())
	default:
		return false, fmt.Errorf("%w: kind %d", ErrNoSuchVariable, int(o.Kind))
	}
}

// fnName is the name of the frame's function, for error messages.
func (v *frameView) fnName() string {
	fn := v.info.Fn
	if fn.pkg == nil {
		return "<function>"
	}
	return fn.pkg.Literals[fn.name].(String).String()
}

// variable resolves the variable that o names to the slot that holds it, and
// says how to read and write it: through a box, or the slot itself. A lifted
// parameter is boxed by OpLiftArg in the prologue, and before that runs it is
// still the raw argument, so a parameter whose slot holds no box is read and
// written as the slot. A lifted local is boxed by OpInitLiftedLocal, which is
// the variable's declaration, and the slot holds nil until it has run: such a
// variable has no value yet, which is ErrUninitialized.
func (v *frameView) variable(o VarOrigin) (box ValueRef, boxed bool, slot int, err error) {
	if v.info.Fn == nil {
		return ValueRef{}, false, 0, ErrNativeFrame
	}
	lifted, err := v.lookupVar(o)
	if err != nil {
		return ValueRef{}, false, 0, err
	}
	kind := SlotArg
	if o.Kind == OriginLocal {
		kind = SlotLocal
	}
	slot, err = v.slotIndex(kind, o.Index)
	if err != nil {
		return ValueRef{}, false, 0, err
	}
	if !lifted {
		return ValueRef{}, false, slot, nil
	}
	box, isBox := v.stack[slot].(ValueRef)
	switch {
	case isBox:
		return box, true, slot, nil
	case o.Kind == OriginParam:
		return ValueRef{}, false, slot, nil
	default:
		return ValueRef{}, false, 0, fmt.Errorf("%w: local slot %d of %s, whose declaration has not run",
			ErrUninitialized, o.Index, v.fnName())
	}
}

// Var returns the value of a variable of the frame: a parameter (VarOrigin kind
// OriginParam, by its index in the declared parameter list), a local (OriginLocal,
// by its slot), or a capture (OriginCapture, by its index). It is the variable's
// value, not what its slot holds: for a lifted variable, which the function's debug
// table says (ParamInfo.Lifted, LocalInfo.Lifted), the slot holds a box, and Var
// reads through it. For a capture it is the value in the capture's box. Slot
// returns the raw content.
//
// It does not look at scopes. A local is read whether or not the frame's ip is in
// its scope, which is the caller's business (LocalInfo.ScopeStart and ScopeEnd),
// and the same goes for a parameter before the end of the prologue
// (FnDebugInfo.PrologueEnd). Where that makes a difference the API gives a
// defined answer: a lifted parameter that OpLiftArg has not boxed yet is read as
// the argument it still is; a lifted local whose declaration has not run has no
// value and gives ErrUninitialized; a local that is not lifted reads as whatever its
// slot holds, which is nil before its declaration.
//
// The other errors: ErrNativeFrame for a native frame, ErrNoSuchVariable if the
// function's debug table has no such parameter or local (a compiler temporary,
// say: read it with Slot), ErrNoSuchSlot if the frame has not allocated the slot
// yet, ErrNoSuchCapture for a capture the frame does not have. It is valid only
// while the world is stopped (see VM.DebugCoroutines).
func (f DebugFrame) Var(o VarOrigin) (Value, error) {
	v, err := f.view()
	if err != nil {
		return nil, err
	}
	if o.Kind == OriginCapture {
		return v.readCapture(o.Index)
	}
	box, boxed, slot, err := v.variable(o)
	if err != nil {
		return nil, err
	}
	if boxed {
		return box.DebugGet()
	}
	return v.stack[slot], nil
}

// SetVar stores value in a variable of the frame, which Var describes: for a
// lifted variable, or a capture, it writes through the box, which is shared with
// the closures that captured it, so they see it, and for the others it writes
// the slot. The errors are those of Var. It is valid only while the world is
// stopped (see VM.DebugCoroutines).
func (f DebugFrame) SetVar(o VarOrigin, value Value) error {
	v, err := f.view()
	if err != nil {
		return err
	}
	if o.Kind == OriginCapture {
		return v.writeCapture(o.Index, value)
	}
	box, boxed, slot, err := v.variable(o)
	if err != nil {
		return err
	}
	if boxed {
		return box.DebugSet(value)
	}
	return v.setRaw(slot, value)
}

// capture returns the box of capture n.
func (v *frameView) capture(n int) (ValueRef, error) {
	if n < 0 || n >= len(v.caps) {
		return ValueRef{}, fmt.Errorf("%w: %d (the frame has %d)", ErrNoSuchCapture, n, len(v.caps))
	}
	return v.caps[n], nil
}

func (v *frameView) readCapture(n int) (Value, error) {
	box, err := v.capture(n)
	if err != nil {
		return nil, err
	}
	return box.DebugGet()
}

func (v *frameView) writeCapture(n int, value Value) error {
	box, err := v.capture(n)
	if err != nil {
		return err
	}
	return box.DebugSet(value)
}

// Capture returns the value of capture n of the frame: what is in its box.
// Captures are the variables of enclosing functions that the frame's function
// uses, in the order of the debug table (FnDebugInfo.Captures). A capture the
// frame does not have, which includes every capture of a native frame, is
// ErrNoSuchCapture. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (f DebugFrame) Capture(n int) (Value, error) {
	v, err := f.view()
	if err != nil {
		return nil, err
	}
	return v.readCapture(n)
}

// SetCapture stores value in capture n of the frame, through its box, which the
// closures that share the variable see. The errors are those of Capture. It is
// valid only while the world is stopped (see VM.DebugCoroutines).
func (f DebugFrame) SetCapture(n int, value Value) error {
	v, err := f.view()
	if err != nil {
		return err
	}
	return v.writeCapture(n, value)
}

// Captures returns the boxes of the frame's captures, in order: a copy of the
// list, whose elements are the boxes the program uses. A box is a cell on the
// heap, so it stays good, and reads and writes through it (DebugGet, DebugSet)
// are what the program sees. It is nil for a native frame. It is valid only while
// the world is stopped (see VM.DebugCoroutines).
func (f DebugFrame) Captures() ([]ValueRef, error) {
	v, err := f.view()
	if err != nil {
		return nil, err
	}
	return slices.Clone(v.caps), nil
}

// DebugGet returns the value in the box. It returns ErrNoBox for the zero
// ValueRef. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (r ValueRef) DebugGet() (Value, error) {
	if r.Ref == nil {
		return nil, ErrNoBox
	}
	return *r.Ref, nil
}

// DebugSet stores value in the box, which every closure that captured the
// variable, and the frame that owns it, see. It returns ErrNoBox for the zero
// ValueRef. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (r ValueRef) DebugSet(value Value) error {
	if r.Ref == nil {
		return ErrNoBox
	}
	*r.Ref = value
	return nil
}

// DebugGlobal returns the value of global i of the package: the variable whose
// index is GlobalInfo.Index in PkgDebugInfo.Globals, which is the operand of
// OpLoadGlobal. It returns ErrNoSuchGlobal for an index that is out of range.
//
// Globals are stored on the package, not on the VM: NewVM allocates them for
// every package of its program, so the package is the handle (a frame's is
// Fn.Pkg), and until a VM is created for the program the package has no globals
// and every index is out of range. A program that is run by two VMs shares them.
// It is valid only while the world is stopped (see VM.DebugCoroutines).
func (p *CompiledPackage) DebugGlobal(i int) (Value, error) {
	if i < 0 || i >= len(p.globals) {
		return nil, fmt.Errorf("%w: %d (package %s has %d)", ErrNoSuchGlobal, i, p.Name, len(p.globals))
	}
	return p.globals[i], nil
}

// DebugSetGlobal stores value in global i of the package. The errors are those
// of DebugGlobal. The program sees the new value the next time it loads the
// global, and so does an evaluation, which shares the package's globals. It is
// valid only while the world is stopped (see VM.DebugCoroutines).
func (p *CompiledPackage) DebugSetGlobal(i int, value Value) error {
	if i < 0 || i >= len(p.globals) {
		return fmt.Errorf("%w: %d (package %s has %d)", ErrNoSuchGlobal, i, p.Name, len(p.globals))
	}
	p.globals[i] = value
	return nil
}

// ILIteratorState is the state of a generator, as ILIteratorInfo reports it. It
// is told from the fields the iterator has, which is why finished and closed,
// two states of the debugger's display, are one.
type ILIteratorState int

const (
	// ILIteratorNotStarted is the state of a generator whose body has not run
	// yet: it was made by OpNewIter and nothing resumed it, so its saved ip is 0.
	// It has no frame and no stack.
	ILIteratorNotStarted ILIteratorState = iota + 1

	// ILIteratorSuspended is the state of a generator that yielded and has not been
	// resumed: its body is not running, and its ip, its stack and its defers are
	// saved in the iterator. Its saved ip is where it continues, the instruction
	// after the yield. It is the only state in which it has a frame
	// (ILIterator.DebugFrame).
	ILIteratorSuspended

	// ILIteratorRunning is the state of a generator whose body is executing, or
	// blocked in a native function: the body is a frame (DebugFrameInfo.Iter) of
	// the coroutine that is running it, and that frame is where its locals are. The
	// ip, stack and defers saved in the iterator are stale then.
	ILIteratorRunning

	// ILIteratorFinished is the state of a generator whose body will not run
	// again: it ran to its end, it failed with an error, or it was closed (by
	// Close, or by the `for` loop that was iterating it) before the end. The VM
	// does not record which of the three it was: it sets the saved ip to -1 and the
	// closed flag in all of them, so the display's "finished" and "closed" cannot
	// be told apart, and ILIteratorInfo.Closed is true whenever the state is this.
	ILIteratorFinished
)

// String returns the name of the state, as the debugger shows it for a generator.
// It can be called at any time.
func (s ILIteratorState) String() string {
	switch s {
	case ILIteratorNotStarted:
		return "not started"
	case ILIteratorSuspended:
		return "suspended"
	case ILIteratorRunning:
		return "running"
	case ILIteratorFinished:
		return "finished"
	default:
		return fmt.Sprintf("ILIteratorState(%d)", int(s))
	}
}

// debugState tells the state of the generator from its fields: running if the
// body is executing (the flag resumeILIterator sets around it), finished if its
// saved ip is the -1 that marks the end or it was closed, not started if the ip
// is still 0 (the first instruction of the body, which saves nothing: after the
// first yield the ip is past the prologue, so it is not 0 again), suspended
// otherwise.
func (i *ILIterator) debugState() ILIteratorState {
	switch {
	case i.running:
		return ILIteratorRunning
	case i.ip == -1 || i.closed:
		return ILIteratorFinished
	case i.ip == 0:
		return ILIteratorNotStarted
	default:
		return ILIteratorSuspended
	}
}

// ILIteratorInfo describes a generator. It is a copy. For the iterators that are
// not generators, the *NativeIterator, what exists is on the Iterator interface:
// Type, IterNRet and IsClosed.
type ILIteratorInfo struct {
	// State is the generator's state; see ILIteratorState.
	State ILIteratorState

	// Fn is the body of the generator: the function of kind FnKindIterBody that
	// holds the statements the user wrote and the yields. The function the user
	// wrote, the generator, is its Parent in the debug table, and the parameters
	// it uses are captures of the body.
	Fn *Fn

	// NRet is the number of values the generator yields each time.
	NRet int

	// Closed is the iterator's closed flag: IsClosed. It is set by Close and when
	// the body ends, whichever way it does.
	Closed bool

	// Resumes is the number of times the generator has been resumed: how many times
	// the VM has started to run its body, the first time included, whatever the state
	// is now. It never goes down, so a generator that has the same Resumes in two
	// descriptions was not resumed in between. SavedIP does not say that: a generator
	// that yields in a loop is suspended at the same yield after every resume.
	Resumes uint64

	// Captures are the boxes of the generator's captures, which are those of its
	// body's frame: a copy of the list, available in every state. They are the
	// parameters of the generator that the body uses, and variables of the
	// functions around it.
	Captures []ValueRef

	// SavedIP is where the body continues: the ip after the yield it is suspended
	// at, so the yield is the instruction before. It is set only when State is
	// ILIteratorSuspended, and 0 otherwise.
	SavedIP int

	// PendingDefers is the number of defers the body registered that have not run,
	// set only when State is ILIteratorSuspended: the defers of a running body are
	// the ones of its frame (DebugFrameInfo.PendingDefers), and those of a
	// generator that has finished have run.
	PendingDefers int
}

// DebugInfo describes the generator. It is valid only while the world is stopped
// (see VM.DebugCoroutines).
func (i *ILIterator) DebugInfo() ILIteratorInfo {
	info := ILIteratorInfo{
		State:    i.debugState(),
		Fn:       i.fn,
		NRet:     i.iterNRet,
		Closed:   i.closed,
		Resumes:  i.resumes,
		Captures: slices.Clone(i.captures),
	}
	if info.State == ILIteratorSuspended {
		info.SavedIP = i.ip
		info.PendingDefers = len(i.defers)
	}
	return info
}

// suspendedView is the frame of a suspended generator: its slots are on the
// iterator's own stack, with the bp, the sp and the number of locals saved at the
// yield, and it has no arguments, since the body of a generator takes none.
func (i *ILIterator) suspendedView() (frameView, error) {
	state := i.debugState()
	if state != ILIteratorSuspended {
		return frameView{}, fmt.Errorf("%w: it is %s", ErrNotSuspended, state)
	}
	return frameView{
		stack: i.stack,
		caps:  i.captures,
		info: DebugFrameInfo{
			Index:         -1,
			Fn:            i.fn,
			Iter:          i,
			IP:            i.ip,
			BP:            i.bp,
			SP:            i.sp,
			NLocals:       i.nlocals,
			NCaptures:     len(i.captures),
			TryDepth:      tryDepth(i.tryCatches),
			PendingDefers: len(i.defers),
		},
	}, nil
}

// DebugFrame returns the frame of the generator, which has slots of its own
// while it is suspended: its locals, and its operand stack, which is empty
// between statements, where it can only yield from. It is how the debugger
// shows a generator's locals. The frame reads and writes the iterator's stack,
// as it is when each call is made, and it has no arguments (ArgSlots is 0): the
// parameters of the generator are captures. Its Info has Index -1.
//
// It returns ErrNotSuspended unless the generator is suspended. A generator that
// has not started has no stack yet. One that is running is a frame of the
// coroutine that runs it, which is on that coroutine's call stack, where the
// frame whose DebugFrameInfo.Iter is the generator can be found, and its
// locals are there, on the coroutine's own stack. One that has finished has
// nothing left to show. It is valid only while the world is stopped (see
// VM.DebugCoroutines).
func (i *ILIterator) DebugFrame() (DebugFrame, error) {
	_, err := i.suspendedView()
	if err != nil {
		return DebugFrame{}, err
	}
	return DebugFrame{iter: i, index: -1}, nil
}
