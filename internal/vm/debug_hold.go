package vm

// This file gives the debugger engine the scheduler's hold. The scheduler is an
// unexported field of VM, and the engine, which lives in another package, has no
// other way to stop it from dispatching fibers. The invariants are those of
// fiber.Scheduler.Hold and Release (internal/fiber/scheduler.go) and of
// docs/debugger_notes/S1.md section 3.1; they are restated here because they are
// the obligations of whoever calls these two functions.

// DebugHold stops the scheduler from dispatching coroutines until the matching
// DebugRelease, and returns a channel that is closed when the world is idle:
// the scheduler is held and no coroutine is active, which is to say that every
// coroutine is blocked in a native function (or ready, waiting for a dispatch
// that the hold forbids). It is how the engine stops the world.
//
// What the caller has to know:
//
//   - It never waits. It records the hold and returns, because its caller is
//     often the running coroutine itself, in a Debugger hook about to park.
//   - Holds nest. Every DebugHold needs its own DebugRelease, and the scheduler
//     dispatches again only after the last one. Nested holds share their idle
//     channel: a hold taken while another is outstanding returns the channel of
//     the first, which is already closed if the world has been idle at any time
//     since the first was taken. A caller that wants to know whether the world is
//     idle now must therefore take the first hold of its stop, and not nest it
//     inside one that is outstanding, or it takes a stale answer for a fresh one.
//     The first hold after the last release returns a new channel, and a channel
//     that is still open when its hold is released is never closed.
//   - The running coroutine is not interrupted. It keeps executing until it
//     blocks, ends, or parks inside a Debugger hook; a hold does not park it. The
//     engine sets the debug trap (SetDebugTrap) for that, takes the hold, and
//     waits for either the hook to park or the channel to close.
//   - A coroutine that another one starts (StartCoroutine) still starts at once:
//     that is a hand-off, not a dispatch. The debug trap is what stops it at its
//     first instruction.
//   - A coroutine that finishes its blocking native function while the world is
//     held is queued as ready, and waits. After the last release the ready
//     coroutines resume in the order they became ready.
//   - The channel is closed under the scheduler's mutex, so receiving from it
//     acquires every write to the program's state that the coroutines made before
//     they stopped being active. That is what makes the inspection API valid on
//     any goroutine while the world is idle.
//   - A hold taken before Run does not delay the first coroutine, and the channel
//     it returns is already closed, since nothing is active, and stays closed for
//     as long as the hold lasts: do not hold before Run. The engine stops the
//     program before its first instruction from OnCoroutineStart instead, once
//     Run is live.
//
// The world is stopped, in the sense the inspection API needs, when the
// scheduler is held and either the active coroutine is parked inside a hook, or
// no coroutine is active.
func (m *VM) DebugHold() (idle <-chan struct{}) {
	return m.sched.Hold()
}

// DebugRelease undoes one DebugHold. When the last hold is released the
// scheduler dispatches the coroutines that are ready again, in the order they
// became ready. A coroutine that is still active, one parked inside a hook, goes
// on running first: nothing is dispatched until it blocks or ends.
//
// It panics, leaving the scheduler as it was, when there is no outstanding hold:
// a stray release would let a stopped world run on silently. It also panics when
// it would drop the last hold while the scheduler is running an exclusive fiber
// for an evaluation (fiber.Scheduler.RunExclusive): whoever resumes the world has
// to cancel the evaluation and wait for it first.
//
// It orders everything the caller wrote to the program's state while the world
// was stopped before whatever the resumed coroutines do next, through the
// scheduler's mutex.
func (m *VM) DebugRelease() {
	m.sched.Release()
}
