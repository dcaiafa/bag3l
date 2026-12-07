package debugger_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The rows of the table in spec 8 come first, then its "Details". The tests that
// need more than one coroutine are in step_coroutines_test.go.

// Step into, at statement granularity: the next statement start at any depth. The
// call is entered and the stop is at the first statement of the callee; and when the
// callee returns the stop is in the caller, at a lower depth.
func TestStepIntoStatementEntersACall(t *testing.T) {
	s := stepStopAt(t, stepProgram, "var x = add(1, 2)")
	g := debugger.GranularityStatement

	require.Equal(t, stepAt{Name: "add", Text: "var sum = a + b", Depth: 3},
		stepInto(t, s, stepProgram, g))
	require.Equal(t, stepAt{Name: "add", Text: "return sum", Depth: 3},
		stepInto(t, s, stepProgram, g))
	require.Equal(t, stepAt{Name: "main", Text: `print("x", x)`, Depth: 2},
		stepInto(t, s, stepProgram, g))
	require.Empty(t, s.Output(), "nothing ran but the steps")
}

// Step over, at statement granularity: the next statement start at a depth no greater
// than the starting one, so a call is skipped: it runs, and the stop is at the
// statement after it. When the step has ended the debug trap is clear again: the rest
// of the program runs without a call of OnTrap.
func TestStepOverStatementSkipsACall(t *testing.T) {
	s := stepStopAt(t, stepProgram, "var x = add(1, 2)")
	e := s.Engine()
	g := debugger.GranularityStatement

	require.Equal(t, stepAt{Name: "main", Text: `print("x", x)`, Depth: 2},
		stepOver(t, s, stepProgram, g))
	require.Empty(t, s.Output(), "add ran, and the print after it did not")
	require.Equal(t, stepAt{Name: "main", Text: `print("end")`, Depth: 2},
		stepOver(t, s, stepProgram, g))
	require.Equal(t, "x 3\n", s.Output())

	traps := e.TrapsForTest()
	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, traps, e.TrapsForTest(), "OnTrap is not called once the step has ended")
	require.Equal(t, "x 3\nend\n", s.Output())
	require.Equal(t, 3, engineCountStops(s.Events()), "the breakpoint and the two steps: %v", s.Events())
}

// Step out: the stepping coroutine's depth drops below the starting depth, and the
// stop is at the instruction after the call, in the middle of the statement that made
// it, which has not finished.
func TestStepOutStopsAfterTheCall(t *testing.T) {
	s := stepStopAt(t, stepProgram, "var sum = a + b")

	at := stepOut(t, s, stepProgram)
	require.Equal(t, stepAt{Name: "main", Text: "var x = add(1, 2)", Depth: 2, Mid: true}, at)
	f, _ := stepFrame(t, s.Engine(), 1)
	require.Equal(t, bpCallIPs(s.FnNamed("main"))[0]+1, f.IP, "the instruction after the call")
	require.Empty(t, s.Output())

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "x 3\nend\n", s.Output())
}

// stepToCall stops the program at the first instruction of `var x = add(1, 2)`, and
// steps it one instruction at a time (into) until the call is the next instruction
// to execute. It returns the session and the ip of the call. From the breakpoint stop
// the instruction the breakpoint is on runs, and every step moves on by exactly one.
func stepToCall(t *testing.T) (*dbgtest.Session, int) {
	t.Helper()
	s := stepStopAt(t, stepProgram, "var x = add(1, 2)")
	call := bpCallIPs(s.FnNamed("main"))[0]
	f, _ := stepFrame(t, s.Engine(), 1)
	for ip := f.IP; ip < call; ip++ {
		at := stepInto(t, s, stepProgram, debugger.GranularityInstruction)
		f, _ = stepFrame(t, s.Engine(), 1)
		require.Equal(t, ip+1, f.IP)
		require.Equal(t, "main", at.Name)
	}
	return s, call
}

