package debugger

import (
	"slices"
	"sync/atomic"
)

// This file is the part of the breakpoint table that is particular to the data
// breakpoints (specs/debugger.md, section 9.5). A watchpoint is a breakpoint of the table
// like the others: it has an id from the same sequence, an enabled flag and a hit
// count, and the table's operations (Replace, Add, Delete, Clear, SetEnabled, Seal)
// treat it as they do the others. What it has of its own is the registry of the enabled
// ones, which the hook that runs before every instruction reads, and the rules of when a
// watchpoint is in it. A replacement also differs for it in one way: a watchpoint that it
// keeps can take the binding of the request that matched it, when its own cannot be
// followed and the request's can (rebindWatchLocked), because what a data breakpoint binds
// to depends on the stop it was asked for in.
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
	// Target is the location. Only a replacement changes it, which gives a watchpoint that
	// could not be followed the target of a request for the same location that can be
	// (breakpointTable.Replace).
	Target WatchTarget

	// Last is what the location held when it was last looked at. The hook sets it, and
	// the functions that run in a stop set it when the debugger may have changed the
	// location, or when the watchpoint is enabled.
	Last seenValue

	// Epoch is the stop (Engine.watchEpoch) in which a watchpoint on a variable in a frame was
	// last known to be on the right frame: the stop that made it or, once it is disabled, the
	// stop that disabled it. An enabled watchpoint does not need it, since the hook sees its
	// frame exit. A disabled one is not looked at, and once the program has run its frame
	// cannot be told from a later call of the same function at the same depth (the VM gives a
	// frame no id), so it can be enabled again only in that stop (FrameUnknown). Only
	// functions that run in a stop write it.
	Epoch uint64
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

// FrameUnknown reports whether b is a disabled watchpoint on a variable in a frame that
// cannot be told from another any more, when the stop in progress is the one numbered
// epoch: it was disabled in an earlier stop, so the program has run since. Its frame may
// have exited, and a later call of the same function at the same depth has the same
// coroutine, depth, function, generator and slots, so what the location names now may be
// another variable than the one it named. Nothing else is in doubt: an enabled watchpoint is
// followed by the hook, and a location that is not in a frame does not depend on one.
func (b *breakpoint) FrameUnknown(epoch uint64) bool {
	w := b.Watchpoint()
	return w != nil && !b.enabled && w.Target.loc.Kind == locFrame && w.Epoch != epoch
}

// TakesBinding reports whether b, a data breakpoint that a replacement matched with the
// request spec for the same location, is to be given the binding of the request, and not
// keep its own. It is when the request was verified, which says that its location was read
// in the stop the replacement is made in, and what b has is worth less: b is not verified
// (it was asked for with a target of a stop that was over, or its location could not be
// read), or it is disabled and its frame cannot be recognized any more (FrameUnknown). Any
// other binding is kept. So are the bindings of the other kinds, always: what they were
// asked for gives the same answer whenever it is asked, since the program does not change,
// and the request has nothing better.
func (b *breakpoint) TakesBinding(spec *bpSpec) bool {
	if spec.Kind != BreakpointData || !spec.Verified {
		return false
	}
	return !b.spec.Verified || b.FrameUnknown(spec.wp.Epoch)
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

// rebindWatchLocked is what a replacement does for a breakpoint that it matched with a
// request, when the request has the better binding (TakesBinding): the breakpoint takes the
// request's, with the location it read and the value it saw there, and keeps its id, its
// enabled flag and its hit count, which are not in the binding. If it is enabled it is
// registered now, which it was not while it was not verified. A disabled one stays
// disabled, and, in a frame, is a disabled one of the stop that the request was made in. The
// breakpoint is not in the registry when this changes it, since neither of the cases that
// call for it is. t.mu must be held for writing.
func (t *breakpointTable) rebindWatchLocked(b *breakpoint, spec *bpSpec) {
	if !b.TakesBinding(spec) {
		return
	}
	b.spec = *spec
	if b.Enabled() {
		t.bindLocked(b)
	}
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
