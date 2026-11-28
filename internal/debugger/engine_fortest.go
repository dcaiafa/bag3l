package debugger

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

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

// PatchedSitesForTest returns the number of sites in the table of patched
// instructions.
func (e *Engine) PatchedSitesForTest() int {
	e.patchMu.RLock()
	defer e.patchMu.RUnlock()
	return len(e.patched)
}

// PatchForTest puts an OpBreak at ip of fn, at a safepoint, and records the
// instruction it replaced in the table that OnBreak reads, until the breakpoint
// tasks do that. It returns an error if the site is patched already.
func (e *Engine) PatchForTest(fn *vm.Fn, ip int) error {
	var patchErr error
	err := e.AtSafepoint(func() {
		site := patchSite{fn: fn, ip: ip}

		e.patchMu.Lock()
		defer e.patchMu.Unlock()
		_, patched := e.patched[site]
		if patched {
			patchErr = fmt.Errorf("debugger: ip %d is already patched", ip)
			return
		}
		if e.patched == nil {
			e.patched = make(map[patchSite]vm.Instr)
		}
		e.patched[site] = fn.PatchBreak(ip)
	})
	if err != nil {
		return err
	}
	return patchErr
}

// UnpatchForTest undoes PatchForTest.
func (e *Engine) UnpatchForTest(fn *vm.Fn, ip int) error {
	var patchErr error
	err := e.AtSafepoint(func() {
		site := patchSite{fn: fn, ip: ip}

		e.patchMu.Lock()
		defer e.patchMu.Unlock()
		orig, patched := e.patched[site]
		if !patched {
			patchErr = fmt.Errorf("debugger: ip %d is not patched", ip)
			return
		}
		fn.RestoreInstr(ip, orig)
		delete(e.patched, site)
	})
	if err != nil {
		return err
	}
	return patchErr
}
