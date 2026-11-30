package debugger

// This file has the methods that the rest of the debugger calls: Start,
// Continue, Pause, Terminate, AtSafepoint and WhileStopped. They can be called
// from any goroutine at any time. Each says in which states it is valid and what
// it returns in the others, always with one of the errors of engine_errors.go.

// Start tells the engine that the program may run. It is accepted once.
//
//   - Waiting: the program is parked at the start gate, and Start opens it. If
//     opts.StopOnEntry is set, the program stops at its first statement (the
//     first statement start any coroutine reaches, which is in the initializer of
//     a package when there is one). Start returns when the gate is open and the
//     engine is Running.
//   - Created: Start before the VM runs. It is recorded, and honored when the
//     program starts: there is no gate to wait at, and StopOnEntry works as above.
//   - Running, Stopping, Stopped (the program runs without WaitForStart, or has
//     been running when Start is called): Start is accepted and changes nothing.
//     StopOnEntry is ignored, since the program has started (spec 13.1).
//   - Exited: ErrExited.
//
// A second call returns ErrAlreadyStarted, in every state but Exited. It returns
// ErrReentrant when it would wait for the goroutine it is called from.
func (e *Engine) Start(opts StartOptions) error {
	for {
		e.mu.Lock()
		if e.state == StateExited {
			e.mu.Unlock()
			return ErrExited
		}
		if e.started {
			e.mu.Unlock()
			return ErrAlreadyStarted
		}

		switch e.state {
		case StateCreated:
			e.started = true
			e.armEntryLocked(opts)
			e.mu.Unlock()
			return nil

		case StateWaiting:
			rec := e.cur
			if rec.resume {
				// Terminate is opening the gate. Wait for it, and see what is left.
				ended := rec.ended
				e.mu.Unlock()
				<-ended
				continue
			}
			if e.onOwnerLocked() {
				e.mu.Unlock()
				return ErrReentrant
			}
			e.started = true
			e.armEntryLocked(opts)
			ended := e.resumeLocked(rec)
			e.mu.Unlock()
			<-ended
			return nil

		default:
			// The program started by itself: there is nothing to open.
			e.started = true
			e.mu.Unlock()
			return nil
		}
	}
}

// armEntryLocked makes the program stop at its first statement, when the options
// ask for it and the program has not been terminated: it sets the pending flag and
// the trap, which must be in place before the program runs its first instruction.
// e.mu must be held.
func (e *Engine) armEntryLocked(opts StartOptions) {
	if !opts.StopOnEntry || e.terminating.Load() {
		return
	}
	e.entryPending = true
	e.syncTrapLocked()
}

// Continue resumes the program, which must be Stopped: every coroutine goes on,
// the one that was parked first, or, after an idle stop, in the order their
// blocking operations completed. It returns when the resume is committed and the
// engine is Running, not when the program stops again, and a Continued event has
// been sent.
//
//   - Stopped: resumes. If another method is already resuming the stop (a
//     concurrent Continue), the call returns ErrNotStopped.
//   - Created, Waiting: ErrNotStarted (Start is what lets the program run).
//   - Running, Stopping: ErrNotStopped. A Stopping engine has not stopped yet, or
//     has stopped only to run safepoint functions, which is not a stop the user
//     can resume.
//   - Exited: ErrExited.
//
// An evaluation that is running in the stop (Evaluate) is cancelled, and Continue
// returns after it has ended, as it does after any function that runs in the stop:
// the evaluation fails with an error that satisfies errors.Is(err, ErrEvalCancelled).
//
// It returns ErrReentrant when called from a function that AtSafepoint or
// WhileStopped is running.
func (e *Engine) Continue() error {
	e.mu.Lock()
	switch e.state {
	case StateCreated, StateWaiting:
		e.mu.Unlock()
		return ErrNotStarted
	case StateExited:
		e.mu.Unlock()
		return ErrExited
	case StateRunning, StateStopping:
		e.mu.Unlock()
		return ErrNotStopped
	}

	rec := e.cur
	if rec.resume {
		e.mu.Unlock()
		return ErrNotStopped
	}
	if e.onOwnerLocked() {
		e.mu.Unlock()
		return ErrReentrant
	}
	e.cancelEvalLocked(ErrEvalCancelled)
	ended := e.resumeLocked(rec)
	e.mu.Unlock()
	<-ended
	return nil
}

