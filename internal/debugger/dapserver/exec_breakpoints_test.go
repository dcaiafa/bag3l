package dapserver_test

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// setBreakpoints, before the program has started: what the response says of each
// breakpoint, how a second request replaces the first and keeps the ids, and what
// becomes of the ones the debugger cannot do.
func TestSetBreakpointsReportsWhereEachOneIsBound(t *testing.T) {
	src := `
import "dbg"

func main() {
	var a = 1

	// There is no statement on this line.
	dbg.tick()
	print(a)
}
`
	eh := startExec(t, src)
	c := eh.connect(dapwire.AttachArguments{SourceReferences: true})
	eng := eh.s.Engine()
	varLine := lineOf(t, src, "var a = 1")
	tickLine := lineOf(t, src, "dbg.tick()")
	printLine := lineOf(t, src, "print(a)")
	commentLine := lineOf(t, src, "no statement")

	resp := callSetBreakpoints(t, c, "main.b3",
		dap.SourceBreakpoint{Line: varLine},
		dap.SourceBreakpoint{Line: commentLine},
		dap.SourceBreakpoint{Line: printLine, Condition: "a > 1"},
		dap.SourceBreakpoint{Line: 200},
	)
	bps := resp.Body.Breakpoints
	require.Len(t, bps, 4)

	require.Equal(t, 1, bps[0].Id)
	require.True(t, bps[0].Verified)
	require.Equal(t, varLine, bps[0].Line)
	require.Equal(t, 2, bps[0].Column, "after the tab")
	require.Regexp(t, `^0x[0-9a-f]{16}$`, bps[0].InstructionReference)
	require.Equal(t, "main.b3", bps[0].Source.Path)

	// A line with no statement moves to the next one that has one.
	require.Equal(t, 2, bps[1].Id)
	require.True(t, bps[1].Verified)
	require.Equal(t, tickLine, bps[1].Line)
	require.Equal(t, 2, bps[1].Column)

	// A condition is not something the debugger does: the breakpoint is not set.
	require.Zero(t, bps[2].Id)
	require.False(t, bps[2].Verified)
	require.Contains(t, bps[2].Message, "not supported")
	require.Equal(t, printLine, bps[2].Line)

	// Nothing at or after the line: unverified, where it was asked for.
	require.Equal(t, 3, bps[3].Id)
	require.False(t, bps[3].Verified)
	require.NotEmpty(t, bps[3].Message)
	require.Equal(t, 200, bps[3].Line)
	require.Equal(t, 2, eng.PatchedSitesForTest())

	// A second request replaces the breakpoints of the file. What it asks for again
	// keeps its id, the rest are gone, and a new one has a new id.
	resp = callSetBreakpoints(t, c, "main.b3",
		dap.SourceBreakpoint{Line: tickLine},
		dap.SourceBreakpoint{Line: varLine},
	)
	bps = resp.Body.Breakpoints
	require.Len(t, bps, 2)
	require.Equal(t, 4, bps[0].Id, "the line was asked for as the comment's, not as its own")
	require.Equal(t, 1, bps[1].Id)
	require.Equal(t, 2, eng.PatchedSitesForTest())
	require.Len(t, eng.Breakpoints(), 2)

	// The deprecated form, with lines only, is the same request.
	resp = daptest.CallAs[*dap.SetBreakpointsResponse](c, &dap.SetBreakpointsRequest{
		Request:   dapwire.RequestHeader("setBreakpoints"),
		Arguments: dap.SetBreakpointsArguments{Source: dap.Source{Path: "main.b3"}, Lines: []int{printLine}},
	})
	require.Len(t, resp.Body.Breakpoints, 1)
	require.True(t, resp.Body.Breakpoints[0].Verified)
	require.Equal(t, printLine, resp.Body.Breakpoints[0].Line)

	// A client that asked for source references names a file by its reference alone.
	fn := callSetFunctionBreakpoints(t, c, "main").Body.Breakpoints[0]
	ref := fn.Source.SourceReference
	require.Positive(t, ref)
	resp = daptest.CallAs[*dap.SetBreakpointsResponse](c, &dap.SetBreakpointsRequest{
		Request: dapwire.RequestHeader("setBreakpoints"),
		Arguments: dap.SetBreakpointsArguments{
			Source:      dap.Source{SourceReference: ref},
			Breakpoints: []dap.SourceBreakpoint{{Line: varLine}},
		},
	})
	require.True(t, resp.Body.Breakpoints[0].Verified)
	require.Equal(t, varLine, resp.Body.Breakpoints[0].Line)
	require.Equal(t, ref, resp.Body.Breakpoints[0].Source.SourceReference, "the source is the one the client sent")
	require.Empty(t, callSetFunctionBreakpoints(t, c).Body.Breakpoints, "no names clears the function breakpoints")

	// A file that is not part of the program: the breakpoint is unverified, and says why.
	resp = callSetBreakpoints(t, c, "nowhere.b3", dap.SourceBreakpoint{Line: 3})
	require.Len(t, resp.Body.Breakpoints, 1)
	require.False(t, resp.Body.Breakpoints[0].Verified)
	require.Contains(t, resp.Body.Breakpoints[0].Message, "nowhere.b3")
	require.Equal(t, "nowhere.b3", resp.Body.Breakpoints[0].Source.Path)

	// No breakpoints clears the file.
	resp = callSetBreakpoints(t, c, "main.b3")
	require.NotNil(t, resp.Body.Breakpoints)
	require.Empty(t, resp.Body.Breakpoints)
	require.Zero(t, eng.PatchedSitesForTest())
}

