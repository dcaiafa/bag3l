package debugger

import (
	"fmt"
)

// This file is the operations that make watchpoints (docs/debugger.md, section 9.5):
// the Set and Add that take a WatchTarget, the way the other kinds have theirs, and what
// enabling one does. Deleting, listing and clearing are the table's own operations, in
// breakpoints.go, and work on a watchpoint like on any breakpoint.
//
// A watchpoint is made in a safepoint, because it has to read its location to have the
// value to compare with, and a location in a frame is read through the frame: the
// request, its target, is made earlier and outside the stop that the safepoint is.

// SetDataBreakpoints makes targets the data breakpoints, and returns one Breakpoint for
// each, in order. It replaces what there was, whichever way it was made, with the rules
// of spec 9 for a replacement: a target that a watchpoint watches already, which is the same
// location, keeps its id, its enabled flag, its hit count and the value it last saw; the
// rest are new, with new ids; and a watchpoint that no target names is deleted. It is
// setDataBreakpoints.
//
// A target that cannot be watched any more is still a breakpoint, not verified, with a
// message that says why, as for the other kinds: a target that is a variable of a frame
// whose frame exited, or whose stop the program has run since (a frame is told from a
// later one that has the same function only while the program does not run), and the zero
// target. An error is for the state of the engine only: ErrReentrant, or a *PanicError.
//
// The watchpoints take effect when the call returns, and the program is slowed down while
// at least one is enabled (the debug trap, in databp.go). A target that was found while
// the program was stopped can be used after it has run, if it is not in a frame.
func (e *Engine) SetDataBreakpoints(targets []WatchTarget) ([]Breakpoint, error) {
	var result []Breakpoint
	err := e.AtSafepoint(func() {
		epoch := e.currentWatchEpoch()
		specs := make([]bpSpec, len(targets))
		for i, t := range targets {
			specs[i] = e.dataSpec(t, epoch)
		}
		result = e.bps.Replace(BreakpointData, "", specs)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// AddDataBreakpoint adds one data breakpoint, always a new one, even where one watches
// the same location, and returns it. It does not touch the others. See SetDataBreakpoints.
func (e *Engine) AddDataBreakpoint(target WatchTarget) (Breakpoint, error) {
	var added Breakpoint
	err := e.AtSafepoint(func() {
		spec := e.dataSpec(target, e.currentWatchEpoch())
		added = e.bps.Add(spec)
	})
	if err != nil {
		return Breakpoint{}, err
	}
	return added, nil
}

// currentWatchEpoch returns the number of the stops that have ended, which a target in a
// frame carries from the stop it was found in.
func (e *Engine) currentWatchEpoch() uint64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.watchEpoch
}

// dataSpec makes the breakpoint of a target, in a safepoint: it reads the location, which
// is the value that the watchpoint compares with from now on. A target that cannot be read
// is a spec that is not verified, with the reason as its message.
func (e *Engine) dataSpec(t WatchTarget, epoch uint64) bpSpec {
	var spec bpSpec
	spec.Kind = BreakpointData
	spec.wp = &watchpoint{Target: t}
	if t.IsZero() {
		spec.Message = "there is no location to watch"
		return spec
	}
	spec.Watch = t.info()

	if t.loc.Kind == locFrame && t.epoch != epoch {
		spec.Message = "the program has run since the variable was looked up, and its frame cannot be recognized"
		return spec
	}
	last, err := e.readLoc(&t.loc)
	if err != nil {
		spec.Message = err.Error()
		return spec
	}
	spec.wp.Last = last
	spec.Verified = true
	return spec
}

// setEnabledInSafepoint is what SetBreakpointEnabled does in its safepoint. For a
// watchpoint that is being enabled it first reads the location afresh: the value it last
// saw is from before it was disabled, and what changed meanwhile is not a change to report.
// If the location is gone, which is a frame that exited while the watchpoint was disabled
// and not looked at, the watchpoint is removed, with the event of any other that goes, and
// the error matches ErrNoSuchBreakpoint, as for an id that is not a breakpoint.
func (e *Engine) setEnabledInSafepoint(id BreakpointID, enabled bool) error {
	if enabled {
		b := e.bps.WatchByID(id)
		if b != nil && !b.Enabled() {
			w := b.Watchpoint()
			last, err := e.readLoc(&w.Target.loc)
			if err != nil {
				e.mu.Lock()
				e.removeWatchesLocked([]*breakpoint{b}, err.Error())
				e.mu.Unlock()
				return fmt.Errorf("%w: %d (%v)", ErrNoSuchBreakpoint, id, err)
			}
			w.Last = last
		}
	}
	return e.bps.SetEnabled(id, enabled)
}
