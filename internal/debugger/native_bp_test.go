package debugger_test

import (
	"context"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the function breakpoints on native functions (native_bp.go) stop
// programs at them with the helpers of the breakpoint tests (bp*) and look at the stop
// with those of the data view. The helpers of this file start with nbp.

// nbpArguments returns the variables of the Arguments scope of a native frame, the only
// scope it has.
func nbpArguments(t *testing.T, e *debugger.Engine, frame debugger.Frame) []debugger.Variable {
	t.Helper()
	scopes, err := e.Scopes(frame.ID)
	require.NoError(t, err)
	require.Len(t, scopes, 1, "a native frame has one scope")
	require.Equal(t, debugger.ScopeArguments, scopes[0].Kind)
	vars, err := e.Children(scopes[0].Handle, 0, 0)
	require.NoError(t, err)
	return vars
}

// nbpValues returns the names and the values of variables, as name=value strings.
func nbpValues(vars []debugger.Variable) []string {
	out := make([]string, len(vars))
	for i, v := range vars {
		out[i] = v.Name + "=" + v.Value
	}
	return out
}

// nbpStack returns the frames of a coroutine, from the innermost.
func nbpStack(t *testing.T, e *debugger.Engine, co uint32) []debugger.Frame {
	t.Helper()
	frames, total, err := e.Frames(co, 0, 0)
	require.NoError(t, err)
	require.Len(t, frames, total)
	return frames
}

// A breakpoint on a function of a package that the stubgen tool made: it binds to the
// function, with no position and no patch, and stops the program before the function
// runs. The frame on top is the native function, which has one scope with the arguments
// of the call.
func TestNativeBreakpointOnAStubgenBuiltin(t *testing.T) {
	src := `
func main() {
	var line = "a,b,c"
	var parts = str.split(line, ",", 2)
	print(len(parts))
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp, err := e.AddFunctionBreakpoint("str.split")
	require.NoError(t, err)

	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, debugger.BreakpointFunction, bp.Kind)
	require.Equal(t, "str.split", bp.ReqFunc)
	require.Equal(t, "str.split", bp.Func)
	require.Empty(t, bp.File)
	require.Zero(t, bp.Line)
	require.Zero(t, bp.Col)
	require.Zero(t, bp.Addr)
	require.Nil(t, bp.Sites)
	require.Zero(t, e.PatchedSitesForTest(), "a native function has nothing to patch")

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
	require.Empty(t, s.Output())

	// The stack is the program, main at the call, and the native function on top.
	frames := nbpStack(t, e, 1)
	require.Len(t, frames, 3)
	require.True(t, frames[0].Native)
	require.Equal(t, "str.split", frames[0].Name)
	require.Equal(t, "main", frames[1].Name)
	require.Equal(t, engineLineOf(t, src, `var parts = str.split(line, ",", 2)`), frames[1].Line)
	require.Equal(t, "<program>", frames[2].Name)

	// Its arguments, as they are before the function runs.
	args := nbpArguments(t, e, frames[0])
	require.Equal(t, []string{`arg0="a,b,c"`, `arg1=","`, "arg2=2"}, nbpValues(args))
	for _, arg := range args {
		require.Equal(t, debugger.KindNativeArg, arg.Kind)
	}

	info, ok := e.CurrentStop()
	require.True(t, ok)
	require.Equal(t, debugger.StopInfo{
		Reason:           debugger.StopFunctionBreakpoint,
		CoroutineID:      1,
		HitBreakpointIDs: []debugger.BreakpointID{bp.ID},
	}, info)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "2\n", s.Output(), "the function ran, and so did the rest of the program")
	require.Equal(t, 1, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)
}

// A breakpoint on a function of $global, which is named without a package: it stops at
// every call, and a disabled breakpoint does not.
func TestNativeBreakpointOnAGlobalBuiltin(t *testing.T) {
	src := `
func main() {
	print("hello", 42)
	print("bye")
	print("gone")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp, err := e.AddFunctionBreakpoint("print")
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	require.Equal(t, "$global.print", bp.Func)
	require.Zero(t, e.PatchedSitesForTest())

	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)
	frames := nbpStack(t, e, 1)
	require.Len(t, frames, 3)
	require.True(t, frames[0].Native)
	require.Equal(t, "print", frames[0].Name)
	require.Equal(t, []string{`arg0="hello"`, "arg1=42"}, nbpValues(nbpArguments(t, e, frames[0])))
	require.Empty(t, s.Output(), "stopped before print ran")

	// What the stop shows is what the function gets: a write to an argument changes
	// the call.
	scopes, err := e.Scopes(frames[0].ID)
	require.NoError(t, err)
	_, err = e.SetChild(scopes[0].Handle, "arg0", vm.NewString("HELLO"))
	require.NoError(t, err)

	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)
	frames = nbpStack(t, e, 1)
	require.Equal(t, []string{`arg0="bye"`}, nbpValues(nbpArguments(t, e, frames[0])))
	require.Equal(t, "HELLO 42\n", s.Output())
	require.Equal(t, 2, bpMustGet(t, e, bp.ID).HitCount)

	// Disabled, it does not stop the program, or count.
	require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "HELLO 42\nbye\ngone\n", s.Output())
	require.Equal(t, 2, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Equal(t, 2, bpMustGet(t, e, bp.ID).HitCount)
}

