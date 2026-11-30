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
// stop, the entry stop is pending, a step is in progress, or a watchpoint is enabled.
// It stops the world if that is what the engine is waiting for, and otherwise returns
// at once, leaving the trap as it was: the entry stop looks at every instruction until
// the first statement start, and a step at every instruction of its coroutine until it
// ends (stepDueLocked). The step ends at the instruction where its rule says, and the
// stop is a visible one with reason StopStep, which satisfies a pause or a
// safepoint that was waiting for the world to stop here, like the entry.
//
// The watchpoints are looked at first (watchTrap): they find what the instruction that
// ran before this boundary changed. A change is a stop of its own, with reason
// StopDataBreakpoint, unless the entry stop, a step that ends or a pause is at this
// boundary: the stop that was reached first is the one reported, and the change is neither
// reported nor counted, as for a breakpoint (spec 9; data_bp.go). When the trap is set for
// the watchpoints alone and they found nothing, the hook returns without taking the lock.
func (e *Engine) OnTrap(m *vm.VM) {
	e.traps.Add(1)

	hit := e.watchTrap(m)
	if hit == nil && !e.trapOther.Load() && e.bps.WatchesActive() {
		return
	}

	e.mu.Lock()
	rec := e.cur
	if rec != nil && rec.established {
		// The world is stopped already, so this is not the program: it would be code
		// the engine runs itself on a fiber of its own, an evaluation, for which the VM
		// does not call OnTrap (eval.go), so this is the net under that. It must not
		// stop.
		e.mu.Unlock()
		return
	}

	fn, ip := m.DebugCurrent()
	atEntry := e.entryPending && e.isStmtStart(fn, ip)

	switch {
	case atEntry:
		// The first statement of the program. It also satisfies a request that was
		// waiting for the world to stop here.
		e.stopHere(m, stopRequest{reason: StopEntry, visible: true, trap: true})

	case e.stepDueLocked(m, fn, ip):
		// The step in progress ends here. It also satisfies a request that was
		// waiting for the world to stop here.
		e.stopHere(m, stopRequest{reason: StopStep, visible: true, trap: true})

	case hit != nil && !e.terminating.Load() && (rec == nil || !rec.pausePending):
		// A watched location changed in the instruction before this one. It also
		// satisfies a request for a safepoint that was waiting for the world to stop
		// here, as a breakpoint does; a pause comes first.
		e.stopAtData(m, hit)

	case rec != nil:
		// A request is waiting for the world to stop: this is the stop, whichever
		// instruction it is before.
		e.stopHere(m, stopRequest{reason: StopPause, visible: rec.pausePending, trap: true})

	default:
		// Nothing asks for a stop here: the entry search is still looking for a
		// statement start (and keeps the trap), a step is looking for its end (and
		// keeps it too), or the request that set the trap has been satisfied some
		// other way (a stop of an idle world) and the trap is stale.
		if !e.entryPending && !e.step.Active() && !e.bps.WatchesActive() {
			e.syncTrapLocked()
		}
		e.mu.Unlock()
	}
}