// Pause asks the program to stop. It returns once the request is registered; the
// Stopped event, with reason StopPause, arrives when the world has stopped: before
// the next instruction of whichever coroutine runs next, or at once if none is
// running because all of them are blocked in native functions (then the event
// says Idle, and reports a blocked coroutine). A coroutine that is in the middle
// of a native function that does not return to the VM (a long computation) does
// not stop until it does.
//
//   - Running: registers the pause.
//   - Stopping: the pause is added to the stop that is on its way, so that it is
//     reported, and not lost: a stop that was to serve a safepoint becomes a stop
//     the user sees. A pause that is pending already is not repeated.
//   - Stopped: nothing to do, and no error: the program is stopped already. If the
//     stop is being resumed (Continue has begun it), the pause is for what follows:
//     a caller waits for the resume to end and registers it then, and a function
//     that runs in the stop (WhileStopped, AtSafepoint), which cannot wait, leaves
//     it to the end of the stop. Either way the program stops again right after
//     the resume, with reason pause, and the Stopped event comes after Continued.
//     The one effect it has is on an evaluation that is running in the stop
//     (Evaluate): it is cancelled, and fails with an error that satisfies
//     errors.Is(err, ErrEvalCancelled). The stop does not end, and no event is sent;
//     this is how a client interrupts an expression that does not return.
//   - Running, Stopping or Stopped, while the entry stop is still pending: nothing
//     to do, and no error: the entry stop is the next stop (the program is a few
//     instructions from it), and a pause would stop before the first statement, at
//     an instruction that has no source position.
//   - Created, Waiting: ErrNotStarted.
//   - Exited: ErrExited.
//   - After Terminate: ErrTerminating.
//
// A pause that races with the end of the program resolves to the end: no Stopped
// event is sent and nothing waits. A pause that is on its way when the program
// reaches a patched instruction is answered by the breakpoint: there is one stop,
// whose reason is the breakpoint's, and the pause is satisfied by it (see OnBreak).
func (e *Engine) Pause() error {
	for {
		e.mu.Lock()
		switch e.state {
		case StateCreated, StateWaiting:
			e.mu.Unlock()
			return ErrNotStarted
		case StateExited:
			e.mu.Unlock()
			return ErrExited
		}
		if e.terminating.Load() {
			e.mu.Unlock()
			return ErrTerminating
		}
		// A pause is also what cancels an evaluation: it is what the stop is busy with,
		// and it has no end of its own that a client could wait for. It does so
		// whatever else the pause turns out to be.
		e.cancelEvalLocked(ErrEvalCancelled)
		if e.entryPending {
			// The entry stop is the next stop, whatever the engine does before it
			// (run, serve a safepoint, stop at a breakpoint before the first
			// statement): the pause has nothing to add, and must not make a stop of its
			// own, at an instruction that has no source position.
			e.mu.Unlock()
			return nil
		}

		switch e.state {
		case StateStopped:
			rec := e.cur
			if rec.resume {
				// The program is about to run again: the pause is meant for what
				// follows, so wait for the resume to finish and register it then.
				if e.onOwnerLocked() {
					// A function that runs in the stop cannot wait for the resume,
					// which waits for it: the end of the stop registers the pause
					// (see endLocked).
					rec.pausePending = true
					e.mu.Unlock()
					return nil
				}
				ended := rec.ended
				e.mu.Unlock()
				<-ended
				continue
			}
			e.mu.Unlock()
			return nil

		case StateStopping:
			rec := e.cur
			rec.pausePending = true
			e.cond.Broadcast() // A stop that serves safepoints turns visible.
			e.mu.Unlock()
			return nil

		default: // StateRunning
			e.beginEpisodeLocked(true)
			e.mu.Unlock()
			return nil
		}
	}
}

