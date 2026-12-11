package debugger

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is what the engine does for the watchpoints while the program runs
// (specs/debugger.md, section 9.5; data_bp.go has the rules): the part of OnTrap that
// finds out whether the instruction that just ran changed a watched location, the stop
// that follows, and the end of a watchpoint whose frame is gone.
//
// # Cost
//
// While at least one watchpoint is enabled the VM calls OnTrap before every instruction.
// For the instructions that cannot have changed anything the call costs a handful of
// loads: the registry is read with no lock, the coroutine, the function and the ip are
// asked of the VM, and the instruction about to run is looked at to know whether the
// next call has something to compare (changesState). The engine's lock is not taken
// unless something other than the watchpoints wants the trap (trapOther), or a change
// was found. The comparison itself reads each watched location and compares it with the
// value it last saw, and costs as much as there are watchpoints.
//
// # What runs where
//
// watchTrap runs on the fiber of the running coroutine, in OnTrap, before the engine takes
// its lock: it reads the registry, the VM and the watchpoints, and changes the value that
// each watchpoint last saw and the tracker. It takes the lock only to end a watchpoint
// whose frame is gone, which is rare. Everything else (the stop, the counting of the hits)
// is done by OnTrap with the lock held.

// watchTracker is what the hooks remember from one instruction to the next, to know
// when to compare: the coroutine that ran the last instruction, its depth, whether the
// instruction that is about to run, which they looked at, may change what is watched, and
// whether the next look has to compare whatever it is. It is touched only by hooks and by
// functions that run while the world is stopped, which the stop protocol orders.
type watchTracker struct {
	// CoID and Depth are those of the coroutine at the last trap, and Check says that the
	// instruction it was about to execute stores or calls (changesState).
	CoID  uint32
	Depth int
	Check bool

	// Force makes the next comparison happen: a stop has ended, so the instruction that
	// runs next did so with no trap before it (it may have been the one a breakpoint
	// replaced), or the debugger may have changed the program.
	Force bool
}

// trapSite is where OnTrap is: the coroutine that is about to run an instruction, and
// the instruction.
type trapSite struct {
	co    vm.DebugCoroutine
	coID  uint32
	fn    *vm.Fn
	ip    int
	depth int
}

// dataChange is a watchpoint whose location changed, and the values before and after.
type dataChange struct {
	bp       *breakpoint
	old, new seenValue
}

// dataHit is what a comparison found: the changes, by id.
type dataHit struct {
	changes []dataChange
}

// changesState reports whether an instruction can change what a watchpoint watches, so
// that the next instruction boundary has to compare: a store to a variable or an element
// (spec 9.5), a call, which runs a function that may do anything, and the instructions
// that run an iterator, which is code. The others read, compute and move values on the
// operand stack, and cannot.
func changesState(op vm.OpCode) bool {
	switch op {
	case vm.OpCall,
		vm.OpStoreLocal, vm.OpStoreLocalDeref, vm.OpStoreArg, vm.OpStoreArgDeref,
		vm.OpStoreGlobal, vm.OpStoreCapture, vm.OpStoreIndex,
		vm.OpInitLocal, vm.OpInitGlobal,
		vm.OpMakeIter, vm.OpArrayExpandElemNoPop:
		return true
	}
	return false
}

// watchTrap is the part of OnTrap that is for the watchpoints. It runs before the
// instruction at the running coroutine's ip executes, and finds the changes that the
// one before it made: it returns them, or nil. It changes the value that each changed
// watchpoint last saw, so a change is found once. It counts nothing, and stops nothing:
// the caller decides whether the change is reported (OnTrap).
//
// It compares when the instruction that ran may have changed something, which it knows
// from the one it looked at in the last call, and when it cannot tell what ran:
//
//   - the coroutine is another than the last one's: that one went to sleep inside a native
//     function, or started this one, and what the function did before it did so is not
//     attributed to an instruction;
//   - a frame returned (the depth is less): a native function that called back into the
//     program goes on after the callback and may change things before it returns;
//   - a function starts (the ip is 0): so does a callback that a native function calls
//     again, which is how a frame of the same function at the same depth is a new frame;
//   - a stop has ended (Force).
//
// It does nothing when there is no watchpoint, while a debugger evaluation runs, which
// the VM does not call OnTrap for either, and while the program is being terminated,
// which is not a program that changes anything the user wants to hear of.
func (e *Engine) watchTrap(m *vm.VM) *dataHit {
	set := e.bps.WatchSet()
	if set == nil || e.terminating.Load() || m.DebugEvaluating() {
		return nil
	}
	co, ok := m.DebugCurrentCoroutine()
	fn, ip := m.DebugCurrent()
	if !ok || fn == nil {
		return nil
	}
	site := trapSite{co: co, coID: co.ID(), fn: fn, ip: ip, depth: co.NumFrames()}

	tr := &e.tracker
	compare := tr.Force || tr.Check || site.coID != tr.CoID || site.depth < tr.Depth || ip == 0
	tr.CoID, tr.Depth, tr.Check, tr.Force = site.coID, site.depth, changesState(e.opAt(fn, ip)), false
	if !compare {
		return nil
	}
	return e.compareWatches(set, &site)
}

