package debugger

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file implements vm.Debugger: the hooks the VM calls. Each runs
// synchronously on the goroutine named in the VM's documentation, and the VM goes
// on only when it returns, so a hook stops the world by not returning. The hooks
// never run concurrently with each other.
//
// Nothing here is called by anyone but the VM. While the program runs freely
// the engine adds nothing per instruction: the debug trap is clear and OnTrap is
// not called, and OnCoroutineStart and OnCoroutineExit do O(1) work and no
// allocation beyond the growth of the event queue.

var _ vm.Debugger = (*Engine)(nil)

// OnTrap is called by the VM before every instruction while the debug trap is
// set, which it is only while a pause or a safepoint is waiting for the world to
// stop, or the entry stop is pending. It stops the world if that is what the
// engine is waiting for, and otherwise returns at once, leaving the trap as it
// was: the entry stop looks at every instruction until the first statement start.
func (e *Engine) OnTrap(m *vm.VM) {
	e.traps.Add(1)

	e.mu.Lock()
	rec := e.cur
	if rec != nil && rec.established {
		// The world is stopped already, so this is not the program: it is code the
		// engine runs itself on a fiber of its own (an evaluation), which is trapped
		// like any other. It must not stop.
		e.mu.Unlock()
		return
	}

	fn, ip := m.DebugCurrent()
	atEntry := e.entryPending && e.stmts.isStart(fn, ip)

	switch {
	case atEntry:
		// The first statement of the program. It also satisfies a request that was
		// waiting for the world to stop here.
		e.stopHere(m, stopRequest{reason: StopEntry, visible: true, trap: true})

	case rec != nil:
		// A request is waiting for the world to stop: this is the stop, whichever
		// instruction it is before.
		e.stopHere(m, stopRequest{reason: StopPause, visible: rec.pausePending, trap: true})

	default:
		// Nothing asks for a stop here: the entry search is still looking for a
		// statement start (and keeps the trap), or the request that set the trap has
		// been satisfied some other way (a stop of an idle world) and the trap is
		// stale.
		if !e.entryPending {
			e.syncTrapLocked()
		}
		e.mu.Unlock()
	}
}

// OnBreak is called when the interpreter reaches an OpBreak that a breakpoint
// patched in. It returns the instruction the patch replaced, which the VM then
// executes. Nothing stops here yet: the breakpoint tasks make it report the stop.
//
// It consults the table of the sites the engine patched, which is empty until
// they fill it, and it panics, with the site in the message, if it is called for a
// site that is not in it: an OpBreak that the engine did not put there is a bug,
// and returning anything else would run the wrong instruction.
//
// It also consumes the skip-once mark (see markSkipOnceLocked): the break at the
// ip where the program stopped, which follows the resume, is the one the mark is
// for.
func (e *Engine) OnBreak(m *vm.VM) vm.Instr {
	fn, ip := m.DebugCurrent()

	e.patchMu.RLock()
	orig, ok := e.patched[patchSite{fn: fn, ip: ip}]
	e.patchMu.RUnlock()
	if !ok {
		panic(fmt.Sprintf(
			"debugger: OnBreak at ip %d of %s, which is not a site the engine patched",
			ip, describeFn(fn)))
	}

	// The VM calls the hooks one at a time, and the mark is set while the world is
	// stopped: the stop protocol orders them, and no lock is needed.
	co, _ := m.DebugCurrentCoroutine()
	here := stopSite{coID: co.ID(), patchSite: patchSite{fn: fn, ip: ip}}
	if e.skipOnce == here {
		e.skipOnce = stopSite{}
		e.skipsConsumed.Add(1)
	}
	return orig
}

// describeFn names a function for a message, without assuming it exists.
func describeFn(fn *vm.Fn) string {
	if fn == nil {
		return "no function"
	}
	return fn.DebugInfo().Name
}

// OnError is called the first time an error is raised. It does nothing yet: the
// error stops are a later task. They must ignore the errors that the engine's own
// termination raises while Terminate is in effect, which Engine.terminating says.
func (e *Engine) OnError(m *vm.VM, err *vm.RuntimeError) {}

// OnNativeCall is called before a native function runs, when the engine has asked
// for it (VM.SetNativeCallHook). It never has yet, and it does nothing.
func (e *Engine) OnNativeCall(m *vm.VM, fn vm.Callable) {}

