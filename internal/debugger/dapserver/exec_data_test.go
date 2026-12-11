package dapserver_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The data breakpoints over DAP (specs/debugger.md, sections 9.5 and 13.3): the locations that
// dataBreakpointInfo finds, the watchpoints that setDataBreakpoints makes of them, what the
// stopped event and bag3l/status say of a stop at one, and the breakpoint event that tells
// of one that the engine removed.

func dataInfoRequest(ref int, name string, frame int) *dap.DataBreakpointInfoRequest {
	return &dap.DataBreakpointInfoRequest{
		Request:   dapwire.RequestHeader("dataBreakpointInfo"),
		Arguments: dap.DataBreakpointInfoArguments{VariablesReference: ref, Name: name, FrameId: frame},
	}
}

func callDataBreakpointInfo(t testing.TB, c *daptest.Client, ref int, name string, frame int) dap.DataBreakpointInfoResponseBody {
	t.Helper()
	return daptest.CallAs[*dap.DataBreakpointInfoResponse](c, dataInfoRequest(ref, name, frame)).Body
}

// dataIDOf returns the dataId of the location, which must be one that can be watched.
func dataIDOf(t testing.TB, c *daptest.Client, ref int, name string, frame int) string {
	t.Helper()
	body := callDataBreakpointInfo(t, c, ref, name, frame)
	id, ok := body.DataId.(string)
	require.True(t, ok, "%q cannot be watched: %s", name, body.Description)
	return id
}

func setDataRequest(bps ...dap.DataBreakpoint) *dap.SetDataBreakpointsRequest {
	if bps == nil {
		bps = []dap.DataBreakpoint{}
	}
	return &dap.SetDataBreakpointsRequest{
		Request:   dapwire.RequestHeader("setDataBreakpoints"),
		Arguments: dap.SetDataBreakpointsArguments{Breakpoints: bps},
	}
}

func callSetDataBreakpoints(t testing.TB, c *daptest.Client, bps ...dap.DataBreakpoint) []dap.Breakpoint {
	t.Helper()
	return daptest.CallAs[*dap.SetDataBreakpointsResponse](c, setDataRequest(bps...)).Body.Breakpoints
}

// writes is a data breakpoint on the dataId, for the access type that the info gave.
func writes(id string) dap.DataBreakpoint {
	return dap.DataBreakpoint{DataId: id, AccessType: "write"}
}

// watchpoints returns the data breakpoints of the engine, by id.
func watchpoints(eng *debugger.Engine) []debugger.Breakpoint {
	var list []debugger.Breakpoint
	for _, bp := range eng.Breakpoints() {
		if bp.Kind == debugger.BreakpointData {
			list = append(list, bp)
		}
	}
	return list
}

// dataProgram has a global, a function with a local that a closure does not capture, and
// two collections in main.
const dataProgram = `var total = 0

func bump(a) {
	var local = a
	local = local + 1
	total = total + local
	return local
}

func main() {
	var xs = [1, 2, 3]
	var m = {k: 1}
	bump(1)
	xs[1] = 20
	m.k = 5
	print(total)
}
`

// stopAt starts the program, and stops it at the line that has needle. It returns the
// frame of the stop.
func stopAt(t *testing.T, eh *execHarness, c *daptest.Client, src, needle string) dap.StackFrame {
	t.Helper()
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: lineOf(t, src, needle)})
	c.ConfigurationDone()
	require.Equal(t, "breakpoint", nextStop(t, c).Body.Reason)
	return callStackTrace(t, c, 1, 0, 0).StackFrames[0]
}