// nbpTickProgram calls dbg.tick for ever, and has a function that it never calls.
const nbpTickProgram = `
import "dbg"

func unused() {}

func main() {
	while true {
		dbg.tick()
	}
}
`

// The VM is asked to call the engine for native calls only while an enabled breakpoint
// is bound to a native function. The program calls dbg.tick for ever, and the breakpoint
// is on dbg.block, which it never calls, so it never stops: every call that the engine
// hears of is a call of dbg.tick, and whether it hears of them says whether the hook is
// on. The test waits for ticks and not for time.
func TestNativeCallHookIsOnOnlyWhileANativeBreakpointIsEnabled(t *testing.T) {
	s := dbgtest.New(t, nbpTickProgram)
	e := s.Engine()
	engineExpectStarted(t, s)

	// run waits for more calls of dbg.tick, and returns how many calls the engine has
	// heard of since heard, which the caller reads after each change to the breakpoints.
	// With the hook on that is every call but at most the one that was between the hook
	// and the tick when the wait began, which is ticks-1; with it off it is none.
	heard := e.NativeCallsForTest()
	run := func(ticks int64) int64 {
		s.WaitTicks(s.Ticks() + ticks)
		return e.NativeCallsForTest() - heard
	}
	const ticks = 100
	const wantOn = ticks - 1

	// No breakpoint, or none on a native function: off. The breakpoints that are not on
	// one are a function of Bag3l, which is patched, and a name that is not a function.
	require.Zero(t, run(ticks))
	_, err := e.AddFunctionBreakpoint("unused")
	require.NoError(t, err)
	missing, err := e.AddFunctionBreakpoint("str.nothing")
	require.NoError(t, err)
	require.False(t, missing.Verified)
	require.Zero(t, run(ticks), "no breakpoint on a native function")

	// On: the breakpoint is on a function that is not called, and the engine hears of
	// every call that is.
	bp, err := e.AddFunctionBreakpoint("dbg.block")
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	heard = e.NativeCallsForTest()
	require.GreaterOrEqual(t, run(ticks), int64(wantOn), "on")

	// Disabled: off, and on again when enabled.
	require.NoError(t, e.SetBreakpointEnabled(bp.ID, false))
	heard = e.NativeCallsForTest()
	require.Zero(t, run(ticks), "disabled")
	require.NoError(t, e.SetBreakpointEnabled(bp.ID, true))
	heard = e.NativeCallsForTest()
	require.GreaterOrEqual(t, run(ticks), int64(wantOn), "enabled again")

	// Deleted: off, but not while another breakpoint is bound to the function.
	second, err := e.AddFunctionBreakpoint("dbg.block")
	require.NoError(t, err)
	require.NoError(t, e.DeleteBreakpoints(bp.ID))
	heard = e.NativeCallsForTest()
	require.GreaterOrEqual(t, run(ticks), int64(wantOn), "the other breakpoint is on the function")
	require.NoError(t, e.DeleteBreakpoints(second.ID))
	heard = e.NativeCallsForTest()
	require.Zero(t, run(ticks), "deleted")

	// The same for the way of the DAP server, which replaces the breakpoints.
	set, err := e.SetFunctionBreakpoints([]string{"dbg.block"})
	require.NoError(t, err)
	require.True(t, set[0].Verified, set[0].Message)
	heard = e.NativeCallsForTest()
	require.GreaterOrEqual(t, run(ticks), int64(wantOn), "set")
	set, err = e.SetFunctionBreakpoints(nil)
	require.NoError(t, err)
	require.Empty(t, set)
	heard = e.NativeCallsForTest()
	require.Zero(t, run(ticks), "replaced by none")
}