// Step instruction (into): after one instruction, and the call is entered: the stop is
// at the first instruction of the callee, which has not run its prologue.
func TestStepInstructionIntoEntersACall(t *testing.T) {
	s, _ := stepToCall(t)

	at := stepInto(t, s, stepProgram, debugger.GranularityInstruction)
	f, _ := stepFrame(t, s.Engine(), 1)
	require.Equal(t, stepAt{Name: "add", Text: "func add(a, b) {", Depth: 3, Mid: true}, at)
	require.Equal(t, 0, f.IP)
}

// Step instruction (over): the next instruction at a depth no greater than the
// starting one: the call runs, and the stop is at the instruction after it.
func TestStepInstructionOverSkipsACall(t *testing.T) {
	s, call := stepToCall(t)

	at := stepOver(t, s, stepProgram, debugger.GranularityInstruction)
	f, _ := stepFrame(t, s.Engine(), 1)
	require.Equal(t, stepAt{Name: "main", Text: "var x = add(1, 2)", Depth: 2, Mid: true}, at)
	require.Equal(t, call+1, f.IP)
}

// Line granularity additionally requires another line at the starting depth (a deeper or
// a shallower frame stops a step whatever its line); statement granularity stops at the
// next statement start even on the same line. Two statements share a line: statement
// granularity stops at the second, and line granularity skips it, whether the step goes
// over or into (the call on the line is not in the way: the statement of the callee is
// on another line).
func TestStepLineAndStatementGranularity(t *testing.T) {
	src := `
func inc(n) {
	return n + 1
}

func main() {
	var x = 0
	x = inc(x); x = inc(x)
	print(x)
}
`
	const twice = "x = inc(x); x = inc(x)"
	_, secondCol := bpPosOf(t, src, "x = inc(x)\n")

	tests := []struct {
		name string
		into bool
		g    debugger.StepGranularity
		want stepAt
		col  int // The column the stop is at, when it is the point of the case.
	}{
		{"over, statement", false, debugger.GranularityStatement,
			stepAt{Name: "main", Text: twice, Depth: 2}, secondCol},
		{"over, line", false, debugger.GranularityLine,
			stepAt{Name: "main", Text: "print(x)", Depth: 2}, 0},
		{"into, statement", true, debugger.GranularityStatement,
			stepAt{Name: "inc", Text: "return n + 1", Depth: 3}, 0},
		{"into, line", true, debugger.GranularityLine,
			stepAt{Name: "inc", Text: "return n + 1", Depth: 3}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := stepStopAt(t, src, twice)
			first, _ := stepFrame(t, s.Engine(), 1)
			require.Less(t, first.Col, secondCol, "the breakpoint is on the first statement of the line")

			var got stepAt
			if tt.into {
				got = stepInto(t, s, src, tt.g)
			} else {
				got = stepOver(t, s, src, tt.g)
			}
			require.Equal(t, tt.want, got)
			if tt.col != 0 {
				f, _ := stepFrame(t, s.Engine(), 1)
				require.Equal(t, tt.col, f.Col)
			}
		})
	}
}

// Stepping never stops inside a native function. Step into a call that calls back into
// Bag3l code (a pipeline stage that is a lambda) stops at the first statement of the
// callback, which runs under the frames of the native functions that call it; step over
// skips the callback.
func TestStepIntoAndOverANativeCallback(t *testing.T) {
	src := `
func main() {
	var xs = [1, 2]
	xs | map(func(v) {
		return v * 10
	}) | print_iter
	print("after")
}
`
	const pipeline = "xs | map(func(v) {"

	t.Run("into", func(t *testing.T) {
		s := stepStopAt(t, src, pipeline)
		// The frames are the program, main, print_iter, the iterator of map, and the lambda.
		require.Equal(t, stepAt{Name: "<lambda>", Text: "return v * 10", Depth: 5},
			stepInto(t, s, src, debugger.GranularityStatement))
		require.Empty(t, s.Output(), "the first element has not been printed yet")
	})

	t.Run("over", func(t *testing.T) {
		s := stepStopAt(t, src, pipeline)
		require.Equal(t, stepAt{Name: "main", Text: `print("after")`, Depth: 2},
			stepOver(t, s, src, debugger.GranularityStatement))
		require.Equal(t, "10\n20\n", s.Output(), "the callback ran, twice")
	})

	// A step out of the callback returns to a native function, which calls it again
	// for the next element: that does not end the step, which ends after the native
	// functions have returned, and has no $ret, since the callback's caller is not
	// the frame it stops in.
	t.Run("out", func(t *testing.T) {
		s := stepStopAt(t, src, pipeline)
		stepInto(t, s, src, debugger.GranularityStatement)
		require.Equal(t, stepAt{Name: "main", Text: `print("after")`, Depth: 2}, stepOut(t, s, src))
		require.Equal(t, "10\n20\n", s.Output())
		require.NotContains(t, varsNames(stepLocals(t, s.Engine(), 1)), "$ret")
	})
}