// dataBreakpointInfo finds the location of a variable of a scope, of a child of a value,
// and of an lvalue, says why when it cannot be watched, and fails as the other requests that
// need a stop do. The dataId is an opaque string, the access type is write, and the
// description says what it is and where.
func TestDataBreakpointInfo(t *testing.T) {
	eh := startExec(t, dataProgram)
	c := eh.connect()

	// The program has not started: there is nothing to look into.
	require.Equal(t, "notStopped", callError(t, c, dataInfoRequest(0, "total", 0)).Message)

	frame := stopAt(t, eh, c, dataProgram, "bump(1)")
	scopes := callScopes(t, c, frame.Id)
	locals := variablesNamed(callVariables(t, c, scopes[0].VariablesReference))

	// A variable of a scope, and the children of a list and of a map, by the reference of
	// the container and the name that variables gave the child.
	body := callDataBreakpointInfo(t, c, scopes[0].VariablesReference, "xs", 0)
	require.NotEmpty(t, body.DataId)
	require.Equal(t, "xs (local of main)", body.Description)
	require.Equal(t, []dap.DataBreakpointAccessType{"write"}, body.AccessTypes)
	require.False(t, body.CanPersist)

	body = callDataBreakpointInfo(t, c, locals["xs"].VariablesReference, "[1]", 0)
	require.NotEmpty(t, body.DataId)
	require.Equal(t, "xs[1] (element of a list)", body.Description)
	body = callDataBreakpointInfo(t, c, locals["m"].VariablesReference, "k", 0)
	require.NotEmpty(t, body.DataId)
	require.Equal(t, "m.k (entry of a map)", body.Description)

	// An lvalue, in the scope of a frame (frame 0 is the program's own scope): a global, an
	// element, an entry, a negative index, and an element that is not there yet.
	for _, tt := range []struct {
		frame       int
		name, where string
	}{
		{frame.Id, "total", "total (global of main)"},
		{0, "total", "total (global of main)"},
		{frame.Id, "xs[1]", "xs[1] (element of a list)"},
		{frame.Id, "xs[-1]", "xs[-1] (element of a list)"},
		{frame.Id, "xs[7]", "xs[7] (element of a list)"},
		{frame.Id, "m.k", "m.k (entry of a map)"},
		{frame.Id, `m["new"]`, `m["new"] (entry of a map)`},
	} {
		body := callDataBreakpointInfo(t, c, 0, tt.name, tt.frame)
		require.NotEmpty(t, body.DataId, tt.name)
		require.Equal(t, tt.where, body.Description)
		require.Equal(t, []dap.DataBreakpointAccessType{"write"}, body.AccessTypes)
	}

	// What cannot be watched is no error: the dataId is null, and the description says why.
	for _, tt := range []struct {
		ref   int
		name  string
		frame int
		why   string
	}{
		{0, "1 + 2", frame.Id, "not a variable"},
		{0, "bump", frame.Id, "a function"},
		{0, "len(xs)", frame.Id, "not a variable"},
		{scopes[0].VariablesReference, "nosuch", 0, `no such child: "nosuch"`},
	} {
		body := callDataBreakpointInfo(t, c, tt.ref, tt.name, tt.frame)
		require.Nil(t, body.DataId, tt.name)
		require.Contains(t, body.Description, tt.why, tt.name)
		require.Empty(t, body.AccessTypes)
	}

	// What is wrong with the request is an error: a text that does not compile, a reference
	// that no stop gave out, a name that is too long.
	resp := callError(t, c, dataInfoRequest(0, "xs[", frame.Id))
	require.Equal(t, "compile error", resp.Message)
	resp = callError(t, c, dataInfoRequest(99999, "x", 0))
	require.Equal(t, "invalid reference", resp.Message)
	resp = callError(t, c, dataInfoRequest(0, string(make([]byte, 64<<10+1)), frame.Id))
	require.Equal(t, "invalid request", resp.Message)

	// The program that runs has no stop: the answer is the one that every request about a
	// stop has.
	callContinue(t, c)
	resp = callError(t, c, dataInfoRequest(0, "total", 0))
	require.Contains(t, []string{"notStopped", "exited"}, resp.Message)
}