// Step out of a native frame: the program stops where the caller goes on, after the call,
// in the middle of its statement, and has no $ret. The function has run.
func TestStepOutOfANativeFrameReturnsToTheCaller(t *testing.T) {
	src := `
func main() {
	var parts = str.split("a,b", ",")
	print(len(parts))
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp, err := e.AddFunctionBreakpoint("str.split")
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)

	top, depth := stepFrame(t, e, 1)
	require.True(t, top.Native)
	require.Equal(t, 3, depth)

	at := stepOut(t, s, src)
	require.Equal(t, stepAt{Name: "main", Text: `var parts = str.split("a,b", ",")`, Depth: 2, Mid: true}, at)
	for _, v := range stepLocals(t, e, 1) {
		require.NotEqual(t, "$ret", v.Name, "a native function reports no values")
	}
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount, "the step is not a hit")
	require.Empty(t, s.Output(), "the statement has not finished")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "2\n", s.Output())
	require.Equal(t, 2, engineCountStops(s.Events()), "the hit and the step: %v", s.Events())
}

// Stepping goes on working while the engine asks the VM for the native calls, which it
// does while a breakpoint on a native function exists. A step over a statement that calls
// the function ends at the breakpoint, as a step over a call of Bag3l code with one does,
// and the step that follows, from the native frame, ends at the next statement of the
// caller; the calls of the other natives that the engine hears of in the meantime do not
// disturb it.
func TestSteppingAroundANativeBreakpoint(t *testing.T) {
	src := `
func main() {
	var a = "a,b"
	var parts = str.split(a, ",")
	print(len(parts))
	print("done")
}
`
	s := stepStopAt(t, src, `var a = "a,b"`)
	e := s.Engine()
	bp, err := e.AddFunctionBreakpoint("str.split")
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	g := debugger.GranularityLine

	require.Equal(t, stepAt{Name: "main", Text: `var parts = str.split(a, ",")`, Depth: 2},
		stepOver(t, s, src, g))

	require.NoError(t, e.StepOver(1, g))
	dbgtest.Expect[debugger.Continued](s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, bp.ID)
	require.False(t, e.SteppingForTest(), "the hit ended the step")
	top, depth := stepFrame(t, e, 1)
	require.True(t, top.Native)
	require.Equal(t, 3, depth)

	require.Equal(t, stepAt{Name: "main", Text: `print(len(parts))`, Depth: 2}, stepOver(t, s, src, g))
	heard := e.NativeCallsForTest()
	require.Equal(t, stepAt{Name: "main", Text: `print("done")`, Depth: 2}, stepOver(t, s, src, g))
	require.Greater(t, e.NativeCallsForTest(), heard, "the engine heard of len and print")
	require.Equal(t, "2\n", s.Output())
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "2\ndone\n", s.Output())
}

// A debugger evaluation is not the program: a native function that an expression calls
// does not stop it, or count a hit, and the program's own call does.
func TestNativeBreakpointDoesNotStopDuringAnEvaluation(t *testing.T) {
	src := `
func main() {
	var word = "x"
	print("a", word)
	print(str.to_upper(word))
}
`
	s := bpStart(t, src)
	e := s.Engine()
	first := bpSetAt(t, e, src, `print("a", word)`)
	native, err := e.AddFunctionBreakpoint("str.to_upper")
	require.NoError(t, err)
	require.True(t, native.Verified, native.Message)
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, first.ID)
	top, _ := stepFrame(t, e, 1)

	got, err := e.Evaluate(context.Background(), top.ID, "str.to_upper(word)", debugger.EvalRepl)
	require.NoError(t, err)
	require.Equal(t, `"X"`, got.Value)
	require.Zero(t, bpMustGet(t, e, native.ID).HitCount)

	// The next event is the program's own stop, in its own call.
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopFunctionBreakpoint, 1, native.ID)
	require.Equal(t, 1, bpMustGet(t, e, native.ID).HitCount)
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "a x\nX\n", s.Output())
}

// A native function that the program calls while it is terminated does not stop it, and
// is not counted: nobody would resume the stop. Here it is a deferred call, which runs as
// the error that Terminate injected unwinds main.
func TestNativeBreakpointDoesNotStopWhileTerminating(t *testing.T) {
	src := `
import "dbg"

func main() {
	defer dbg.tick()
	dbg.block()
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp, err := e.AddFunctionBreakpoint("dbg.tick")
	require.NoError(t, err)
	require.True(t, bp.Verified, bp.Message)
	bpRun(t, s)
	s.WaitBlocked(1)

	require.NoError(t, e.Terminate())
	err = s.WaitExit()
	engineRequireTerminated(t, s, err)
	require.Equal(t, int64(1), s.Ticks(), "the deferred call ran")
	require.Zero(t, engineCountStops(s.Events()), "events: %v", s.Events())
	require.Zero(t, bpMustGet(t, e, bp.ID).HitCount)
}
