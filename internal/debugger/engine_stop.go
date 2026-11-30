package debugger

import (
	"runtime/debug"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the stop protocol: how the world is stopped, how the functions
// that need it stopped are run, and how it is resumed. The overview is in the
// package documentation (engine.go).

// patchSite is an instruction of a function: where an OpBreak can be.
type patchSite struct {
	fn *vm.Fn
	ip int
}

// stopSite is where a coroutine stopped.
type stopSite struct {
	coID uint32
	patchSite
}

// stopRec is the record of a stop: from the moment the engine asks for the world
// to stop until the program runs again. There is at most one, Engine.cur, and
// every field is guarded by Engine.mu, except the channels, which are closed
// under it and received from outside it.
//
// A record goes through three stages. Requested: Pause or AtSafepoint created it
// (beginEpisodeLocked), taking the hold, and the world has not stopped. Pause and
// the queue say what the stop is for. Established: the world has stopped, in a
// hook (stopHere) or because it went idle (watch), the owner goroutine is running
// the loop (runLoop), and the fields that describe the stop are set. Ended: the
// loop returned (endLocked), and the record is gone from Engine.cur.
type stopRec struct {
	// held says that the record holds one count of the scheduler's hold, which it
	// gives back when it ends. Every record holds: a hook that starts a stop takes
	// the hold itself.
	held bool

	// idle is the channel of the hold that closes when no coroutine is active.
	idle <-chan struct{}

	// resolved is closed when the record is established or retired at exit: the
	// watcher, which waits for the world to go idle, stops waiting. ended is closed
	// when an established record is retired: the callers that waited for the
	// resume (Continue, Start, Pause racing with it) go on. closedResolved and
	// closedEnded keep them from being closed twice.
	resolved       chan struct{}
	ended          chan struct{}
	closedResolved bool
	closedEnded    bool

	// pausePending says that a Pause is waiting for a stop. Before the record is
	// established it is the stop of this record: when the world stops, the stop is
	// reported, with reason StopPause. On a stop the user sees that is being resumed
	// it is the next stop: a function that runs in it called Pause, which could not
	// wait for the resume, and endLocked asks for a new stop. queue holds the
	// functions that wait for the stopped world, in the order they were requested.
	pausePending bool
	queue        []*command

	// Set when the record is established.
	established bool
	gate        bool     // It is the start gate, not a stop: state Waiting.
	parked      bool     // A fiber is parked in a hook; otherwise the world is idle.
	owner       uint64   // The goroutine that runs the loop, to detect re-entrance.
	info        StopInfo // The coroutine and the reason, once the stop is visible.
	at          stopSite // Where the parked coroutine stopped, for the skip-once mark.
	visible     bool     // A Stopped event was sent: it ends only by an explicit resume.
	trap        bool     // The park was in OnTrap, before an instruction.

	// resume is set by whoever resumes the program (Continue, Start, Terminate).
	// The loop first runs what is queued, then ends the stop.
	resume bool
}

// stopRequest says what a hook wants of stopHere.
type stopRequest struct {
	// reason is the reason of the stop, for a visible one.
	reason StopReason

	// visible says whether the stop is one the user sees: a Stopped event is sent
	// and the engine becomes Stopped. A stop that is not visible only serves the
	// functions that are queued, and the engine stays Stopping.
	visible bool

	// gate marks the start gate: the engine becomes Waiting, and the stop ends
	// only by Start (or Terminate).
	gate bool

	// trap says that the hook is OnTrap, which stops before an instruction.
	trap bool

	// hits are the breakpoints that the stop is for, in ascending order: what the
	// Stopped event carries. OnBreak sets it.
	hits []BreakpointID

	// err describes the error that the stop is at, which StopInfo.Error carries.
	// OnError sets it.
	err *ErrorInfo

	// data has the changes that the stop is for, which StopInfo.Data carries. OnTrap sets
	// it for a change of a watched location (data_bp_hook.go).
	data []DataChange
}

// command is a function that waits for the stopped world: what AtSafepoint and
// WhileStopped queue, and the owner of the stop runs. done is closed when it has
// run, and err is its result, set before.
type command struct {
	fn   func(StopInfo)
	done chan struct{}
	err  error
}

// newRecLocked returns a record in the requested stage that holds the scheduler.
// It takes the hold, which never waits. e.mu must be held, and so must the
// invariant that no hold of the engine's is outstanding: the record is the only
// one there is, so the channel Hold returns is fresh (see VM.DebugHold on nesting).
func (e *Engine) newRecLocked() *stopRec {
	rec := &stopRec{
		resolved: make(chan struct{}),
		ended:    make(chan struct{}),
	}
	rec.idle = e.vm.DebugHold()
	rec.held = true
	return rec
}

// beginEpisodeLocked starts a stop that a request asks for, from Running: it
// takes the hold, sets the debug trap so that the running coroutine stops at its
// next instruction, and starts the watcher that notices if every coroutine
// blocks first. e.mu must be held and the state must be Running.
func (e *Engine) beginEpisodeLocked(pause bool) *stopRec {
	rec := e.newRecLocked()
	rec.pausePending = pause
	e.cur = rec
	e.setStateLocked(StateStopping)
	e.syncTrapLocked()
	e.watchers.Go(func() { e.watch(rec) })
	return rec
}

// syncTrapLocked sets the debug trap to what the engine needs now: set while a
// request waits for the world to stop, the entry stop is pending, a step is in
// progress, or a watchpoint is enabled, and clear otherwise, so that a program that
// runs freely costs nothing. The users of the trap, stepping and the watchpoints, do
// not set or clear it: they change what this decides from, and call it. Every change
// to what it depends on calls this, with e.mu held, so that the writes of the bit are
// in the order of the state changes and the last one reflects the last state. A function
// that runs in a stop calls it when it returns (execute), which is how the watchpoints
// that it set, enabled, disabled and deleted are accounted for.
//
// The watchpoints do not hold the trap once the program is being terminated: nothing
// is reported then, and the program has only to end.
func (e *Engine) syncTrapLocked() {
	other := e.entryPending || e.step.Active() || (e.cur != nil && !e.cur.established)
	e.trapOther.Store(other)
	e.setTrapLocked(other || (!e.terminating.Load() && e.bps.WatchesActive()))
}

// syncTrap is syncTrapLocked for a caller that does not hold e.mu.
func (e *Engine) syncTrap() {
	e.mu.Lock()
	e.syncTrapLocked()
	e.mu.Unlock()
}

// setTrapLocked is the one place that writes the VM's debug trap, and keeps what it wrote
// for TrapForTest. e.mu must be held, so that the writes are in order.
func (e *Engine) setTrapLocked(on bool) {
	e.trapOn.Store(on)
	e.vm.SetDebugTrap(on)
}

// watch waits for the world to go idle while rec waits for it to stop. If a hook
// parks first, or the record is retired, it ends. If the scheduler goes idle
// first, it makes the stop and owns it.
func (e *Engine) watch(rec *stopRec) {
	select {
	case <-rec.idle:
	case <-rec.resolved:
		return
	}

	e.mu.Lock()
	if e.cur != rec || rec.established {
		// A hook parked the coroutine, or the record has been retired.
		e.mu.Unlock()
		return
	}
	if e.live == 0 {
		// The last coroutine has exited: the world went idle because the program is
		// ending, and there is nothing to stop. OnExit retires the record, runs what
		// is queued and drops the pause (spec 8: a pause racing with the exit
		// resolves to the exit).
		e.mu.Unlock()
		return
	}
	e.establishIdleLocked(rec)
	e.mu.Unlock()

	e.runLoop(rec)
}

// establishIdleLocked makes rec the stop of an idle world: no coroutine is
// active, the scheduler is held and the idle channel has been received from, so
// the goroutine calling this has acquired what every coroutine did before it
// blocked. It reports a blocked coroutine. e.mu must be held, on the watcher's
// goroutine.
func (e *Engine) establishIdleLocked(rec *stopRec) {
	rec.established = true
	rec.parked = false
	rec.owner = goid()
	rec.info = StopInfo{Idle: true, CoroutineID: e.idleCoroutineLocked()}
	e.closeResolvedLocked(rec)

	if rec.pausePending {
		e.makeVisibleLocked(rec, StopPause)
	}
	e.syncTrapLocked()
}

// idleCoroutineLocked returns the coroutine an idle stop reports: the lowest id
// of those blocked in a native function, which is what spec 7.5 says, or, if
// none is blocked (their natives have returned: they are ready, waiting for the
// dispatch the hold forbids), the lowest id of all. It is only called with the
// world idle, so the coroutines are inspectable.
func (e *Engine) idleCoroutineLocked() uint32 {
	all := e.vm.DebugCoroutines() // Sorted by id.
	for _, co := range all {
		if co.Info().State == vm.CoroutineBlocked {
			return co.ID()
		}
	}
	if len(all) > 0 {
		return all[0].ID()
	}
	return 0
}

// stopHere stops the world in the hook that calls it. It is the only place from
// which a hook does. e.mu must be held, since the decision to stop was made under
// it, and stopHere releases it before it parks. It returns, with the lock
// released, when the stop has ended and the program may go on.
//
// If the engine has no stop yet (a hook starts the stop: the entry, a breakpoint),
// stopHere takes the hold itself. If a request is waiting for the world to stop
// (Pause, AtSafepoint), the stop is the one it asked for: the hold is its, and the
// functions it queued run first.
//
// It must be called on the fiber's goroutine, from the hook, while the world is
// not stopped: a hook that runs during a stop belongs to an evaluation that the
// engine started, and must not stop it again. That no second coroutine can reach
// a hook while the stop lasts, SwitchToNew included, is the argument under
// "All-stop" in the package documentation.
func (e *Engine) stopHere(m *vm.VM, req stopRequest) {
	if e.terminating.Load() && !req.gate {
		// Nothing is reported once the program is being terminated: nobody would
		// resume the stop, and the program must go on to its end. The world still
		// stops, for the functions that are queued, and the stop ends when they
		// have run.
		req.visible = false
	}

	rec := e.cur
	if rec == nil {
		rec = e.newRecLocked()
		e.cur = rec
	} else if rec.established {
		panic("debugger: internal error: a hook stopped the world while it was already stopped")
	}

	// This goroutine is the fiber of the running coroutine: the hook is running on
	// it, and DebugCurrent and DebugCurrentCoroutine say where it stands.
	fn, ip := m.DebugCurrent()
	co, _ := m.DebugCurrentCoroutine()

	rec.established = true
	rec.parked = true
	rec.gate = req.gate
	rec.trap = req.trap
	rec.owner = goid()
	rec.info = StopInfo{CoroutineID: co.ID(), HitBreakpointIDs: req.hits, Error: req.err, Data: req.data}
	rec.at = stopSite{coID: co.ID(), patchSite: patchSite{fn: fn, ip: ip}}
	e.closeResolvedLocked(rec)

	switch {
	case req.visible:
		e.makeVisibleLocked(rec, req.reason)
	case req.gate:
		e.setStateLocked(StateWaiting)
	case e.state == StateRunning:
		// A stop that is not visible, started by a hook rather than by a request,
		// only serves the functions that will be queued for it.
		e.setStateLocked(StateStopping)
	}
	// Otherwise a request created the record, and the engine is Stopping already.
	e.syncTrapLocked()
	e.mu.Unlock()

	e.runLoop(rec)
}

// makeVisibleLocked makes the stop the user sees: it sets the reason, sends the
// Stopped event, and makes the engine Stopped. It satisfies a pending pause, and
// the entry, and ends the step that is in progress, if there is one. e.mu must be
// held, with rec established.
func (e *Engine) makeVisibleLocked(rec *stopRec, reason StopReason) {
	rec.visible = true
	rec.pausePending = false
	rec.info.Reason = reason
	if reason == StopEntry {
		e.entryPending = false
	}
	e.stepStoppedLocked()
	e.setStateLocked(StateStopped)
	e.emitLocked(eventRec{kind: evStopped, stop: rec.info})
}

// runLoop is the command loop of an established stop. The goroutine that calls it
// is the stop's owner: the fiber's, parked in its hook, or the watcher's, for an
// idle world. It runs the functions that are queued, in order, and waits for more,
// until the stop ends, which it ends itself:
//
//   - when a resume was asked for and the queue is empty (Continue, Start,
//     Terminate: the loop first runs what was requested before the resume, so that
//     a function that was accepted always runs);
//   - when the stop is not visible, is not the start gate, and the queue is empty:
//     a stop that only served safepoints has nothing left to wait for;
//   - when a Pause arrived while such a stop was in progress: it becomes visible
//     first, and only then waits for the resume.
//
// e.mu must not be held.
func (e *Engine) runLoop(rec *stopRec) {
	e.mu.Lock()
	for {
		switch {
		case e.cur != rec:
			// OnExit retired the record. It cannot happen while a stop is established,
			// since the program cannot end then; this is only so that a bug there is a
			// finished goroutine and not a stuck one.
			e.mu.Unlock()
			return

		case len(rec.queue) > 0:
			cmd := rec.queue[0]
			rec.queue[0] = nil
			rec.queue = rec.queue[1:]
			info := rec.info
			e.mu.Unlock()
			e.execute(cmd, info)
			e.mu.Lock()

		case rec.pausePending && !rec.visible && !rec.gate:
			e.makeVisibleLocked(rec, StopPause)

		case rec.resume || (!rec.visible && !rec.gate) || (e.terminating.Load() && !rec.gate):
			// The last clause is a safety net: Terminate resumes a stop that is
			// visible when it is called, and nothing makes a stop visible after, but
			// a stop that nobody will resume would hang the program, and the program
			// must always be able to end.
			e.endLocked(rec)
			e.mu.Unlock()
			return

		default:
			e.cond.Wait()
		}
	}
}

// endLocked ends an established stop: it sends Continued if the stop was visible,
// gives the hold back, forgets the record, makes the engine Running and sets the
// trap to what is needed now. The order matters: the hold is released before the
// engine says Running, so that the next stop, which begins in Running, takes a
// fresh hold (see VM.DebugRelease), and everything is done under the lock, so that
// no hook of a coroutine that resumes sees a half-ended stop. If a Pause is waiting
// for the end of the stop (rec.pausePending: see Pause) the next stop begins here,
// after Continued, and the engine is Stopping when this returns. e.mu must be held.
func (e *Engine) endLocked(rec *stopRec) {
	if rec.visible {
		e.emitLocked(eventRec{kind: evContinued, stop: rec.info})
	}
	e.markSkipOnceLocked(rec)
	e.watchStopEndedLocked()
	e.handles.Invalidate()
	if rec.held {
		e.vm.DebugRelease()
	}
	e.cur = nil
	e.setStateLocked(StateRunning)
	if rec.pausePending {
		e.beginEpisodeLocked(true)
	} else {
		e.syncTrapLocked()
	}
	e.closeEndedLocked(rec)
	e.cond.Broadcast()
}

// markSkipOnceLocked sets the skip-once mark of spec 7.1 when the stop ends: the
// trap is taken before the instruction is fetched, so a stop in OnTrap at an ip
// that holds an OpBreak is followed, when the program resumes, by OnBreak for the
// same ip. A debugger that has reported a stop there must not report a
// breakpoint as well, and OnBreak consumes the mark, for the first break at this
// coroutine and ip, to skip the hit.
//
// The mark is for the stops the user was told about. A stop that only served
// safepoints (invisible: no Stopped event, and nothing the user could have
// seen) must not set it: the breakpoint at the instruction the program was
// stopped before has not been reported by anyone, and a mark would make OnBreak
// swallow its hit, because a safepoint happened to land on it. A trap stop that a
// Pause turned visible counts. The site is looked up when the stop ends, and not
// when it began, so a breakpoint that the user deleted, or added, during the stop
// is taken as it is now. e.mu must be held.
func (e *Engine) markSkipOnceLocked(rec *stopRec) {
	if !rec.parked || !rec.trap || !rec.visible || rec.at.fn == nil {
		return
	}
	_, patched := e.bps.Original(rec.at.patchSite)
	if patched {
		e.skipOnce = rec.at
	}
}

// resumeLocked asks the owner of rec to end the stop once what is queued has run,
// and returns the channel that is closed when it has. The state does not change
// until then: while the loop finishes, the engine is still Stopped, and the
// methods that arrive wait for the end. e.mu must be held, with rec established
// and not resuming already.
func (e *Engine) resumeLocked(rec *stopRec) <-chan struct{} {
	rec.resume = true
	e.cond.Broadcast()
	return rec.ended
}

// onOwnerLocked reports whether the calling goroutine owns the current stop, or
// is running a function directly (before the program starts, or after it has
// exited): the goroutines that the methods that wait must not be called from,
// because they would wait for what they are in the middle of. It asks for the
// goroutine's id only when there is an owner to compare it with. e.mu must be
// held.
func (e *Engine) onOwnerLocked() bool {
	stopOwner := uint64(0)
	if e.cur != nil && e.cur.established {
		stopOwner = e.cur.owner
	}
	directOwner := uint64(0)
	if e.directBusy {
		directOwner = e.directOwner
	}
	if stopOwner == 0 && directOwner == 0 {
		return false
	}
	g := goid()
	return g != 0 && (g == stopOwner || g == directOwner)
}

// closeResolvedLocked closes rec.resolved, once.
func (e *Engine) closeResolvedLocked(rec *stopRec) {
	if !rec.closedResolved {
		rec.closedResolved = true
		close(rec.resolved)
	}
}

// closeEndedLocked closes rec.ended, once.
func (e *Engine) closeEndedLocked(rec *stopRec) {
	if !rec.closedEnded {
		rec.closedEnded = true
		close(rec.ended)
	}
}

// execute runs a queued function, and survives its panic: it becomes the error
// the caller gets. It sets the debug trap to what is needed when the function has
// run, which it may have changed (a watchpoint set, enabled, disabled or deleted), and
// closes done last. It runs on the owner's goroutine, or, at exit, on the one that ran
// Run.
//
// A function that calls runtime.Goexit (t.FailNow, in a test) is not survived:
// Goexit cannot be recovered from, and it would end the goroutine of the fiber
// that is parked in its hook. The functions of the engine do not call it.
func (e *Engine) execute(cmd *command, info StopInfo) {
	defer close(cmd.done)
	defer e.syncTrap()
	defer func() {
		r := recover()
		if r != nil {
			cmd.err = &PanicError{Value: r, Stack: debug.Stack()}
		}
	}()
	cmd.fn(info)
}