// Terminate ends the program, with VM.SignalError and the error ErrTerminated,
// which a try/catch cannot catch. It is valid in every state, and can be called
// any number of times. It returns once the request is committed; Exited, with an
// error that satisfies errors.Is(err, ErrTerminated), and Terminated follow, and
// Wait waits for them. After it, error hooks are ignored (the termination is not
// a fault of the program), Pause fails with ErrTerminating, and no stop is made
// for the entry.
//
// Every call made before the program has exited injects the error again, not only
// the first. The first is what ends a program, and the ones after it end a program
// that it did not end: a coroutine that has taken the error runs its defers as
// ordinary code, with no error pending, so a defer that does not return (a loop, a
// wait for something that never comes) keeps the program alive, and the next call
// raises the error in it. For the same reason a call that is made while the defers
// of a program that is ending are doing their work cuts that work short. Every
// call is one of the cases that follow.
//
//   - Created: the error is injected before the VM runs. When it does, the program
//     ends at its first instruction boundary, without running any of its code: the
//     coroutine is created and OnCoroutineStart is called, since Run does that
//     before it looks for an error, and then the error is delivered before the
//     first instruction. Nothing happens if the VM is never run.
//   - Waiting: the same, after opening the gate. The program does not run.
//   - Running: the error is delivered by every coroutine at its next instruction,
//     and the ones blocked in native functions are woken up (the VM cancels them).
//   - Stopping: the request in progress finishes (its functions run), and the
//     program ends after it.
//   - Stopped: it resumes the program so that the error is delivered, like
//     Continue, and returns when the resume is committed. A Continued event is
//     sent. An evaluation that is running in the stop (Evaluate) is cancelled first,
//     and the resume waits for it to end.
//   - Exited: nothing to do.
//
// An error injected while a coroutine is stopped in a hook is delivered at the
// next instruction boundary, so the instruction the coroutine was stopped before
// still runs. If it is a native call that blocks (sleep, a read) the call does not
// wait: SignalError cancels only the coroutines that are blocked when it is
// called, and this one was not, but VM.Block looks for an error that was injected
// and has not been taken yet, and cancels a call it is entered with. So a program
// that is stopped right before sleep(3600), at an instruction breakpoint on the
// call, ends at once when it is terminated, and not an hour later.
func (e *Engine) Terminate() error {
	e.mu.Lock()
	if e.state == StateExited {
		e.mu.Unlock()
		return nil
	}

	// Every call injects the error, not only the first (see the documentation). The
	// rest of this is the same each time.
	e.terminating.Store(true)
	e.entryPending = false
	if e.cur != nil {
		// A pause that has not been honored yet is dropped: no stop is made for
		// it, since nobody would resume it (see stopHere).
		e.cur.pausePending = false
	}
	e.syncTrapLocked()
	e.cancelEvalLocked(ErrTerminated)
	e.vm.SignalError(ErrTerminated)
	e.cond.Broadcast() // A stop that is waiting may have to end now.

	var ended <-chan struct{}
	if e.state == StateWaiting || e.state == StateStopped {
		rec := e.cur
		if !rec.resume {
			ended = e.resumeLocked(rec)
			if e.onOwnerLocked() {
				// Called from a function that runs on the goroutine the loop is on:
				// the loop ends when the function returns.
				ended = nil
			}
		}
	}
	e.mu.Unlock()

	if ended != nil {
		<-ended
	}
	return nil
}

// AtSafepoint runs fn exactly once while the world is stopped, and returns after
// fn has finished. It is how the engine's code touches the VM: patching OpBreak,
// reading frames, writing variables (everything of the inspection API) happens in
// a safepoint or in WhileStopped. fn must not call the methods of the engine that
// wait (they return ErrReentrant), must return normally (not call
// runtime.Goexit), and should be short: the program does not run meanwhile. A
// panic in fn is recovered and returned as a *PanicError; the engine is left
// consistent.
//
// A safepoint is a short stop that is not reported: no Stopped and no Continued
// event, and the engine is Stopping, not Stopped. The exception is a safepoint that
// is on its way when the program reaches a patched instruction: the breakpoint
// answers it (see OnBreak), the stop is reported as the breakpoint's, fn runs in it,
// and the program stays stopped until it is continued. fn runs on the goroutine that
// owns the stop: the fiber's own, parked in its hook (so DebugCurrentCoroutine and
// the rest of the inspection API are valid in it), or, when every coroutine is
// blocked, a goroutine of the engine that has acquired their state. What happens
// depends on the state:
//
//   - Running: the engine takes the scheduler's hold and sets the debug trap, the
//     program stops at its next instruction (or is idle already), fn runs, and the
//     program goes on, with the trap clear again unless something else needs it.
//     The call waits for that, for as long as the running coroutine takes to reach
//     an instruction.
//   - Stopping: fn joins the stop that is on its way, or that is running safepoint
//     functions, and runs in that stop.
//   - Stopped, Waiting: fn runs in the stop, without resuming anything. At the
//     start gate (Waiting) the stop is the parked main coroutine, before its first
//     instruction, and the inspection API works on it.
//   - Created: nothing runs yet. fn runs on the caller's goroutine, and the
//     program cannot start until it has returned: if Run is called meanwhile, the
//     first coroutine waits in OnCoroutineStart. There are no coroutines or frames,
//     so what is meaningful is what needs none: PatchBreak and RestoreInstr, the
//     globals of a package (DebugGlobal, DebugSetGlobal: NewVM allocated them),
//     and reading the program. VM.DebugCurrent and VM.DebugCurrentCoroutine are
//     not valid: Run sets VM.co before the engine hears of the coroutine, so they
//     would race with it, and DebugCoroutines may list the main coroutine, which
//     has not run an instruction, or nothing.
//   - Exited: nothing runs any more. fn runs on the caller's goroutine, and what
//     is meaningful is the same as in Created, and the globals as the program left
//     them. There are no coroutines or frames, and VM.co is stale.
//
// Concurrent calls are serialized: fn never overlaps another function of the
// engine. A call that races with Continue, Pause, Terminate or the end of the
// program either runs fn once, while the world is stopped, or, if it can no longer
// be run in a stop, runs it as in Exited: it never runs fn against a running
// world, and it does not wait for ever. A function that was waiting for a stop
// when the program ended runs, on the goroutine that ran Run, after the VM has
// shut down.
//
// It returns ErrReentrant, without running fn, when called from a function that
// is running in a safepoint or a stop, or directly.
func (e *Engine) AtSafepoint(fn func()) error {
	if fn == nil {
		return errNilFunc
	}
	return e.runAt(func(StopInfo) { fn() }, false)
}