// setDataBreakpoints replaces the data breakpoints, as the other requests of the kind do,
// and does not set what it cannot do: a condition, a hit condition, an access type that is
// not a write, and a dataId that the debuggee did not give are listed not verified, with a
// message, in the place of the request. A watchpoint that is asked for again keeps its id
// and its hits, and one that is not is deleted.
func TestSetDataBreakpoints(t *testing.T) {
	eh := startExec(t, dataProgram)
	eng := eh.s.Engine()
	c := eh.connect()
	frame := stopAt(t, eh, c, dataProgram, "bump(1)")

	total := dataIDOf(t, c, 0, "total", frame.Id)
	xs1 := dataIDOf(t, c, 0, "xs[1]", frame.Id)

	got := callSetDataBreakpoints(t, c,
		writes(total),
		dap.DataBreakpoint{DataId: xs1, Condition: "xs[1] > 3"},
		dap.DataBreakpoint{DataId: xs1, HitCondition: "> 2"},
		dap.DataBreakpoint{DataId: xs1, AccessType: "read"},
		dap.DataBreakpoint{DataId: xs1, AccessType: "readWrite"},
		dap.DataBreakpoint{DataId: "d00000000.1"},
		dap.DataBreakpoint{DataId: xs1}, // No access type is a write.
	)
	require.Len(t, got, 7)
	require.True(t, got[0].Verified, "%+v", got[0])
	require.Positive(t, got[0].Id)
	require.Equal(t, dap.Breakpoint{Message: "conditions, hit conditions and log points are not supported"}, got[1])
	require.Equal(t, got[1], got[2])
	require.Contains(t, got[3].Message, "only write access")
	require.Equal(t, got[3], got[4])
	require.False(t, got[5].Verified)
	require.Contains(t, got[5].Message, "does not know this data id")
	require.True(t, got[6].Verified)
	require.NotEqual(t, got[0].Id, got[6].Id)

	list := watchpoints(eng)
	require.Len(t, list, 2)
	require.Equal(t, "total", list[0].Watch.Description)
	require.Equal(t, "xs[1]", list[1].Watch.Description)

	// The same again, with one gone: the one that stays has its id, and the other is deleted.
	again := callSetDataBreakpoints(t, c, writes(xs1))
	require.Len(t, again, 1)
	require.Equal(t, got[6].Id, again[0].Id)
	require.Len(t, watchpoints(eng), 1)

	// An id that was given and is used again is not forgotten for having been set.
	again = callSetDataBreakpoints(t, c, writes(xs1), writes(total))
	require.True(t, again[0].Verified && again[1].Verified)
	require.Equal(t, got[6].Id, again[0].Id)

	// No breakpoints at all deletes them, and the program is not slowed any more.
	require.True(t, eng.TrapForTest())
	require.Empty(t, callSetDataBreakpoints(t, c))
	require.Empty(t, watchpoints(eng))
	require.False(t, eng.TrapForTest())

	// A request names at most 10,000.
	resp := callError(t, c, setDataRequest(make([]dap.DataBreakpoint, 10001)...))
	require.Equal(t, "too many breakpoints", resp.Message)
}

// The table of the dataIds is bounded: it remembers the last 1,000 that dataBreakpointInfo
// gave, and the ones that the data breakpoints of the last setDataBreakpoints use,
// whatever their number. A request that names one that was forgotten has it listed not
// verified, and the watchpoint is not made.
func TestDataIDsAreBounded(t *testing.T) {
	eh := startExec(t, dataProgram)
	c := eh.connect()
	frame := stopAt(t, eh, c, dataProgram, "bump(1)")

	first := dataIDOf(t, c, 0, "total", frame.Id)
	used := dataIDOf(t, c, 0, "xs[0]", frame.Id)
	require.True(t, callSetDataBreakpoints(t, c, writes(used))[0].Verified)

	for range 1000 {
		dataIDOf(t, c, 0, "total", 0)
	}

	got := callSetDataBreakpoints(t, c, writes(first), writes(used))
	require.False(t, got[0].Verified, "the oldest of 1,001 is forgotten")
	require.Contains(t, got[0].Message, "does not know this data id")
	require.True(t, got[1].Verified, "the one that a watchpoint uses is not forgotten for being old")
}

// A stop at a data breakpoint is a stopped event with the reason "data breakpoint", the
// thread that changed the value, and the ids of the watchpoints that changed, with what
// changed in its description and its text; bag3l/status has the old and the new value of
// each. The ids are those of the response to setDataBreakpoints, the hit is counted, and
// the program goes on from the stop.
func TestStopAtADataBreakpoint(t *testing.T) {
	eh := startExec(t, dataProgram)
	eng := eh.s.Engine()
	c := eh.connect()
	frame := stopAt(t, eh, c, dataProgram, "bump(1)")

	total := dataIDOf(t, c, 0, "total", frame.Id)
	xs1 := dataIDOf(t, c, 0, "xs[1]", frame.Id)
	set := callSetDataBreakpoints(t, c, writes(total), writes(xs1))
	callContinue(t, c)

	// bump adds to total: 0 to 2.
	stopped := nextStop(t, c)
	require.Equal(t, "data breakpoint", stopped.Body.Reason)
	require.Equal(t, []int{set[0].Id}, stopped.Body.HitBreakpointIds)
	require.Equal(t, 1, stopped.Body.ThreadId)
	require.True(t, stopped.Body.AllThreadsStopped)
	require.Equal(t, "total changed", stopped.Body.Description)
	require.Equal(t, "total: 0 → 2", stopped.Body.Text)

	status := c.Status()
	require.Equal(t, dapwire.StateStopped, status.State)
	require.Equal(t, "data breakpoint", status.StopReason)
	require.Equal(t, []dapwire.DataChange{{
		ID:          set[0].Id,
		Description: "total",
		Old:         dapwire.DataValue{Value: "0", Type: "Int"},
		New:         dapwire.DataValue{Value: "2", Type: "Int"},
	}}, status.DataChanges)

	// The stop is after the instruction that made the change: the variable has the new value,
	// and the hit is counted.
	frame = callStackTrace(t, c, 1, 0, 0).StackFrames[0]
	require.Equal(t, "bump", frame.Name)
	bp, ok := eng.Breakpoint(debugger.BreakpointID(set[0].Id))
	require.True(t, ok)
	require.Equal(t, 1, bp.HitCount)

	// The element of the list changes in main: the old and the new value, and a stop that is
	// not for the watchpoint that did not change.
	callContinue(t, c)
	stopped = nextStop(t, c)
	require.Equal(t, "data breakpoint", stopped.Body.Reason)
	require.Equal(t, []int{set[1].Id}, stopped.Body.HitBreakpointIds)
	require.Equal(t, "xs[1] changed", stopped.Body.Description)
	require.Equal(t, "xs[1]: 2 → 20", stopped.Body.Text)
	status = c.Status()
	require.Len(t, status.DataChanges, 1)
	require.Equal(t, set[1].Id, status.DataChanges[0].ID)

	// Another kind of stop has no changes in its status.
	callSetDataBreakpoints(t, c)
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: lineOf(t, dataProgram, "print(total)")})
	callContinue(t, c)
	stopped = nextStop(t, c)
	require.Equal(t, "breakpoint", stopped.Body.Reason)
	require.Empty(t, stopped.Body.Text)
	require.Empty(t, c.Status().DataChanges)
}