// compareWatches looks at every watchpoint of the snapshot and returns the ones whose
// location changed, with the values before and after. A watchpoint whose frame is gone is
// removed.
func (e *Engine) compareWatches(set *watchSet, site *trapSite) *dataHit {
	e.compares.Add(1)

	var hit *dataHit
	var gone []*breakpoint
	for _, b := range set.List {
		w := b.Watchpoint()
		now, look := w.LookAt(site)
		switch look {
		case lookGone:
			gone = append(gone, b)
		case lookSeen:
			old := w.Last
			w.Last = now
			if sameSeen(old, now) {
				continue
			}
			if hit == nil {
				hit = &dataHit{}
			}
			hit.changes = append(hit.changes, dataChange{bp: b, old: old, new: now})
		}
	}
	if len(gone) > 0 {
		e.mu.Lock()
		e.removeWatchesLocked(gone, reasonFrameExited)
		e.mu.Unlock()
	}
	return hit
}

// lookResult says what a look at a watchpoint found.
type lookResult int

const (
	// lookSkip: the location cannot have changed, or cannot be read: there is nothing
	// to compare.
	lookSkip lookResult = iota

	// lookSeen: the location was read.
	lookSeen

	// lookGone: the location is in a frame that has exited.
	lookGone
)

const (
	// reasonFrameExited is what a watchpoint says when it is removed because the frame of
	// the variable it watched exited, and reasonCoroutineEnded when its coroutine ended.
	// reasonFrameUnknown is for a disabled one that is enabled after the program has run:
	// its frame may have exited, and cannot be told from a later call of the function.
	reasonFrameExited    = "the frame of the variable has exited"
	reasonCoroutineEnded = "the coroutine of the variable has ended"
	reasonFrameUnknown   = "the program has run since the watchpoint was disabled, and its frame cannot be recognized"
)

// LookAt reads the location of the watchpoint at an instruction boundary.
//
// A location that is not in a frame is read as it is. A variable in a frame can only
// change while its coroutine runs it, in the frame's own instructions: when the coroutine
// is in a frame that was called from it (a greater depth) it cannot, since no other
// function reaches a variable that no closure captured, and when it is at a lesser depth
// the frame is gone. At its depth the frame is the one if the function is the same, the
// function is not at its first instruction (a function that starts there is a new
// frame), and the generator and the base of its slots are the same.
func (w *watchpoint) LookAt(site *trapSite) (seenValue, lookResult) {
	l := &w.Target.loc
	if l.Kind != locFrame {
		v, err := l.ReadShared()
		if err != nil {
			return seenValue{}, lookSkip
		}
		return v, lookSeen
	}

	switch {
	case site.coID != l.Co || site.depth > l.Depth:
		return seenValue{}, lookSkip
	case site.depth < l.Depth || site.ip == 0 || site.fn != l.Fn:
		return seenValue{}, lookGone
	}

	df, err := site.co.Frame(0)
	if err != nil {
		return seenValue{}, lookSkip
	}
	info, err := df.Info()
	if err != nil {
		return seenValue{}, lookSkip
	}
	if info.Iter != l.Iter || info.BP != l.BP {
		return seenValue{}, lookGone
	}
	v, err := df.Var(l.Origin)
	if err != nil {
		return seenValue{}, lookSkip
	}
	return seenValue{V: v, Present: true}, lookSeen
}

