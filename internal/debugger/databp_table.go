package debugger

import (
	"slices"
	"sync/atomic"
)

// This file is the part of the breakpoint table that is particular to the data
// breakpoints (docs/debugger.md, section 9.5). A watchpoint is a breakpoint of the table
// like the others: it has an id from the same sequence, an enabled flag and a hit
// count, and the table's operations (Replace, Add, Delete, Clear, SetEnabled, Seal)
// treat it as they do the others. What it has of its own is the registry of the enabled
// ones, which the hook that runs before every instruction reads, and the rules of when a
// watchpoint is in it.
//
// # The registry
//
// A watchpoint is registered if and only if it is enabled and verified (it has a
// location that was read, and a value to compare with), and the program can still run
// (see Seal). Binding, which every operation that enables a breakpoint does, registers
// it, and unbinding, which every operation that disables or deletes one does, forgets
// it. So the debug trap is wanted for the watchpoints exactly while the registry is not
// empty (Engine.syncTrapLocked), whichever operation changed it.
//
// The registry is an immutable snapshot that an atomic pointer holds: the hook loads it,
// with no lock, at every instruction, and goes through the watchpoints in it, and an
// operation that changes the table makes a new snapshot and stores it. A hook that has
// loaded one goes on with it whatever the next safepoint does, as OnBreak does with the
// breakpoints of a site.
//
// What the hook changes in a watchpoint, the value it last saw, is not guarded by a lock:
// it is touched only by the hooks, which the VM runs one at a time, and by functions that
// run while the world is stopped, which the stop protocol orders with them (engine.go).

// watchpoint is what a data breakpoint has besides what every breakpoint has: the
// location it watches and the value it last saw there.
type watchpoint struct {
	// Target is the location, and never changes.
	Target WatchTarget

	// Last is what the location held when it was last looked at. The hook sets it, and
	// the functions that run in a stop set it when the debugger may have changed the
	// location, or when the watchpoint is enabled.
	Last seenValue
}

// watchSet is a snapshot of the registry: the enabled watchpoints, in the order of their
// ids. It is never changed after it is stored.
type watchSet struct {
	List []*breakpoint
}

// watchSites is the registry of the enabled watchpoints. Create it as a zero value. It
// is a part of the breakpoint table, which changes it only with its lock held for
// writing, and only while the world is stopped, as everything that changes the table.
type watchSites struct {
	set atomic.Pointer[watchSet]
}

// Load returns the snapshot, or nil when there are no enabled watchpoints. It takes no
// lock.
func (w *watchSites) Load() *watchSet {
	return w.set.Load()
}

// Bind registers b, which is enabled, and is not registered twice.
func (w *watchSites) Bind(b *breakpoint) {
	var list []*breakpoint
	cur := w.set.Load()
	if cur != nil {
		list = cur.List
	}
	if slices.Contains(list, b) {
		return
	}
	w.set.Store(&watchSet{List: withBreakpoint(list, b)})
}

// Unbind forgets b, if it is registered.
func (w *watchSites) Unbind(b *breakpoint) {
	cur := w.set.Load()
	if cur == nil || !slices.Contains(cur.List, b) {
		return
	}
	list := withoutBreakpoint(cur.List, b)
	if len(list) == 0 {
		w.set.Store(nil)
		return
	}
	w.set.Store(&watchSet{List: list})
}

// Clear forgets every watchpoint.
func (w *watchSites) Clear() {
	w.set.Store(nil)
}

// Watchpoint returns what the data breakpoint watches, and nil for a breakpoint of
// another kind or one that has no location (it is not verified).
func (b *breakpoint) Watchpoint() *watchpoint {
	if b.spec.Kind != BreakpointData || !b.spec.Verified {
		return nil
	}
	return b.spec.wp
}

// bindWatchLocked registers b with the watchpoints, if it is a verified data breakpoint.
// After the program has exited nothing is registered: the breakpoint is only recorded,
// as it is for the patched sites. t.mu must be held for writing.
func (t *breakpointTable) bindWatchLocked(b *breakpoint) {
	if t.sealed || b.Watchpoint() == nil {
		return
	}
	t.watches.Bind(b)
}

// unbindWatchLocked is the reverse of bindWatchLocked. t.mu must be held for writing.
func (t *breakpointTable) unbindWatchLocked(b *breakpoint) {
	if b.spec.Kind != BreakpointData {
		return
	}
	t.watches.Unbind(b)
}

// WatchSet returns the snapshot of the enabled watchpoints, which OnTrap reads at every
// instruction, and nil if there are none. It takes no lock.
func (t *breakpointTable) WatchSet() *watchSet {
	return t.watches.Load()
}

// WatchesActive reports whether any watchpoint is enabled: whether the debug trap is
// wanted for them. It takes no lock.
func (t *breakpointTable) WatchesActive() bool {
	return t.watches.Load() != nil
}

// WatchByID returns the verified data breakpoint with the id, enabled or not, and nil
// if there is none.
func (t *breakpointTable) WatchByID(id BreakpointID) *breakpoint {
	t.mu.RLock()
	defer t.mu.RUnlock()
	b := t.byID[id]
	if b == nil || b.Watchpoint() == nil {
		return nil
	}
	return b
}

// RemoveWatches deletes the given data breakpoints, which the engine does by itself
// when what they watch is gone, and returns them as they were, with their hit counts.
// One that is not in the table any more is left out. It may be called from a hook: a
// watchpoint has no instruction patched, so nothing here needs the world to be stopped.
func (t *breakpointTable) RemoveWatches(bps []*breakpoint) []Breakpoint {
	t.mu.Lock()
	defer t.mu.Unlock()
	removed := make([]Breakpoint, 0, len(bps))
	for _, b := range bps {
		if t.byID[b.ID()] != b {
			continue
		}
		removed = append(removed, b.Snapshot())
		t.removeLocked(b)
	}
	return removed
}
