package vm

import (
	"fmt"
	"sync/atomic"
)

// Bits of VM.interrupt, the word the interpreter loads atomically before every
// instruction. Zero, the common case, means "keep going". Each writer changes
// only its own bit, with an atomic OR (set) or AND (clear), so the bits never
// overwrite each other.
const (
	// intrError: an error was injected from outside and has not been taken yet:
	// by SignalError, for every coroutine, or by the abort of a debugger
	// evaluation (DebugEval), for its scratch coroutine alone. One-shot: it is
	// cleared when the errors are handed to the coroutines.
	intrError int32 = 1 << iota

	// intrDebug: the debugger wants control before the next instruction.
	// Sticky: only SetDebugTrap(false) clears it.
	intrDebug
)

// Debugger is implemented by the debugger engine (internal/debugger). A VM has
// no debugger unless SetDebugger is called, and every place that calls a hook
// first checks for that, so a VM without one does no extra work.
//
// A hook is called synchronously, on the goroutine that was running the VM when
// the event happened, and the VM goes on only when the hook returns, so a hook
// stops the world by not returning. That goroutine is:
//
//   - for OnTrap, OnBreak, OnError and OnNativeCall: the fiber of the running
//     coroutine (m.co);
//   - for OnCoroutineStart and OnCoroutineExit: the fiber of the coroutine they
//     are about (also m.co);
//   - for OnExit: the goroutine that called Run, which is not a fiber's.
//
// Hooks never run concurrently with each other, and each happens after the one
// before it, so a Debugger needs locking only against goroutines of its own.
//
// While the debug bit is set, Bag3l code that a hook runs (with Call, say) is
// trapped like any other, instruction by instruction.
//
// # During an evaluation
//
// While a debugger evaluation runs (VM.DebugEval; VM.DebugEvaluating is true) the
// debugger is using the stopped program, and the hooks hold off. The scratch
// coroutine and the program coroutines that the evaluation starts and that run
// meanwhile are not stopped, stepped or reported:
//
//   - OnTrap, OnError and OnNativeCall are not called. The debug bit and the
//     native call flag may stay set; the VM pays a slow path for it and stays
//     silent.
//   - OnBreak is still called at a patched site, because only the debugger knows
//     the original instruction. It must return it without stopping (see OnBreak).
//   - OnCoroutineStart and OnCoroutineExit are called for the program coroutines
//     that the evaluation starts, with DebugEvaluating true, which is how the
//     debugger knows not to stop there. They are not called for the scratch
//     coroutine.
//   - OnExit is not affected.
type Debugger interface {
	// OnTrap is called when the debug bit is set (SetDebugTrap), before the
	// instruction at the running coroutine's ip executes. It is called once per
	// instruction while the bit is set, and not at all while it is clear. The
	// hook can clear the bit to stop being called.
	//
	// It is not called when an injected error is about to be delivered to the
	// running coroutine, because the interpreter then returns the error instead
	// of executing the instruction, nor where the interpreter loop ends, because
	// no instruction follows. Nor is it called while a debugger evaluation runs
	// (DebugEvaluating), even if the bit is set.
	OnTrap(m *VM)

	// OnBreak is called when the interpreter reaches an OpBreak, which
	// Fn.PatchBreak put in place of another instruction. It returns that
	// instruction, the original, and the interpreter executes it next.
	//
	// It is called on the fiber of the running coroutine (m.co), with the
	// coroutine's ip at the patched instruction, before that instruction
	// executes, so DebugCurrent tells the hook which instruction it is. The
	// instruction it returns is executed as if it had just been fetched from the
	// function: it is not fetched again, so resuming from a breakpoint needs no
	// single-step, and the hook may restore the original (RestoreInstr) before it
	// returns without affecting what runs next.
	//
	// It must never return OpBreak: the interpreter would call OnBreak again for
	// the same instruction, and would never get past it.
	//
	// When the debug bit is set, OnTrap comes first. A stop in OnTrap at an ip
	// that holds an OpBreak is followed, once the hook returns, by OnBreak for
	// the same ip. The VM does nothing about that: a debugger that has already
	// reported a stop at the instruction must keep track of it (a skip-once mark
	// per coroutine and ip) so as not to report a breakpoint there as well.
	//
	// While a debugger evaluation runs (DebugEvaluating) breakpoints are
	// disabled, but the VM still calls OnBreak at a patched site, because the
	// original instruction is only in the debugger's table. The hook must then
	// return the original at once, without stopping and without any bookkeeping of
	// a stop (a skip-once mark, an event): a hook that stops here parks the scratch
	// coroutine, or a program coroutine that the evaluation started, and the
	// evaluation waits for it. The VM cannot enforce this. The running coroutine is
	// then not necessarily one of the program's: DebugCurrentCoroutine reports none
	// when it is the scratch one. DebugCurrent works as in any other hook.
	OnBreak(m *VM) Instr

	// OnError is called the first time an error is raised: at the raise site,
	// before the program's defers run and before any frame is popped, so the
	// failing frame is on the call stack, with its locals and its operand stack as
	// the failing instruction left them. It is called on the fiber of the running
	// coroutine (m.co), by the code that captures the error's stack trace, so
	// err.Stack is set when the hook runs: the call stack at the raise site,
	// innermost frame first.
	//
	// What the hook sees depends on what raised the error:
	//
	//   - An instruction that fails (a throw, a divide by zero, a call of nil, a
	//     stack overflow in a function's prologue, ...): the top frame is the
	//     failing Bag3l function and DebugCurrent reports it and the ip of the
	//     instruction that failed, not the one after it. A call of nil, say, is
	//     reported at the OpCall.
	//   - A native function that returns an error, or too few values: the native
	//     function's frame is still on the call stack, on top, with the Bag3l
	//     function that called it right below. DebugCurrent reports no function
	//     (fn is nil: the top frame is not a Bag3l function) and err.Stack[0] is
	//     the native function. The same goes for the next function of a native
	//     iterator.
	//   - An error injected with SignalError: it is raised when the interpreter
	//     delivers it to a coroutine, at the next instruction boundary (the
	//     instruction at DebugCurrent is the one about to run), or when the
	//     function the coroutine is running returns. The hook is called once, in
	//     the first coroutine that raises it, and err.Stack is that coroutine's
	//     stack. Every other coroutine gets the same *RuntimeError, which has its
	//     stack by then, so the hook is not called again. err.Injected() is true
	//     when SignalError was given a plain error, which is how a debugger tells
	//     it from a fault of the program (a *RuntimeError that SignalError was
	//     given is delivered as it is, and is not marked). A
	//     coroutine that is blocked in a native function when SignalError is
	//     called is cancelled, and the function usually returns an error of its
	//     own (sleep returns context.Canceled). That error is raised first, with
	//     the native frame on the stack and Injected() false, and the injected one
	//     replaces it right after: the hook is called twice for that coroutine.
	//
	// It is called once for an error, not once for each place the error passes.
	// The same *RuntimeError goes on propagating through the frames, through the
	// native functions that return it (also when they call back into the VM, as map
	// does), through iterators, and through a catch block that rethrows it
	// (`catch e { throw e }`), and none of them call the hook again. err is what the
	// program's catch block receives and what Run returns: the same pointer. A
	// new error is a new raise, and calls the hook: `throw e.message` throws the
	// error's message anew, and so does an error raised in a catch block or in a
	// defer.
	//
	// err.Recoverable() says whether a try/catch can catch the error (whether it
	// has a type: an error with none is a fault), and DebugWillCatch whether one
	// will.
	//
	// The hook is called in the middle of an error being raised, so it may look
	// and it may wait, and nothing more: it may read the VM and err, which is
	// shared with the program and must not be changed, and it may stop the world
	// by not returning. It must not run Bag3l code on the coroutine (Call,
	// IterNext, IterClose, StartCoroutine), which would run on top of the
	// failing frame, and it must not panic. When it returns, the error goes on
	// exactly as it would have without a debugger.
	//
	// It is not called while a debugger evaluation runs (DebugEvaluating): an
	// error that the scratch coroutine raises is the evaluation's failure, which
	// DebugEval returns, and not a stop.
	OnError(m *VM, err *RuntimeError)

	// OnNativeCall is called before a native function runs, when the debugger
	// has asked for that (SetNativeCallHook), on the fiber of the running
	// coroutine (m.co). fn is the callee: a *NativeFn for a builtin, whose Name is
	// the name of its Go function, as in a stack trace, or another value that can be
	// called, such as a writer or a file.
	//
	// The native function's frame is already on the call stack, on top, and its
	// arguments are on the operand stack, which the function sees as they are when
	// the hook returns. DebugCurrent reports no function in the hook (fn is nil:
	// the top frame is not a Bag3l function).
	//
	// It is called for every call of a native function that goes through the VM's
	// call path: a call instruction, a call from native code (VM.Call), a call of
	// a native iterator as a value (`it()`), and a call in a pipeline. It is not
	// called for the next function of a native iterator that `next`, a `for` loop
	// or native code (VM.IterNext) advances: the VM calls that function directly.
	// Nor is it called for the close function of a native iterator, or for the
	// Close of a Closer at shutdown.
	//
	// What a hook may do is the same as for OnError, except that it may also
	// toggle the flag (SetNativeCallHook), which takes effect for the next call.
	//
	// It is not called while a debugger evaluation runs (DebugEvaluating), even
	// if the flag is set.
	OnNativeCall(m *VM, fn Value)

	// OnCoroutineStart is called once for every coroutine, the main one
	// included, on the coroutine's own fiber, with the coroutine already
	// running (m.co) and before it executes its first instruction. A hook can
	// therefore stop the world there, or set the debug bit to have OnTrap called
	// before the first instruction.
	//
	// id identifies the coroutine for as long as the program runs. It is the id
	// of the coroutine's fiber (fiber.Fiber.ID), which the debugger uses as the
	// thread id: unique, never zero, and not reused. The ids of the coroutines
	// of a program are not necessarily consecutive.
	//
	// A coroutine started by another one (StartCoroutine) begins running at
	// once, so the hook is called before the starter continues.
	//
	// It is not called for the scratch coroutine of a debugger evaluation. It is
	// called for a program coroutine that the evaluation starts, while the
	// evaluation runs: DebugEvaluating is then true, and the hook must not stop,
	// because the evaluation waits for the coroutine to block or finish.
	OnCoroutineStart(m *VM, id uint32)

	// OnCoroutineExit is called once for every coroutine whose OnCoroutineStart
	// was called, on the coroutine's own fiber, after its function has finished
	// and all of its frames are gone, and after the error has been logged. err
	// is the error the coroutine ended with, which is nil when it ended
	// normally. Run returns it if this is the first coroutine that ended with
	// an error.
	//
	// Like OnCoroutineStart, it is not called for a scratch coroutine, and is
	// called, with DebugEvaluating true, for a program coroutine that finishes
	// while an evaluation runs, which can only be one that the evaluation started.
	OnCoroutineExit(m *VM, id uint32, err error)

	// OnExit is called once per call of Run, when Run is about to return, on the
	// goroutine that called Run. Every coroutine has exited by then (every
	// OnCoroutineExit came before it) and the VM has shut down. err is the error
	// that Run returns: the first error a coroutine ended with, or nil.
	//
	// m.co is stale in OnExit: it is the last coroutine that ran, which is no
	// longer executing anything.
	//
	// Run also calls OnExit when it fails before any coroutine started, which
	// happens if it is given more arguments than fit in an operand stack. The
	// error is then the one Run returns. OnCoroutineStart was not called, and
	// the VM was not shut down.
	OnExit(m *VM, err error)
}

