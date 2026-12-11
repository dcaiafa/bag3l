package dapserver

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is the data breakpoints over DAP (specs/debugger.md sections 9.5 and 13.3):
// dataBreakpointInfo, which finds a location that can be watched, setDataBreakpoints, which
// replaces the watchpoints, what the stopped event says of a stop at one, and the breakpoint
// event that tells a client that the engine removed one.
//
// # dataBreakpointInfo
//
// The location is a child of a variables reference (a variable of a scope, an element of a
// list, an entry of a map: Engine.WatchTargetOfChild) when the request has one, and
// otherwise the lvalue that name is, in the scope of frameId (Engine.WatchTargetOfExpr),
// which runs the user's code for the container and the index of an element, like an
// evaluation, and is registered like one (DoNotHoldEvents). A location that cannot be
// watched is no error: the response has a null dataId and a description that says why
// (a function, an import, an expression that is not a variable, a local of a generator that
// is suspended). So has a name that the container has no child of. What is wrong with the
// request is an error response, as for evaluate: the program is not stopped, the reference
// is stale, the text does not compile or raised an error.
//
// A location that can be watched has a dataId, an opaque string, and the access type
// write: the debugger watches changes of the value (spec 9.5), and no other access. The
// description names the location and says where it is ("n (local of main)").
//
// # The table of dataIds
//
// The engine gives a WatchTarget, a value that stands for the location, and DAP wants a
// string: the group keeps a table from the strings it handed out to the targets (dataTable).
// A string is made of a prefix that is random for each run of the debuggee and a number, so
// that the one of another run is never taken for one of this: a client that asks for the
// breakpoints it had before a restart gets "unknown", and not the location of another
// variable that has the same number now.
//
// The table is bounded, since the client decides how many it asks for and a target can keep a
// list or a map alive. It holds the targets of the data breakpoints that the last
// setDataBreakpoints named, however many that was (a request names at most
// maxBreakpointsPerRequest), because the client sends them again whenever it changes the set,
// and a replacement that lacked one would delete the watchpoint; and, of the rest, the
// last maxLooseDataIDs that dataBreakpointInfo gave, the oldest forgotten first. A dataId
// that is not in the table is answered by setDataBreakpoints as a breakpoint that is not
// verified, with a message, and the watchpoint that the client asked for is not made.
// The table goes with the breakpoints when a client detaches (onDetach). A client that is
// lost leaves it as it is, with the watchpoints, which the next client takes over.
//
// # setDataBreakpoints
//
// It replaces the data breakpoints, as the engine's SetDataBreakpoints does and in the
// same way as the other requests: it works in every state of the program, the response has
// an entry for each of the request, in order, and a watchpoint that is asked for again keeps
// its id, its hit count and the value it last saw. What the engine cannot bind, because the
// program has run since the location of a variable of a frame was found (a frame cannot
// be recognized later), is listed not verified, with its message. What the debugger does
// not do is not set, and is listed the same way: a condition, a hit condition, an access
// type other than write, and a dataId that the table does not have. A request names at most
// maxBreakpointsPerRequest of them.
//
// # What a stop at a data breakpoint tells
//
// The stopped event has the reason "data breakpoint", the thread that made the change and
// the ids of the data breakpoints that changed (hitBreakpointIds), as every stop at
// breakpoints has them. Its description says what changed ("n changed", and how many
// more if several did), and its text has a line for each change, "n: 0 → 4", at most
// maxTextChanges of them. This is for a client that shows no more than the text. The old
// and the new value of each change, as the debuggee renders them, are in bag3l/status
// while the program is stopped there (dapwire.StatusBody.DataChanges), which is what the
// built-in client reads.
//
// # The breakpoint event
//
// A watchpoint that the engine removes, because the frame of its variable has exited or its
// coroutine has ended, is told with a breakpoint event of reason "removed" whose
// breakpoint has the id of the watchpoint and, as its message, why. A watchpoint that the
// client deletes, or replaces, is not: the client knows.

// maxLooseDataIDs is how many dataIds that no data breakpoint uses the table remembers: the
// last that dataBreakpointInfo gave. The ones that the watchpoints use are not counted.
const maxLooseDataIDs = 1000

// maxStatusDataChanges is how many of the changes of a stop bag3l/status tells, and
// maxTextChanges how many the text of the stopped event has a line for. A stop can be for
// every one of the watchpoints (a request sets at most maxBreakpointsPerRequest).
const (
	maxStatusDataChanges = 1000
	maxTextChanges       = 20
)

// maxDataRunes is how long the name of a location is in what the debuggee tells: it is the
// text that the user wrote, up to the size of an expression, and every change of a stop
// has it.
const maxDataRunes = 256