// The three kinds of breakpoint stop the program, each with its own reason and the
// ids of the breakpoints it hit. The response to continue is written before the events
// it causes, and the instruction breakpoint is made from the address a stack frame
// gives and an offset.
func TestBreakpointsStopTheProgram(t *testing.T) {
	src := `
import "dbg"

func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	var n = add(1, 2)
	dbg.tick()
	print(n)
}
`
	eh := startExec(t, src)
	c := eh.connect()
	tickLine := lineOf(t, src, "dbg.tick()")
	sumLine := lineOf(t, src, "var sum = a + b")

	lineBp := callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: tickLine}).Body.Breakpoints[0]
	fnBps := callSetFunctionBreakpoints(t, c, "add", "nosuch").Body.Breakpoints
	require.True(t, fnBps[0].Verified)
	require.Equal(t, sumLine, fnBps[0].Line, "the entry of the function: the first statement")
	require.Equal(t, 2, fnBps[0].Column)
	require.Equal(t, "main.b3", fnBps[0].Source.Path)
	require.Zero(t, fnBps[0].Source.SourceReference, "the client did not ask for source references")
	require.NotEmpty(t, fnBps[0].Source.Checksums, "the debuggee is the authority on the text of its sources")
	require.False(t, fnBps[1].Verified)
	require.Contains(t, fnBps[1].Message, "nosuch")

	// The program starts: the function is the first breakpoint it reaches.
	c.ConfigurationDone()
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "function breakpoint", stopped.Body.Reason)
	require.Equal(t, 1, stopped.Body.ThreadId)
	require.True(t, stopped.Body.AllThreadsStopped)
	require.Equal(t, []int{fnBps[0].Id}, stopped.Body.HitBreakpointIds)

	top := callStackTrace(t, c, 1, 0, 1).StackFrames[0]
	require.Equal(t, "add", top.Name)
	require.Equal(t, sumLine, top.Line)
	require.Equal(t, fnBps[0].InstructionReference, top.InstructionPointerReference)

	// An instruction breakpoint one instruction on from where the program is.
	instr := callSetInstructionBreakpoints(t, c,
		dap.InstructionBreakpoint{InstructionReference: top.InstructionPointerReference, Offset: 1},
		dap.InstructionBreakpoint{InstructionReference: "next"},
	).Body.Breakpoints
	require.Len(t, instr, 2)
	require.True(t, instr[0].Verified)
	require.Equal(t, sumLine, instr[0].Line)
	require.Equal(t, offsetAddress(t, top.InstructionPointerReference, 1), instr[0].InstructionReference)
	require.False(t, instr[1].Verified)
	require.Contains(t, instr[1].Message, "next")
	require.Equal(t, "next", instr[1].InstructionReference, "an address that is not one is reported as it was given")

	// continue: the response first, then continued, then where the program stops next.
	mark := len(eh.tr.Summary())
	cont := callContinue(t, c)
	require.True(t, cont.Body.AllThreadsContinued)
	continued := daptest.ExpectEvent[*dap.ContinuedEvent](c)
	require.True(t, continued.Body.AllThreadsContinued)
	stopped = daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, []string{"response:continue", "event:continued", "event:stopped"}, eh.since(mark))
	require.Equal(t, "instruction breakpoint", stopped.Body.Reason)
	require.Equal(t, []int{instr[0].Id}, stopped.Body.HitBreakpointIds)
	top = callStackTrace(t, c, 1, 0, 1).StackFrames[0]
	require.Equal(t, instr[0].InstructionReference, top.InstructionPointerReference)
	require.Equal(t, sumLine, top.Line)
	require.Equal(t, 1, top.Column, "an instruction in the middle of a statement has no column: the first")

	callContinue(t, c)
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	stopped = daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "breakpoint", stopped.Body.Reason)
	require.Equal(t, []int{lineBp.Id}, stopped.Body.HitBreakpointIds)
	top = callStackTrace(t, c, 1, 0, 1).StackFrames[0]
	require.Equal(t, "main", top.Name)
	require.Equal(t, tickLine, top.Line)

	// The end of the program: the client is told of each step of it.
	mark = len(eh.tr.Summary())
	callContinue(t, c)
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	daptest.ExpectEvent[*dap.ThreadEvent](c)
	exited := daptest.ExpectEvent[*dap.ExitedEvent](c)
	require.Zero(t, exited.Body.ExitCode)
	daptest.ExpectEvent[*dap.TerminatedEvent](c)
	require.Equal(t, []string{
		"response:continue", "event:continued", "event:thread", "event:exited", "event:terminated",
	}, eh.since(mark))
	require.Equal(t, "3\n", eh.s.Output())
}

// offsetAddress returns the address that is offset instructions after ref, formatted
// as the protocol has it.
func offsetAddress(t testing.TB, ref string, offset int) string {
	t.Helper()
	n, err := strconv.ParseUint(strings.TrimPrefix(ref, "0x"), 16, 64)
	require.NoError(t, err)
	return fmt.Sprintf("0x%016x", n+uint64(offset))
}

// A request with more breakpoints than the bound is refused whole, and sets none.
func TestBreakpointRequestAboveTheBoundIsRefused(t *testing.T) {
	eh := startExec(t, "func main() {\n\tprint(1)\n}\n")
	c := eh.connect()

	bps := make([]dap.InstructionBreakpoint, 10001)
	for i := range bps {
		bps[i].InstructionReference = "0x0000000000000000"
	}
	resp := callError(t, c, &dap.SetInstructionBreakpointsRequest{
		Request:   dapwire.RequestHeader("setInstructionBreakpoints"),
		Arguments: dap.SetInstructionBreakpointsArguments{Breakpoints: bps},
	})
	require.Equal(t, "too many breakpoints", resp.Message)
}