// A watchpoint on a local of a frame is removed by the engine when the frame exits, and the
// client is told with a breakpoint event of reason "removed" that has the id of the
// watchpoint and why: the program does not stop again for it, and the engine's table has no
// data breakpoint left.
func TestWatchedLocalIsRemovedWhenItsFrameExits(t *testing.T) {
	eh := startExec(t, dataProgram)
	eng := eh.s.Engine()
	c := eh.connect()
	frame := stopAt(t, eh, c, dataProgram, "local = local + 1")
	require.Equal(t, "bump", frame.Name)

	local := dataIDOf(t, c, 0, "local", frame.Id)
	set := callSetDataBreakpoints(t, c, writes(local))
	require.True(t, set[0].Verified, "%+v", set[0])
	callContinue(t, c)

	stopped := nextStop(t, c)
	require.Equal(t, "data breakpoint", stopped.Body.Reason)
	require.Equal(t, "local: 1 → 2", stopped.Body.Text)
	require.Len(t, watchpoints(eng), 1)

	// The frame exits: the event comes before the end of the program, and says which
	// watchpoint it is.
	callSetBreakpoints(t, c, "main.b3")
	callContinue(t, c)
	var removed *dap.BreakpointEvent
	for removed == nil {
		switch ev := c.Next().(type) {
		case *dap.BreakpointEvent:
			removed = ev
		case *dap.ContinuedEvent, *dap.ThreadEvent, *dap.OutputEvent:
		default:
			t.Fatalf("unexpected %T while the removal of the watchpoint was awaited", ev)
		}
	}
	require.Equal(t, "removed", removed.Body.Reason)
	require.Equal(t, set[0].Id, removed.Body.Breakpoint.Id)
	require.Equal(t, "the frame of the variable has exited", removed.Body.Breakpoint.Message)
	require.Empty(t, watchpoints(eng))
	require.False(t, eng.TrapForTest())

	// The client may still ask for it again, as one that missed the event does: it is listed
	// not verified, since the frame is gone.
	again := callSetDataBreakpoints(t, c, writes(local))
	require.False(t, again[0].Verified)
	require.NotEmpty(t, again[0].Message)
}

// A client that detaches has the data breakpoints removed with the rest, and the dataIds
// that it was given with them: another client that asks for one of them gets it listed not
// verified, and not a watchpoint that nobody asked it for.
func TestDetachForgetsTheDataBreakpoints(t *testing.T) {
	eh := startExec(t, dataProgram)
	eng := eh.s.Engine()
	c := eh.connect()
	frame := stopAt(t, eh, c, dataProgram, "bump(1)")

	total := dataIDOf(t, c, 0, "total", frame.Id)
	require.True(t, callSetDataBreakpoints(t, c, writes(total))[0].Verified)
	require.True(t, eng.TrapForTest())

	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Error(t, c.ExpectClosed())
	require.NoError(t, eh.s.WaitExit())
	require.Empty(t, eng.Breakpoints())
	require.False(t, eng.TrapForTest())

	next := eh.connect()
	got := callSetDataBreakpoints(t, next, writes(total))
	require.Len(t, got, 1)
	require.False(t, got[0].Verified)
	require.Contains(t, got[0].Message, "does not know this data id", fmt.Sprint(got[0]))
	require.Empty(t, eng.Breakpoints())
}