// SetDebugger attaches d to the VM. It must be called before Run, and it is not
// safe to call while the VM is running. A nil d detaches the debugger.
//
// Attaching a debugger does not by itself trap anything: OnTrap is called only
// while the debug bit is set (SetDebugTrap).
func (m *VM) SetDebugger(d Debugger) {
	m.dbg = d
}

// SetDebugTrap sets or clears the debug bit. While it is set the interpreter
// calls Debugger.OnTrap before every instruction. It is safe to call from any
// goroutine, at any time. The bit is sticky: nothing but SetDebugTrap(false)
// clears it, and setting or clearing it leaves an injected error (SignalError)
// untouched.
//
// Without a debugger the bit has no effect except to make the interpreter take
// its slow path before every instruction.
func (m *VM) SetDebugTrap(on bool) {
	if on {
		atomic.OrInt32(&m.interrupt, intrDebug)
	} else {
		atomic.AndInt32(&m.interrupt, ^intrDebug)
	}
}

// SetNativeCallHook turns on or off the calls of Debugger.OnNativeCall: while it
// is on, the VM announces every call of a native function to the debugger, with
// the function's frame on the call stack, before the function runs. A debugger
// turns it on while it has a breakpoint in a native function, and off otherwise.
// It is off when the VM is created, and while it is off, or while no debugger is
// attached, a native call pays for a test of one field and nothing more. It may
// be set before SetDebugger; the hook is called only when both are in place.
//
// The flag is plain state, not an atomic. Call it only while the world is
// stopped: before Run, from a Debugger hook, or when no coroutine is running.
// A call from another goroutine while the program runs is a data race. A change
// made in a hook takes effect for the next native call, and not for the one the
// hook is in.
func (m *VM) SetNativeCallHook(on bool) {
	m.nativeCallHook = on
}