// A step out ends only in a frame that was below the stepping frame when it began. The
// lambda of the next stage of a pipeline is called by another native function, at a lower
// depth than the callback that the step leaves, and is a frame that was not there: it does
// not end the step. The stop is in the caller, main, after the whole pipeline, as it is
// with one native function, and has no $ret. A breakpoint still ends the step.
func TestStepOutThroughChainedNativeFunctions(t *testing.T) {
	src := `
func double(x) {
	return x * 2
}

func main() {
	var xs = [1, 2, 3]
	var ys = xs | map(double) | filter(func(v) { return v > 2 }) | list.into
	print(ys)
}
`
	const pipeline = "var ys = xs | map(double) | filter(func(v) { return v > 2 }) | list.into"

	t.Run("the caller", func(t *testing.T) {
		s := stepStopAt(t, src, "return x * 2")
		require.Equal(t, stepAt{Name: "main", Text: pipeline, Depth: 2, Mid: true}, stepOut(t, s, src))
		require.NotContains(t, varsNames(stepLocals(t, s.Engine(), 1)), "$ret")
		require.Empty(t, s.Output(), "the pipeline ran, and the print after it did not")

		bpContinue(t, s)
		require.NoError(t, s.WaitExit())
		require.Equal(t, "[4 6]\n", s.Output())
	})

	t.Run("a breakpoint", func(t *testing.T) {
		s := bpStart(t, src)
		bp := bpSetAt(t, s.Engine(), src, "return x * 2")
		bpRun(t, s)
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)

		require.NoError(t, s.Engine().StepOut(1, debugger.GranularityStatement))
		dbgtest.Expect[debugger.Continued](s)
		bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID) // The next element.
		require.Equal(t, "2", varsValues(stepLocals(t, s.Engine(), 1))["x"], "the second call of double")
	})
}

// A step into at line granularity stops at a statement start in a deeper frame whatever
// its line, as the table of spec 8 says ("at any depth"): the lambda of a pipeline stage
// that is written on the line of the pipeline is entered, where the line rule would pass
// it over. What it passes over is a statement at the starting depth on the starting
// line: from inside the lambda, the next calls of it, which the native map makes. A step
// over never enters the callback, and statement granularity stops at each call.
func TestStepIntoAOneLineLambdaAtLineGranularity(t *testing.T) {
	src := `
func main() {
	var xs = [1, 2, 3]
	xs | map(func(x) { return x + 1 }) | print_iter
	print("after")
}
`
	const pipeline = "xs | map(func(x) { return x + 1 }) | print_iter"
	line, statement := debugger.GranularityLine, debugger.GranularityStatement
	// The frames of the lambda are the program, main, print_iter, the iterator of map, and it.
	inLambda := stepAt{Name: "<lambda>", Text: pipeline, Depth: 5}
	inMain := stepAt{Name: "main", Text: `print("after")`, Depth: 2}

	t.Run("into", func(t *testing.T) {
		s := stepStopAt(t, src, pipeline)
		require.Equal(t, inLambda, stepInto(t, s, src, line))
		require.Empty(t, s.Output(), "the first element has not been printed yet")

		// From inside the lambda the next calls of it are on the starting line, at the
		// starting depth: passed over. The step ends in main, after the pipeline.
		require.Equal(t, inMain, stepInto(t, s, src, line))
		require.Equal(t, "2\n3\n4\n", s.Output())
	})

	t.Run("into, statement", func(t *testing.T) {
		s := stepStopAt(t, src, pipeline)
		require.Equal(t, inLambda, stepInto(t, s, src, statement))
		require.Equal(t, inLambda, stepInto(t, s, src, statement), "the next call of the lambda")
	})

	t.Run("over", func(t *testing.T) {
		s := stepStopAt(t, src, pipeline)
		require.Equal(t, inMain, stepOver(t, s, src, line))
		require.Equal(t, "2\n3\n4\n", s.Output(), "the callback ran, three times")
	})
}

