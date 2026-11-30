package debugger

// NativeCallsForTest returns the number of times the VM has called OnNativeCall. A
// program that runs while no enabled breakpoint is bound to a native function must not
// add to it: the VM's native call hook is off then. It is for the tests, in other
// packages, and not part of the engine's API for other users.
func (e *Engine) NativeCallsForTest() int64 {
	return e.bps.NativeCalls()
}