// DebugWillCatch reports whether a try/catch of the program will catch err as it
// unwinds from the point where it was raised. A debugger calls it from OnError,
// on the VM's goroutine, with the coroutine that raised err still running: it
// reads the call stack of the running coroutine, and means nothing at any other
// time.
//
// It is false for an error that is not recoverable (err.Recoverable()), a fault:
// the VM never hands one to a catch block of the program, whatever try blocks are
// around. The try block that the compiler puts around a for loop does get it, to
// close the iterator, and throws the same fault again, which does not call
// OnError again. For a recoverable error it follows the unwinding of the
// interpreter: the error goes frame by frame from the top of the call stack, and
// is caught by the first catch clause that catches it (findCatch, which the
// interpreter uses as well) in a try block that is active in a frame it reaches: a
// catch-all, or a typed clause whose type is the type of the error or one of its
// ancestors. A try block is active between its start and its end: it is not once
// its catch block has started, so an error raised in a catch block is not caught
// by the try of that catch block, only by the ones around it. The answer is true
// when such a clause is found, and false when the error leaves the coroutine's
// bottom frame, which ends the coroutine.
// The rules, in detail:
//
//   - The frame that raised the error counts, and so does every Bag3l frame
//     below it, including the frames below a running generator: its body is on
//     the call stack with the try blocks that are active in it, on top of the
//     frame that resumed it. The try blocks of a generator that is suspended
//     are not: the interpreter does not look at them until it is resumed.
//   - Only the frames of the running coroutine count. A try in the coroutine that
//     started this one is not on its stack.
//   - A try block that a program catches and rethrows from still counts: the
//     error is caught. DebugWillCatch does not know what the catch block does,
//     and the rethrow does not call OnError again.
//   - The try block that the compiler puts around the body of a `for` loop to
//     close the iterator when an error leaves the loop does not count: it
//     catches the error only to rethrow it. The function's debug table records
//     it (Emitter.DeclareImplicitCatch). An error raised in a loop is caught
//     only if there is a try around it that the program wrote: when its clause is
//     the one that catches the error, the search goes on below it, in the same
//     frame, as the rethrow of its handler would.
//   - A frame that is running its defers is leaving, and its try blocks do not
//     count for an error that is raised in the defers, whether or not they are
//     still on its list (a `return` from inside a try leaves its entry behind).
//     Past that frame, an error from a defer of a function that returned goes on
//     to the frames below it, and counts as caught if one of them has a try
//     block. An error with a type from a defer of a function that an error is
//     unwinding does not go on: the interpreter folds it into the error that is
//     unwinding, which carries on, so it is never caught, and DebugWillCatch is
//     false for it. The error that is unwinding is the one that a catch block
//     receives. (A fault from such a defer does go on, in place of an error with a
//     type that is unwinding, and no catch block gets it.)
//   - The frames of native functions are skipped: the error is assumed to pass
//     through them, as it does through the natives of the standard library that
//     call back into the VM and return the error. A native function that
//     swallows the error, or replaces it with another, makes the answer wrong.
//     The `$close_iter` call that closes the iterator of a `for` loop that an
//     error leaves is such a function: it drops an error with a type from the
//     iterator's defers, and a fault from them replaces the error that is leaving
//     the loop when that one has a type.
//
// So the answer is exact for programs without native frames between the raise and
// the try, and best effort across native functions.
func (m *VM) DebugWillCatch(err *RuntimeError) bool {
	if err == nil || !err.Recoverable() || m.co == nil {
		return false
	}
	callStack := m.co.callStack
	for i := len(callStack) - 1; i >= 0; i-- {
		f := callStack[i]
		if f.fn == nil {
			// A native function: the error is assumed to pass through.
			continue
		}
		switch f.deferring {
		case deferringOnReturn:
			// The frame is leaving: its try blocks are not consulted, but the error
			// goes on to the frames below.
			continue
		case deferringOnError:
			// The error is folded into the one that is unwinding the frame.
			return false
		}
		n := len(f.tryCatches)
		for {
			tc, base, ok := findCatch(f, n, err)
			if !ok {
				break
			}
			if !f.fn.isImplicitCatch(tc.CatchAddr) {
				return true
			}
			// The handler of an implicit try block rethrows the error: it goes on to
			// the try statements below it.
			n = base
		}
	}
	return false
}