// A step over a `for` header skips the generator body, which runs at a greater depth
// each time the loop asks for the next value; a step into stops in the body, at the
// first statement start after the point where it goes on, which for the first resume
// is not its first instruction (the prologue has no position).
func TestStepOverAndIntoAGeneratorHeader(t *testing.T) {
	src := `
func gen(n) {
	var k = 0
	while k < n {
		yield k * 10
		k = k + 1
	}
}

func main() {
	for v in gen(2) {
		print(v)
	}
	print("done")
}
`
	const header = "for v in gen(2) {"
	g := debugger.GranularityStatement

	t.Run("over", func(t *testing.T) {
		s := stepStopAt(t, src, header)
		require.Equal(t, stepAt{Name: "main", Text: "print(v)", Depth: 2},
			stepOver(t, s, src, g))
		require.Empty(t, s.Output(), "the body ran to its first yield, inside the step")
	})

	t.Run("into", func(t *testing.T) {
		s := stepStopAt(t, src, header)
		// The frames of the body are the program, main, next, and the body.
		want := []stepAt{
			{Name: "gen (iterator)", Text: "var k = 0", Depth: 4},
			{Name: "gen (iterator)", Text: "while k < n {", Depth: 4},
			{Name: "gen (iterator)", Text: "yield k * 10", Depth: 4},
			{Name: "main", Text: "print(v)", Depth: 2},
			{Name: "main", Text: header, Depth: 2},
			{Name: "gen (iterator)", Text: "k = k + 1", Depth: 4},
		}
		for i, w := range want {
			require.Equal(t, w, stepInto(t, s, src, g), "step %d", i+1)
		}
	})
}

// A step over a recursive call stays at its depth: the same statements run in the
// deeper frames, and are not the next statement of the frame that steps.
func TestStepOverRecursionStaysInTheFrame(t *testing.T) {
	src := `
func fact(n) {
	if n <= 1 {
		return 1
	}
	var r = n * fact(n - 1)
	return r
}

func main() {
	print(fact(3))
}
`
	s := stepStopAt(t, src, "if n <= 1 {")
	e := s.Engine()
	g := debugger.GranularityStatement

	require.Equal(t, stepAt{Name: "fact", Text: "var r = n * fact(n - 1)", Depth: 3},
		stepOver(t, s, src, g))
	require.Equal(t, "3", varsValues(stepLocals(t, e, 1))["n"])

	require.Equal(t, stepAt{Name: "fact", Text: "return r", Depth: 3},
		stepOver(t, s, src, g))
	locals := varsValues(stepLocals(t, e, 1))
	require.Equal(t, "3", locals["n"], "the frame of the first call, and not of one it made")
	require.Equal(t, "6", locals["r"], "the recursive calls ran")
}

