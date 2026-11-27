package vm

import "sync/atomic"

// Bits of VM.interrupt, the word the interpreter loads atomically before every
// instruction. Zero, the common case, means "keep going". Each writer changes
// only its own bit, with an atomic OR (set) or AND (clear), so the bits never
// overwrite each other.
const (
	// intrError: an error was injected by SignalError and has not been taken
	// yet. One-shot: it is cleared when the error is handed to the coroutines.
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
type Debugger interface {
	// OnTrap is called when the debug bit is set (SetDebugTrap), before the
	// instruction at the running coroutine's ip executes. It is called once per
	// instruction while the bit is set, and not at all while it is clear. The
	// hook can clear the bit to stop being called.
	//
	// It is not called when an injected error is about to be delivered to the
	// running coroutine, because the interpreter then returns the error instead
	// of executing the instruction, nor where the interpreter loop ends, because
	// no instruction follows.
	OnTrap(m *VM)

	// OnBreak is called when the interpreter reaches an OpBreak, and returns the
	// instruction that OpBreak replaced. It must never return OpBreak.
	//
	// Not called yet: the VM has no OpBreak.
	OnBreak(m *VM) Instr

	// OnError is called the first time an error is raised, before defers run
	// and before any frame is popped.
	//
	// Not called yet.
	OnError(m *VM, err *RuntimeError)

	// OnNativeCall is called before a native function is called, when the
	// debugger has asked for native breakpoints.
	//
	// Not called yet.
	OnNativeCall(m *VM, fn Callable)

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
	OnCoroutineStart(m *VM, id uint32)

	// OnCoroutineExit is called once for every coroutine whose OnCoroutineStart
	// was called, on the coroutine's own fiber, after its function has finished
	// and all of its frames are gone, and after the error has been logged. err
	// is the error the coroutine ended with, which is nil when it ended
	// normally. Run returns it if this is the first coroutine that ended with
	// an error.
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