// DebugCurrent returns the function the running coroutine is executing and the ip
// of its next instruction. In a hook that is called before an instruction (OnTrap
// and OnBreak) that is the instruction about to execute; in OnCoroutineStart it
// is the first instruction of the coroutine's function; in OnError it is the
// instruction that failed.
//
// fn is nil when the top frame of the coroutine is not a Bag3l function. That is
// the case in OnCoroutineExit, where the coroutine has no frame left, in OnExit,
// where there is no running coroutine, and in OnNativeCall and in OnError for an
// error that a native function returned, where the top frame is the native
// function's. ip is then not meaningful.
//
// It reads the state of the running coroutine without synchronization, so it must
// be called from a Debugger hook, on the goroutine the hook runs on, and not
// from another goroutine while the program runs.
func (m *VM) DebugCurrent() (fn *Fn, ip int) {
	if m.co == nil || m.co.frame == nil {
		return nil, 0
	}
	return m.co.frame.fn, m.co.ip
}

// PatchBreak replaces the instruction at ip with OpBreak, so that the
// interpreter calls Debugger.OnBreak when it reaches the ip, and returns the
// instruction it replaced. The whole instruction is overwritten, operands
// included. The caller keeps the original: OnBreak has to return it, and
// RestoreInstr takes it back.
//
// The patch is made in place, in the bytecode that the running coroutines read,
// so PatchBreak must be called only while the world is stopped, from a Debugger
// hook or before Run, and never while a coroutine executes.
//
// The interpreter calls OnBreak without checking that the VM has a debugger,
// since an OpBreak can only be there if one patched it. Every VM that runs the
// function must therefore have a debugger attached for as long as the patch is
// in place.
//
// PatchBreak panics if ip is out of range, and if the instruction at ip is
// already an OpBreak: the caller would have no original to return from OnBreak,
// and an OnBreak that returns OpBreak keeps the VM on that instruction forever.
func (f *Fn) PatchBreak(ip int) Instr {
	if ip < 0 || ip >= len(f.instrs) {
		panic(fmt.Sprintf("assert: PatchBreak ip %v out of range [0, %v)", ip, len(f.instrs)))
	}
	orig := f.instrs[ip]
	if orig.opc == OpBreak {
		panic(fmt.Sprintf("assert: PatchBreak ip %v: the instruction is already an OpBreak", ip))
	}
	f.instrs[ip] = Instr{opc: OpBreak}
	return orig
}