const (
	// unknownDataIDMessage is what the response to setDataBreakpoints says of a dataId that
	// the table does not have.
	unknownDataIDMessage = "the debuggee does not know this data id: it is from another run of the program, or has been forgotten"

	// writeOnlyMessage is what it says of an access type that is not write.
	writeOnlyMessage = "only write access is supported: a data breakpoint stops when the value changes"
)

// writeAccess is the access type of a data breakpoint of the debugger: a change of the
// value (spec 9.5).
const writeAccess dap.DataBreakpointAccessType = "write"

// dataTable is the table of the dataIds of a debuggee (see the top of the file). It is safe
// for concurrent use. Create it with newDataTable.
type dataTable struct {
	prefix string

	mu      sync.Mutex
	last    uint64
	entries map[string]*dataEntry
	loose   int // The entries that are not pinned.
}

// dataEntry is a dataId that was given.
type dataEntry struct {
	Target debugger.WatchTarget
	Seq    uint64 // The order in which the ids were given.
	Pinned bool   // The last setDataBreakpoints named it.
}

func newDataTable() *dataTable {
	return &dataTable{
		prefix:  fmt.Sprintf("d%08x", rand.Uint32()),
		entries: make(map[string]*dataEntry),
	}
}

// Add gives the target a dataId, which is new, and forgets the oldest dataId that no data
// breakpoint uses if the table has too many of them.
func (t *dataTable) Add(target debugger.WatchTarget) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last++
	id := t.prefix + "." + strconv.FormatUint(t.last, 10)
	t.entries[id] = &dataEntry{Target: target, Seq: t.last}
	t.loose++
	t.evictLocked()
	return id
}

// Lookup returns the target of a dataId, and false if the table does not have it.
func (t *dataTable) Lookup(id string) (debugger.WatchTarget, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.entries[id]
	if !ok {
		return debugger.WatchTarget{}, false
	}
	return e.Target, true
}

// Pin makes the dataIds the ones that the data breakpoints use: they are not forgotten for
// being old, and the ones that were pinned before and are not any more are. An id that the
// table does not have is left out.
func (t *dataTable) Pin(ids []string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, e := range t.entries {
		e.Pinned = false
	}
	for _, id := range ids {
		e, ok := t.entries[id]
		if ok {
			e.Pinned = true
		}
	}
	t.loose = 0
	for _, e := range t.entries {
		if !e.Pinned {
			t.loose++
		}
	}
	t.evictLocked()
}

// Clear forgets every dataId: the data breakpoints are gone (a client detached).
func (t *dataTable) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	clear(t.entries)
	t.loose = 0
}

// evictLocked forgets the oldest ids that are not pinned until there are no more than
// maxLooseDataIDs of them. t.mu must be held.
func (t *dataTable) evictLocked() {
	for t.loose > maxLooseDataIDs {
		oldest := ""
		var seq uint64
		for id, e := range t.entries {
			if !e.Pinned && (oldest == "" || e.Seq < seq) {
				oldest, seq = id, e.Seq
			}
		}
		delete(t.entries, oldest)
		t.loose--
	}
}

// targetText says what a target is for a client: the name of the location, and where it
// is ("n (local of main)", "xs[2] (element of a list)").
func targetText(t debugger.WatchTarget) string {
	desc, scope := cutRunes(t.Description(), maxDataRunes), t.Scope()
	if scope == "" {
		return desc
	}
	return desc + " (" + scope + ")"
}

// cutRunes returns text cut to at most limit characters, with an ellipsis at the cut.
func cutRunes(text string, limit int) string {
	n := 0
	for i := range text {
		if n == limit {
			return text[:i] + "…"
		}
		n++
	}
	return text
}

// dataBreakpointInfo answers dataBreakpointInfo: the dataId of the location that the
// request names, or a null dataId that says why there is none.
func (g *execution) dataBreakpointInfo(rc *RequestContext, req *dap.DataBreakpointInfoRequest) (*dap.DataBreakpointInfoResponse, error) {
	args := req.Arguments
	err := checkTextSize("name", args.Name)
	if err != nil {
		return nil, err
	}

	var target debugger.WatchTarget
	if args.VariablesReference != 0 {
		target, err = engineCall(g, rc, func() (debugger.WatchTarget, error) {
			return g.eng.WatchTargetOfChild(debugger.Handle(args.VariablesReference), args.Name)
		})
	} else {
		target, err = g.eng.WatchTargetOfExpr(rc.Context(), debugger.FrameID(args.FrameId), args.Name)
	}

	var notWatchable *debugger.NotWatchableError
	switch {
	case err == nil:
	case errors.As(err, &notWatchable):
		return noDataBreakpoint(notWatchable.Reason), nil
	case errors.Is(err, debugger.ErrNoSuchChild):
		return noDataBreakpoint(strings.ReplaceAll(err.Error(), "debugger: ", "")), nil
	default:
		return nil, evalFailure(rc, err, args.Name, false)
	}

	return &dap.DataBreakpointInfoResponse{Body: dap.DataBreakpointInfoResponseBody{
		DataId:      g.data.Add(target),
		Description: targetText(target),
		AccessTypes: []dap.DataBreakpointAccessType{writeAccess},
	}}, nil
}