// OnBreak is called when the interpreter reaches an OpBreak that a breakpoint
// patched in, before the instruction it replaced has executed. It reports the hit,
// by stopping the world until the user resumes, and returns that instruction, the
// original, which the VM then executes without fetching it again.
//
// It looks the site up in the breakpoint table, and panics, with the site in the
// message, if it is not in it: an OpBreak that the engine did not put there is a
// bug, and returning anything else would run the wrong instruction. The lookup is
// all it costs when the program does not stop here, a map lookup under the read
// lock, and the paths that do not stop allocate nothing. The original is read first
// and returned at the end whatever happens in between: while the program is stopped
// here the user can delete the breakpoint, which puts the instruction back and takes
// the site out of the table, and the program must still execute what it was about to.
//
// What it does, in this order:
//
//   - During a debugger evaluation (DebugEvaluating) it returns the original at once.
//     Breakpoints are disabled while an expression runs (spec 11.2): no hit is
//     counted, no event is sent, and the skip-once mark is not touched. The running
//     coroutine is the scratch one, or a program coroutine that the evaluation
//     started, and neither may be stopped: the evaluation waits for them.
//   - If the skip-once mark is for this coroutine and this ip, it consumes the mark
//     and returns: OnTrap stopped the program here already, and the user was told
//     (see markSkipOnceLocked). That is also why a breakpoint at the instruction the
//     program is already stopped at is not hit when it resumes. Nothing is counted.
//   - If the engine is terminating it returns: nothing is reported, since nobody
//     would resume the stop, and the program must go on to its end. Nothing is
//     counted. The check is made with the engine lock held, which is what makes it
//     exact against a Terminate that is racing with the hit.
//   - Otherwise it is a hit. It counts one for every enabled breakpoint bound to the
//     site, and stops the world (stopHere) with the reason that follows from their
//     kinds and their ids (recordHits). It returns when the stop has ended.
//
// # A request that is in flight
//
// A Pause or a safepoint can be waiting for the world to stop when the program
// reaches a patched site: the trap bit, which is set before the request waits, was
// set after the interpreter looked at it for this instruction, so OnTrap did not get
// its turn, or the request began on another goroutine just then. The breakpoint
// answers it. stopHere finds the request's record, as it does for OnTrap, and the
// stop is the one the request asked for: the functions it queued run first, in the
// stop, and the pause is satisfied by it, reported as the breakpoint (making a stop
// visible clears the pending pause). There is one stop and one Stopped event, whatever
// the order of the two. If the other order happens, the trap is taken first and OnTrap
// makes the stop, for the pause or invisible for the safepoint, and this hook is
// called after its resume: a pause is then reported as the pause, and the breakpoint
// is skipped by the mark; a safepoint left no mark, so the breakpoint is a hit.
//
// # The entry stop and the other stops of OnTrap
//
// OnTrap runs before OnBreak for an instruction, so when both want to stop at one,
// the first wins and the other is skipped: a breakpoint on the first statement of
// the program gives one stop, the entry's (reason entry), and its hit count stays 0.
// The user is at that statement, told so, and continuing goes past the breakpoint
// there, as it does in any debugger for a breakpoint at the instruction it is stopped
// at. A pause that lands on a patched site is the same. This is what the skip-once
// mark of spec 7.1 is for, and the mark is only set for stops the user was told about.
//
// # Resuming does not hit the breakpoint again
//
// Whatever stops the program in this hook, the program goes on by executing the
// instruction that OnBreak returns, and the VM does not fetch the instruction at the
// site again: it dispatches the one it was given (`instr = OnBreak(); goto dispatch`).
// The next instruction boundary is at the next ip, whatever the instruction did, and
// it is OnTrap, if the trap is set, that is called there, for that ip. The OpBreak
// stays in the bytecode, and is fetched again only if the program comes back to the
// site: another iteration of a loop, or a recursive call. Those are hits, and are
// meant to be. The only way a resume could reach OnBreak for the same instruction
// twice is a stop in OnTrap, before the fetch, which is the case of the mark. A stop
// in OnBreak sets no mark, and needs none.
func (e *Engine) OnBreak(m *vm.VM) vm.Instr {
	fn, ip := m.DebugCurrent()
	site := patchSite{fn: fn, ip: ip}

	orig, bps, ok := e.bps.Lookup(site)
	if !ok {
		panic(fmt.Sprintf(
			"debugger: OnBreak at ip %d of %s, which is not a site the engine patched",
			ip, describeFn(fn)))
	}

	if m.DebugEvaluating() {
		return orig
	}

	// The VM calls the hooks one at a time, and the mark is set while the world is
	// stopped, on the goroutine that then returns to the interpreter: the stop
	// protocol orders them, and no lock is needed.
	co, _ := m.DebugCurrentCoroutine()
	here := stopSite{coID: co.ID(), patchSite: site}
	if e.skipOnce == here {
		e.skipOnce = stopSite{}
		e.skipsConsumed.Add(1)
		return orig
	}

	e.mu.Lock()
	if e.terminating.Load() {
		// Terminate sets the flag with e.mu held, so this is exact: a hit is either
		// counted and reported, when it got the lock before Terminate did, or neither.
		// (Checked without the lock, a Terminate that came between the check and the
		// lock would find the hit counted and the stop made invisible by stopHere.)
		e.mu.Unlock()
		return orig
	}
	if e.cur != nil && e.cur.established {
		// The world is stopped already: this is code the engine runs on a fiber of its
		// own, which is not the program's and must not stop (as in OnTrap). An
		// evaluation is caught above; this is the net under it.
		e.mu.Unlock()
		return orig
	}
	reason, ids := recordHits(bps)
	e.stopHere(m, stopRequest{reason: reason, visible: true, hits: ids})
	return orig
}