// RestoreInstr puts back at ip the instruction that PatchBreak returned for it,
// which removes the breakpoint. It has the same restrictions as PatchBreak: call
// it only while the world is stopped.
//
// It panics if ip is out of range. It does not check in: it must be what
// PatchBreak returned for this ip, and in particular not an OpBreak.
func (f *Fn) RestoreInstr(ip int, in Instr) {
	if ip < 0 || ip >= len(f.instrs) {
		panic(fmt.Sprintf("assert: RestoreInstr ip %v out of range [0, %v)", ip, len(f.instrs)))
	}
	f.instrs[ip] = in
}

// Instrs returns a copy of the function's bytecode, indexed by ip. It is the
// bytecode as it is now: an instruction that PatchBreak replaced is an OpBreak,
// and its original is only in the table of whoever patched it, so a disassembly
// has to take the originals from there.
//
// It can be called at any time, as long as PatchBreak and RestoreInstr are not
// running at the same time.
func (f *Fn) Instrs() []Instr {
	instrs := make([]Instr, len(f.instrs))
	copy(instrs, f.instrs)
	return instrs
}

// InstrAt returns the instruction at ip, as the bytecode has it now (an OpBreak
// where PatchBreak put one: see Instrs), without copying the function. It is how a
// hook looks at the instruction a coroutine is about to execute, which it does
// at every instruction while it steps. ok is false if ip is not an instruction of
// the function.
//
// It has the restriction of Instrs: call it only while PatchBreak and
// RestoreInstr are not running, which is the case in any hook.
func (f *Fn) InstrAt(ip int) (in Instr, ok bool) {
	if ip < 0 || ip >= len(f.instrs) {
		return Instr{}, false
	}
	return f.instrs[ip], true
}
