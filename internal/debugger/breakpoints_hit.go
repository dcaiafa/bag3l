package debugger

import "slices"

// This file is what the engine does with the breakpoints a hit finds at a site.
// The hook that the interpreter calls, OnBreak, is in engine_hooks.go, and its
// comment is the reference for the rules of a hit; the part that depends on the
// table and not on the stop protocol is here.

// recordHits counts a hit for each of the enabled breakpoints that are bound to
// the site the program has reached, and returns what the stop reports: its reason,
// and the ids of the breakpoints, in ascending order.
//
// The reason is that of the kind of the breakpoints. When several kinds are bound to
// the site the first of these wins: a source breakpoint, a function breakpoint, an
// instruction breakpoint. A source breakpoint is what the user sees in the program,
// and its reason is the generic one that every client shows; the instruction
// breakpoint is the lowest level of the three, and a function breakpoint is a way of
// naming a place that a source breakpoint also names. The ids carry the rest: the
// stop lists every breakpoint it counted, whatever its kind.
//
// It allocates the ids, and so it is for the path that stops.
func recordHits(bps []*breakpoint) (reason StopReason, ids []BreakpointID) {
	ids = make([]BreakpointID, len(bps))
	best := -1
	for i, b := range bps {
		b.RecordHit()
		ids[i] = b.ID()

		kind := b.Kind()
		if best < 0 || kind.precedence() < best {
			best = kind.precedence()
			reason = kind.stopReason()
		}
	}
	slices.Sort(ids)
	return reason, ids
}
