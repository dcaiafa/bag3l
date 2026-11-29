package debugger

// TrapForTest reports whether the engine has the VM's debug trap set: what it last asked
// of VM.SetDebugTrap, which every write of the bit goes through (setTrapLocked). The trap
// is set exactly while a step is in progress, a request waits for the world to stop, the
// entry stop is pending, or an enabled watchpoint exists, and clear otherwise. It is for
// the tests, in other packages, and not part of the engine's API for other users.
func (e *Engine) TrapForTest() bool {
	return e.trapOn.Load()
}

// WatchComparisonsForTest returns the number of times the engine has compared the
// watchpoints with their locations. It is far less than the number of instructions the
// program runs with a watchpoint enabled (TrapsForTest): the comparison is made only
// after an instruction that stores or calls, and at the moments where it cannot be told
// what ran. It is for the tests, in other packages, and not part of the engine's API for
// other users.
func (e *Engine) WatchComparisonsForTest() int64 {
	return e.compares.Load()
}