// noDataBreakpoint is the response for a location that cannot be watched: a null dataId,
// and why.
func noDataBreakpoint(reason string) *dap.DataBreakpointInfoResponse {
	if reason == "" {
		reason = "the location cannot be watched"
	}
	return &dap.DataBreakpointInfoResponse{Body: dap.DataBreakpointInfoResponseBody{
		DataId:      nil,
		Description: reason,
	}}
}

// setDataBreakpoints answers setDataBreakpoints: the data breakpoints become the ones that the
// request lists, as the top of the file says.
func (g *execution) setDataBreakpoints(rc *RequestContext, req *dap.SetDataBreakpointsRequest) (*dap.SetDataBreakpointsResponse, error) {
	requests := req.Arguments.Breakpoints
	err := checkBreakpointCount(len(requests))
	if err != nil {
		return nil, err
	}

	targets := make([]debugger.WatchTarget, 0, len(requests))
	named := make([]string, 0, len(requests)) // The dataIds of targets.
	index := make([]int, len(requests))       // Where the request is in targets, or -1: it is not made.
	failed := make([]string, len(requests))   // Why it is not, if it is not.
	for i, r := range requests {
		index[i] = -1
		if hasUnsupportedOption(r.Condition, r.HitCondition, "") {
			failed[i] = unsupportedBreakpointMessage
			continue
		}
		if r.AccessType != "" && r.AccessType != writeAccess {
			failed[i] = writeOnlyMessage
			continue
		}
		target, ok := g.data.Lookup(r.DataId)
		if !ok {
			failed[i] = unknownDataIDMessage
			continue
		}
		index[i] = len(targets)
		targets = append(targets, target)
		named = append(named, r.DataId)
	}

	bps, err := engineCall(g, rc, func() ([]debugger.Breakpoint, error) {
		return g.eng.SetDataBreakpoints(targets)
	})
	if err != nil {
		return nil, err
	}
	g.data.Pin(named)

	out := make([]dap.Breakpoint, len(requests))
	for i := range requests {
		if index[i] < 0 {
			out[i] = dap.Breakpoint{Message: failed[i]}
			continue
		}
		bp := bps[index[i]]
		out[i] = dap.Breakpoint{Id: int(bp.ID), Verified: bp.Verified, Message: bp.Message}
	}
	return &dap.SetDataBreakpointsResponse{Body: dap.SetDataBreakpointsResponseBody{Breakpoints: out}}, nil
}

// watchpointRemoved tells the client that the engine removed a watchpoint by itself.
func (g *execution) watchpointRemoved(ev debugger.WatchpointRemoved) {
	g.srv.SendEvent(&dap.BreakpointEvent{
		Event: dapwire.EventHeader("breakpoint"),
		Body: dap.BreakpointEventBody{
			Reason:     "removed",
			Breakpoint: dap.Breakpoint{Id: int(ev.Breakpoint.ID), Message: ev.Reason},
		},
	})
}

// dataValueText is a value of a watched location as the text of the stopped event has it.
func dataValueText(v debugger.DataValue) string {
	if v.Absent {
		return "<absent>"
	}
	return v.Value
}

// dataStopText returns the description and the text of the stopped event of a stop at the
// data breakpoints that changed (the top of the file says what they are).
func dataStopText(changes []debugger.DataChange) (description, text string) {
	description = cutRunes(changes[0].Description, maxDataRunes) + " changed"
	if len(changes) > 1 {
		description += fmt.Sprintf(" (and %d more)", len(changes)-1)
	}

	var b strings.Builder
	for i, c := range changes {
		if i == maxTextChanges {
			fmt.Fprintf(&b, "... and %d more", len(changes)-i)
			break
		}
		fmt.Fprintf(&b, "%s: %s → %s\n", cutRunes(c.Description, maxDataRunes), dataValueText(c.Old), dataValueText(c.New))
	}
	return description, strings.TrimSuffix(b.String(), "\n")
}

// dataChangesOf returns the changes of a stop in the form of bag3l/status, the first
// maxStatusDataChanges of them.
func dataChangesOf(changes []debugger.DataChange) []dapwire.DataChange {
	changes = changes[:min(len(changes), maxStatusDataChanges)]
	out := make([]dapwire.DataChange, len(changes))
	for i, c := range changes {
		out[i] = dapwire.DataChange{
			ID:          int(c.ID),
			Description: cutRunes(c.Description, maxDataRunes),
			Old:         wireValue(c.Old),
			New:         wireValue(c.New),
		}
	}
	return out
}

func wireValue(v debugger.DataValue) dapwire.DataValue {
	return dapwire.DataValue{Absent: v.Absent, Value: v.Value, Type: v.Type}
}
