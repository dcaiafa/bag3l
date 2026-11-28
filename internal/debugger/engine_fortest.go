package debugger

// This file holds what exists only so that tests, in other packages, can observe
// and drive the engine without reaching into unexported fields. They are not part
// of the engine's API for other users.

// TrapsForTest returns the number of times the VM has called OnTrap. A program
// that runs freely must not add to it: the debug trap is clear then.
func (e *Engine) TrapsForTest() int64 {
	return e.traps.Load()
}

// SkipsConsumedForTest returns the number of skip-once marks that OnBreak has
// consumed: the breaks that followed a stop in OnTrap at the same ip.
func (e *Engine) SkipsConsumedForTest() int64 {
	return e.skipsConsumed.Load()
}

// PatchedSitesForTest returns the number of sites that hold an OpBreak: the
// instructions that at least one enabled breakpoint is bound to.
func (e *Engine) PatchedSitesForTest() int {
	return e.bps.NumPatched()
}