// WhileStopped runs fn while the program is stopped, and returns after fn has
// finished. It is AtSafepoint for the stop the user sees: it never makes the
// world stop, and it fails when the program is not stopped. fn is given the
// description of the stop. The rules for fn, for the goroutine it runs on and for
// panics are those of AtSafepoint.
//
//   - Stopped: runs fn in the stop, without resuming anything.
//   - Running, Stopping: ErrNotStopped. A stop that is on its way is not waited
//     for: use AtSafepoint for that.
//   - Created, Waiting: ErrNotStarted.
//   - Exited: ErrExited.
//
// A call that loses a race with Continue returns ErrNotStopped without running
// fn, or runs fn before the program resumes: a function that is queued always runs
// before the resume.
func (e *Engine) WhileStopped(fn func(stop StopInfo)) error {
	if fn == nil {
		return errNilFunc
	}
	return e.runAt(fn, true)
}

// runAt is AtSafepoint and WhileStopped: it gets fn run in the state-dependent
// way, and waits for it. stoppedOnly selects WhileStopped's rules.
func (e *Engine) runAt(fn func(StopInfo), stoppedOnly bool) error {
	cmd := &command{fn: fn, done: make(chan struct{})}

	for {
		e.mu.Lock()
		state := e.state

		switch state {
		case StateCreated, StateExited:
			if stoppedOnly {
				e.mu.Unlock()
				if state == StateExited {
					return ErrExited
				}
				return ErrNotStarted
			}
			if e.onOwnerLocked() {
				e.mu.Unlock()
				return ErrReentrant
			}
			if e.directBusy {
				// Another function is running directly. Wait for it, and look again:
				// the program may have started or exited meanwhile.
				e.cond.Wait()
				e.mu.Unlock()
				continue
			}
			e.runDirectLocked(cmd)
			return cmd.err

		case StateWaiting:
			if stoppedOnly {
				e.mu.Unlock()
				return ErrNotStarted
			}
			if e.cur.resume {
				// Start, or Terminate, is opening the gate. Run in the program's
				// first moments instead, as a safepoint of a running program.
				ended := e.cur.ended
				e.mu.Unlock()
				<-ended
				continue
			}
			if e.onOwnerLocked() {
				e.mu.Unlock()
				return ErrReentrant
			}
			e.enqueueLocked(e.cur, cmd)

		case StateStopped:
			rec := e.cur
			if rec.resume {
				// The stop is ending. A function that arrives now is for the next
				// stop, if there is one: wait for the resume, and look again.
				if stoppedOnly {
					e.mu.Unlock()
					return ErrNotStopped
				}
				ended := rec.ended
				e.mu.Unlock()
				<-ended
				continue
			}
			if e.onOwnerLocked() {
				e.mu.Unlock()
				return ErrReentrant
			}
			e.enqueueLocked(rec, cmd)

		case StateStopping:
			if stoppedOnly {
				e.mu.Unlock()
				return ErrNotStopped
			}
			if e.onOwnerLocked() {
				e.mu.Unlock()
				return ErrReentrant
			}
			e.enqueueLocked(e.cur, cmd)

		default: // StateRunning
			if stoppedOnly {
				e.mu.Unlock()
				return ErrNotStopped
			}
			rec := e.beginEpisodeLocked(false)
			e.enqueueLocked(rec, cmd)
		}

		e.mu.Unlock()
		<-cmd.done
		return cmd.err
	}
}

// enqueueLocked queues cmd for the owner of rec, and wakes it. The owner runs
// everything that is queued before it ends the stop. e.mu must be held.
func (e *Engine) enqueueLocked(rec *stopRec, cmd *command) {
	rec.queue = append(rec.queue, cmd)
	e.cond.Broadcast()
}

// runDirectLocked runs cmd on the calling goroutine, as AtSafepoint does when the
// program is not running: before it starts and after it has exited. It holds the
// direct slot while it runs, which keeps other direct functions out, and keeps the
// program from starting (OnCoroutineStart waits for it) and from being declared
// exited. e.mu must be held; it is released before cmd runs and before return.
func (e *Engine) runDirectLocked(cmd *command) {
	e.directBusy = true
	e.directOwner = goid()
	e.mu.Unlock()

	e.execute(cmd, StopInfo{})

	e.mu.Lock()
	e.directBusy = false
	e.directOwner = 0
	e.cond.Broadcast()
	e.mu.Unlock()
}