// A step from a breakpoint does not hit it again, and a step that ends on a statement
// with a breakpoint is reported as the step, which got there first, without counting
// a hit. Continuing from there does not hit the breakpoint again either.
func TestStepFromABreakpointDoesNotHitItAgain(t *testing.T) {
	src := `
import "dbg"

func main() {
	var i = 0
	while i < 3 {
		dbg.tick()
		i = i + 1
	}
	print("done")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, "dbg.tick()")
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount)

	// One instruction: the stop is after the instruction the breakpoint is on, in the
	// same statement.
	require.Equal(t, stepAt{Name: "main", Text: "dbg.tick()", Depth: 2, Mid: true},
		stepInto(t, s, src, debugger.GranularityInstruction))
	require.Equal(t, int64(0), s.Ticks(), "the call has not executed yet")

	g := debugger.GranularityStatement
	require.Equal(t, stepAt{Name: "main", Text: "i = i + 1", Depth: 2}, stepOver(t, s, src, g))
	require.Equal(t, int64(1), s.Ticks())
	require.Equal(t, stepAt{Name: "main", Text: "while i < 3 {", Depth: 2}, stepOver(t, s, src, g))

	// The program is at the breakpoint again, and the step is what stops it there.
	require.Equal(t, stepAt{Name: "main", Text: "dbg.tick()", Depth: 2}, stepOver(t, s, src, g))
	require.Equal(t, 1, bpMustGet(t, e, bp.ID).HitCount, "the step got there first, and the hit is not counted")

	// Resuming from that stop executes the statement and goes on to the next hit.
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, int64(2), s.Ticks(), "the statement ran once, and the breakpoint did not stop it")
	require.Equal(t, 2, bpMustGet(t, e, bp.ID).HitCount)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "done\n", s.Output())
}

// $ret is the values the callee returned, a list at the top of the Locals scope of the
// frame the step out stopped in, until the program runs again. A function that returns
// nothing has none.
func TestStepOutReportsTheReturnedValues(t *testing.T) {
	src := `
func one() {
	return 42
}

func two() {
	return "a", 7
}

func none() {
	var z = 1
}

func main() {
	var x = one()
	var a, b = two()
	none()
	print(x, a, b)
}
`
	s := bpStart(t, src)
	e := s.Engine()
	inOne := bpSetAt(t, e, src, "return 42")
	inTwo := bpSetAt(t, e, src, `return "a", 7`)
	inNone := bpSetAt(t, e, src, "var z = 1")
	bpRun(t, s)

	// A single value.
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inOne.ID)
	stepOut(t, s, src)
	locals := stepLocals(t, e, 1)
	ret := locals[0]
	require.Equal(t, "$ret", ret.Name, "at the top of the scope")
	require.Equal(t, "list(1) [42]", ret.Value)
	require.Equal(t, "$ret", ret.EvaluateName)
	require.True(t, ret.ReadOnly)
	require.Equal(t, 1, ret.IndexedCount)
	first, err := e.Children(ret.Handle, 0, 0)
	require.NoError(t, err)
	require.Len(t, first, 1)
	require.Equal(t, "[0]", first[0].Name)
	require.Equal(t, "42", first[0].Value)
	require.Equal(t, "$ret[0]", first[0].EvaluateName)

	// It is gone when the program has run again.
	stepOver(t, s, src, debugger.GranularityStatement)
	require.NotContains(t, varsNames(stepLocals(t, e, 1)), "$ret")

	// Several values.
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inTwo.ID)
	stepOut(t, s, src)
	ret = stepLocals(t, e, 1)[0]
	require.Equal(t, "$ret", ret.Name)
	require.Equal(t, `list(2) ["a", 7]`, ret.Value)
	pair, err := e.Children(ret.Handle, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{`"a"`, "7"}, []string{pair[0].Value, pair[1].Value})
	require.Equal(t, []string{"$ret[0]", "$ret[1]"}, []string{pair[0].EvaluateName, pair[1].EvaluateName})

	// The stop of a breakpoint, after that, is not a step out's: no $ret.
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inNone.ID)
	require.NotContains(t, varsNames(stepLocals(t, e, 1)), "$ret")

	// None.
	stepOut(t, s, src)
	require.NotContains(t, varsNames(stepLocals(t, e, 1)), "$ret")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "42 a 7\n", s.Output())
}

// A step out that begins before the instruction that returns reports $ret as well: the
// hook is not asked for that instruction again once the program has stopped before it,
// so the values are read when the step is armed. The stop is before the return by an
// instruction breakpoint, a patched site, and by steps of one instruction, a trap.
func TestStepOutFromTheReturnInstructionReportsTheReturnedValues(t *testing.T) {
	tests := []struct {
		name string
		stop func(t *testing.T, s *dbgtest.Session, ret int)
	}{
		{"instruction breakpoint", func(t *testing.T, s *dbgtest.Session, ret int) {
			e := s.Engine()
			addr, err := e.Index().Addr(s.FnNamed("add"), ret)
			require.NoError(t, err)
			set, err := e.SetInstructionBreakpoints([]uint64{addr})
			require.NoError(t, err)
			require.True(t, set[0].Verified, set[0].Message)
			bpRun(t, s)
			bpExpectStopped(t, s, debugger.StopInstructionBreakpoint, 1, set[0].ID)
		}},
		{"step instruction", func(t *testing.T, s *dbgtest.Session, ret int) {
			e := s.Engine()
			bp := bpSetAt(t, e, stepProgram, "return sum")
			bpRun(t, s)
			bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
			require.NoError(t, e.DeleteBreakpoints(bp.ID))
			for {
				f, _ := stepFrame(t, e, 1)
				if f.IP == ret {
					return
				}
				stepInto(t, s, stepProgram, debugger.GranularityInstruction)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := bpStart(t, stepProgram)
			ret := -1
			for ip, in := range s.FnNamed("add").Instrs() { // Before a breakpoint patches it.
				if in.Op() == vm.OpRet {
					ret = ip
					break
				}
			}
			require.NotEqual(t, -1, ret, "add has a return instruction")

			tt.stop(t, s, ret)
			f, _ := stepFrame(t, s.Engine(), 1)
			require.Equal(t, ret, f.IP, "the stop is before the return")

			require.Equal(t, stepAt{Name: "main", Text: "var x = add(1, 2)", Depth: 2, Mid: true},
				stepOut(t, s, stepProgram))
			locals := stepLocals(t, s.Engine(), 1)
			require.Equal(t, []string{"$ret"}, varsNames(locals), "main has no variable of its own yet")
			require.Equal(t, "list(1) [3]", locals[0].Value)

			bpContinue(t, s)
			require.NoError(t, s.WaitExit())
			require.Equal(t, "x 3\nend\n", s.Output())
		})
	}
}

// $ret is read-only, and so are its elements: they are slots of the list that the
// debugger made of the returned values, and writing one is refused with the engine's
// read-only error. What an element holds is the program's own, and can be assigned.
func TestStepOutReturnedValuesAreReadOnly(t *testing.T) {
	src := `
func pair() {
	return [1, 2], 7
}

func main() {
	var a, b = pair()
	print(a, b)
}
`
	s := stepStopAt(t, src, "return [1, 2], 7")
	e := s.Engine()
	stepOut(t, s, src)

	ret := stepLocals(t, e, 1)[0]
	require.Equal(t, "$ret", ret.Name)
	items, err := e.Children(ret.Handle, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"[0]", "[1]"}, varsNames(items))
	for _, item := range items {
		require.True(t, item.ReadOnly, item.Name)
	}

	for _, name := range []string{"[0]", "[1]"} {
		_, err = e.SetChild(ret.Handle, name, varsInt(99))
		require.ErrorIs(t, err, debugger.ErrReadOnly, name)
	}
	_, err = e.SetChild(ret.Handle, "[x]", varsInt(99))
	require.ErrorIs(t, err, debugger.ErrNoSuchChild)
	require.Equal(t, "list(2) [list(2), 7]", stepLocals(t, e, 1)[0].Value, "nothing was written")

	inner, err := e.Children(items[0].Handle, 0, 0)
	require.NoError(t, err)
	require.False(t, inner[0].ReadOnly, "the list that was returned is the program's")
	_, err = e.SetChild(items[0].Handle, "[0]", varsInt(10))
	require.NoError(t, err)

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "[10 2] 7\n", s.Output())
}
