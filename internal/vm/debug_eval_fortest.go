package vm

// This file holds accessors that exist only so that tests outside package vm can
// stop the world and look at the state of a coroutine that the public API does not
// show, to test DebugEval. They are not part of the API for other users of the
// package.

// HoldForTest holds the VM's scheduler, which is what the debugger engine does to
// stop the world: no coroutine is dispatched until the matching ReleaseForTest. It
// returns the idle channel of fiber.Scheduler.Hold: closed as soon as no coroutine
// is active.
func (m *VM) HoldForTest() <-chan struct{} {
	return m.sched.Hold()
}

// ReleaseForTest undoes one HoldForTest, which lets the program run again. It
// panics if there is no hold, and if it would drop the last one while a
// DebugEval is running (fiber.Scheduler.Release).
func (m *VM) ReleaseForTest() {
	m.sched.Release()
}

// PendingErrForTest returns the error that is waiting to be surfaced by the
// coroutine: the one an injection (SignalError) delivered to it and its
// interpreter has not raised yet. It is nil when there is none, which is what the
// coroutines of a program that survived an evaluation must say. It is valid only
// while the world is stopped.
func (c DebugCoroutine) PendingErrForTest() error {
	if c.co == nil {
		return nil
	}
	return c.co.pendingErr
}

// SetErrLoggerForTest replaces the function the VM logs the errors of coroutines
// with, which is what the CLI prints to stderr. A test uses it to see what the VM
// logs: an evaluation that fails must log nothing. It must be called before Run.
func (m *VM) SetErrLoggerForTest(logger func(err error)) {
	m.errLogger = logger
}