// recordDataHits counts a hit for each watchpoint that changed, and returns what the
// stop reports: their ids, in ascending order, and the changes with the values as
// summaries. e.mu must be held, as for recordHits, and it allocates, so it is for the
// path that stops.
func (e *Engine) recordDataHits(hit *dataHit) (ids []BreakpointID, data []DataChange) {
	ids = make([]BreakpointID, len(hit.changes))
	data = make([]DataChange, len(hit.changes))
	for i, c := range hit.changes {
		c.bp.RecordHit()
		ids[i] = c.bp.ID()
		data[i] = DataChange{
			ID:          c.bp.ID(),
			Description: c.bp.Watchpoint().Target.desc,
			Old:         e.dataValueOf(c.old),
			New:         e.dataValueOf(c.new),
		}
	}
	return ids, data
}

// dataValueOf describes a value that a location had, as a client shows it.
func (e *Engine) dataValueOf(v seenValue) DataValue {
	if !v.Present {
		return DataValue{Absent: true}
	}
	return DataValue{Value: e.values.Summary(v.V, ValueFormat{}), Type: TypeName(v.V)}
}

// stopAtData stops the world at the instruction boundary where OnTrap found a change,
// with the reason StopDataBreakpoint, after the instruction that made it. It is called
// with e.mu held, which it releases, and returns when the stop has ended.
func (e *Engine) stopAtData(m *vm.VM, hit *dataHit) {
	ids, data := e.recordDataHits(hit)
	e.stopHere(m, stopRequest{
		reason:  StopDataBreakpoint,
		visible: true,
		trap:    true,
		hits:    ids,
		data:    data,
	})
}

// removeWatchesLocked removes watchpoints that the engine has to end by itself, tells the
// client with a WatchpointRemoved event each, and sets the debug trap to what is needed
// now, which is none of it if the last watchpoint went. e.mu must be held.
func (e *Engine) removeWatchesLocked(bps []*breakpoint, reason string) {
	removed := e.bps.RemoveWatches(bps)
	for i := range removed {
		e.emitLocked(eventRec{
			kind:    evWatchpointRemoved,
			removed: &WatchpointRemoved{Breakpoint: removed[i], Reason: reason},
		})
	}
	e.syncTrapLocked()
}

// removeCoroutineWatchesLocked removes the enabled watchpoints that watch a variable in
// a frame of the coroutine, which has ended: its frames are gone. A disabled watchpoint
// is not looked at, and is found out when it is enabled. e.mu must be held.
func (e *Engine) removeCoroutineWatchesLocked(id uint32) {
	set := e.bps.WatchSet()
	if set == nil {
		return
	}
	var bps []*breakpoint
	for _, b := range set.List {
		loc := &b.Watchpoint().Target.loc
		if loc.Kind == locFrame && loc.Co == id {
			bps = append(bps, b)
		}
	}
	if len(bps) > 0 {
		e.removeWatchesLocked(bps, reasonCoroutineEnded)
	}
}

// noteDebuggerWrite says that the debugger may have written to the program, in a function
// that runs in the stop: an evaluation, whose side effects are real, or the assignment of
// a variable. What it changed is not a change that the program made, so when the stop ends
// the engine takes what each watchpoint finds as what it last saw (watchStopEndedLocked).
func (e *Engine) noteDebuggerWrite() {
	e.watchDirty.Store(true)
}

// watchStopEndedLocked is what the end of a stop does for the watchpoints, before the
// program runs again: it counts the stop, which is what makes a target in a frame stale, and
// a watchpoint in a frame that was disabled in it unknown (breakpoint.FrameUnknown),
// makes the first look after it compare, and, if the debugger may have written to the
// program, reads every enabled watchpoint again, so that what the debugger changed is not
// found as a change of the program after the stop. A watchpoint that cannot be read is left
// as it is: its frame has gone, and it is found out where the frame's coroutine runs. e.mu
// must be held, with the world still stopped.
func (e *Engine) watchStopEndedLocked() {
	e.watchEpoch++
	e.tracker.Force = true

	if !e.watchDirty.Swap(false) {
		return
	}
	set := e.bps.WatchSet()
	if set == nil {
		return
	}
	for _, b := range set.List {
		w := b.Watchpoint()
		v, err := e.readLoc(&w.Target.loc)
		if err == nil {
			w.Last = v
		}
	}
}