// OnCoroutineStart is called on the fiber of every new coroutine, the main one
// included, before it runs its first instruction. It counts the coroutine and
// sends CoroutineStarted. For the first coroutine of the program, it is also
// where the engine starts: it waits for any function that is running directly to
// finish (nothing may touch the VM as the program starts), and, with
// Config.WaitForStart, parks at the start gate, before the first instruction,
// until Start.
//
// The gate is here, in the first hook of the first coroutine, rather than in a
// trap at its first instruction: OnCoroutineStart is called before the first
// instruction, the trap would not be needed, and Run is live by then, which is
// what lets the world stop at the gate like anywhere else (the scheduler is
// held, and the inspection API works). A hold taken before Run, which S1 3.1
// rules out, is not used.
func (e *Engine) OnCoroutineStart(m *vm.VM, id uint32) {
	e.mu.Lock()
	for e.state == StateCreated && e.directBusy {
		e.cond.Wait()
	}

	e.live++
	e.emitLocked(eventRec{kind: evCoroutineStarted, id: id})

	if e.state != StateCreated {
		e.mu.Unlock()
		return
	}

	if e.waitForStart && !e.started && !e.terminating.Load() {
		e.stopHere(m, stopRequest{gate: true})
		return
	}
	e.setStateLocked(StateRunning)
	e.syncTrapLocked()
	e.mu.Unlock()
}

// OnCoroutineExit is called on the fiber of a coroutine after its function has
// finished. It counts the coroutine out and sends CoroutineExited. When the last
// one goes the program is draining: Run is about to return, and a stop that was
// being waited for will not happen (see OnExit).
func (e *Engine) OnCoroutineExit(m *vm.VM, id uint32, err error) {
	e.mu.Lock()
	e.live--
	e.emitLocked(eventRec{kind: evCoroutineExited, id: id, err: err})
	e.mu.Unlock()
}

// OnExit is called once, on the goroutine that called Run, when Run is about to
// return: every coroutine has exited and the VM has shut down. It moves the
// engine to Exited, and settles whatever was waiting for the program:
//
//   - a request for a stop that had not happened (a Pause, or an AtSafepoint that
//     was waiting) is retired: the pause is dropped, with no Stopped event, and
//     the hold is given back; the functions that were queued run now, on this
//     goroutine, since nothing runs any more (the same as AtSafepoint after the
//     exit);
//   - Exited and then Terminated are sent;
//   - the goroutines of the engine finish: the watchers, now, and the event
//     goroutine once it has delivered Terminated. Done is closed after that.
//
// It does not wait for the event handler: a consumer that is slow or stuck does
// not keep Run from returning.
func (e *Engine) OnExit(m *vm.VM, err error) {
	e.mu.Lock()
	if e.state == StateExited {
		// An engine serves one run. The VM does not support a second one, and the
		// events of the first have been sent.
		e.mu.Unlock()
		e.logf("debugger: OnExit called twice: the engine serves one run of the VM")
		return
	}

	var queued []*command
	rec := e.cur
	if rec != nil {
		if rec.established {
			e.logf("debugger: internal error: the program exited while a stop was established")
		}
		queued = rec.queue
		rec.queue = nil
		if rec.held {
			e.vm.DebugRelease()
		}
		e.closeResolvedLocked(rec)
		e.closeEndedLocked(rec)
		e.cur = nil
	}
	e.entryPending = false
	e.vm.SetDebugTrap(false)
	e.setStateLocked(StateExited)

	// A function that is running directly, before the program started or since it
	// exited, must finish before the queued ones run: they are serialized with it.
	for e.directBusy {
		e.cond.Wait()
	}
	e.directBusy = true
	e.directOwner = goid()

	e.emitLocked(eventRec{kind: evExited, err: err})
	e.emitLocked(eventRec{kind: evTerminated})
	e.cond.Broadcast()
	e.mu.Unlock()

	// The watchers end: their records are retired, so they have been told to.
	e.watchers.Wait()

	for _, cmd := range queued {
		e.execute(cmd, StopInfo{})
	}

	e.mu.Lock()
	e.directBusy = false
	e.directOwner = 0
	e.cond.Broadcast()
	e.mu.Unlock()

	close(e.exitFinished)
	if e.onEvent == nil {
		close(e.done)
	}
}