// describeFn names a function for a message, without assuming it exists.
func describeFn(fn *vm.Fn) string {
	if fn == nil {
		return "no function"
	}
	return fn.DebugInfo().Name
}

// OnError is called the first time an error is raised, at the raise site. It stops the
// world if one of the error filters is on for the error (err_bp.go), and ignores the errors
// that the engine's own termination raises, which Engine.terminating says.
func (e *Engine) OnError(m *vm.VM, err *vm.RuntimeError) {
	e.stopAtError(m, err)
}

// OnNativeCall is called before a native function runs, when the engine has asked
// for it (VM.SetNativeCallHook), which it does while a breakpoint on a native
// function is enabled. It stops the program if one is bound to fn (native_bp.go).
func (e *Engine) OnNativeCall(m *vm.VM, fn vm.Callable) { e.onNativeCall(m, fn) }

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
// held, and the inspection API works). A hold taken before Run does not delay
// the first fiber, so it is not used.
//
// It is also called, with DebugEvaluating true, for a coroutine that a debugger
// evaluation starts (spec 11.2), while the world is stopped. It must not park or
// stop then, and it does not: only the first coroutine of the program, which
// starts while the engine is Created, can stop here (at the gate), and an
// evaluation needs a program that is running. Every other coroutine is counted
// and announced, which is what the evaluation's coroutine needs.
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
// finished. It counts the coroutine out and sends CoroutineExited, and ends the step
// of the coroutine, if it had one (spec 8), and the watchpoints of the variables in its
// frames, which are gone (data_bp.go), with an event each before CoroutineExited. When the
// last one goes the program is
// draining: Run is about to return, and a stop that was being waited for will not
// happen (see OnExit).
func (e *Engine) OnCoroutineExit(m *vm.VM, id uint32, err error) {
	e.mu.Lock()
	e.live--
	e.stepExitedLocked(id)
	e.removeCoroutineWatchesLocked(id)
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
//   - the instructions that breakpoints patched are put back, and none is patched
//     from now on: the program is left as it was compiled (the breakpoint table
//     goes on working, and Breakpoints lists what was set). It is done before
//     Exited is sent;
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
	e.setTrapLocked(false)
	e.setStateLocked(StateExited)

	// A function that is running directly, before the program started or since it
	// exited, must finish before the queued ones run: they are serialized with it.
	for e.directBusy {
		e.cond.Wait()
	}
	e.directBusy = true
	e.directOwner = goid()

	// Nothing runs any more: the program is left as it was compiled, with every
	// instruction put back, and no breakpoint patches it from now on. This is done
	// before Exited is sent, with the direct slot held, so that whoever reacts to the
	// event finds the bytecode restored, and no function that runs directly reads it
	// while it is written. The queued functions below, and every later call, only
	// update the table.
	e.bps.Seal()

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
