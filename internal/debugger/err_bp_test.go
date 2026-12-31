package debugger_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The tests of the error breakpoints run programs that raise errors with the filters of
// the engine on, and look at the stops. They share the helpers of the data view tests
// (vars*, step*) and of the breakpoint tests (bp*). The helpers of this file start with
// errbp.

// errbpAll is every filter.
var errbpAll = []debugger.ErrorFilter{
	debugger.FilterRuntime, debugger.FilterUncaught, debugger.FilterThrow,
}

// errbpNatives are the natives that the programs use: dbg.fail returns an error with a
// type, as a native function that fails in a way that a program can catch does,
// dbg.fault returns a plain error, as one that is used wrongly does (a fault), and
// dbg.call calls its argument, as one that calls back into the program does.
func errbpNatives() []dbgtest.Option {
	fail := dbgtest.WithNative("fail", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		return nil, vm.WrapError(nil, errors.New("native failure"), nil)
	})
	fault := dbgtest.WithNative("fault", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		return nil, errors.New("native fault")
	})
	call := dbgtest.WithNative("call", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		return m.Call(args[0], nil, nret)
	})
	return []dbgtest.Option{fail, fault, call}
}

// errbpStart runs src, which may import "dbg", with the filters on from before its first
// instruction, and with the stop at its entry if entry is set.
func errbpStart(t *testing.T, src string, entry bool, filters ...debugger.ErrorFilter) *dbgtest.Session {
	t.Helper()
	s := dbgtest.New(t, src, append(errbpNatives(), dbgtest.WaitForStart())...)
	require.NoError(t, s.Engine().SetErrorFilters(filters...))
	require.NoError(t, s.Engine().Start(debugger.StartOptions{StopOnEntry: entry}))
	return s
}

// errbpNextStop returns the next Stopped event, which must come before the program ends.
func errbpNextStop(t *testing.T, s *dbgtest.Session) debugger.Stopped {
	t.Helper()
	for {
		switch ev := s.NextEvent(0).(type) {
		case debugger.Stopped:
			return ev
		case debugger.CoroutineStarted, debugger.CoroutineExited, debugger.Continued:
		default:
			t.Fatalf("the program ended without stopping: %v", ev)
		}
	}
}

// errbpRequireInfo checks that the stop is a stop at an error that the arguments
// describe.
func errbpRequireInfo(
	t *testing.T,
	stop debugger.Stopped,
	filter debugger.ErrorFilter,
	message string,
	recoverable, willBeCaught bool,
) {
	t.Helper()
	require.Equal(t, debugger.StopException, stop.Reason)
	require.Empty(t, stop.HitBreakpointIDs)
	require.NotNil(t, stop.Error)
	require.Equal(t, filter, stop.Error.Filter)
	require.Equal(t, message, stop.Error.Message)
	require.Equal(t, recoverable, stop.Error.Recoverable)
	require.Equal(t, willBeCaught, stop.Error.WillBeCaught)
}

// errbpEnd waits for the program to end, and returns what it printed and the text of the
// error it ended with.
func errbpEnd(t *testing.T, s *dbgtest.Session) (output, errText string) {
	t.Helper()
	err := s.WaitExit()
	if err != nil {
		errText = err.Error()
	}
	return s.Output(), errText
}

// errbpFrame returns the frame of the coroutine at the index.
func errbpFrame(t *testing.T, e *debugger.Engine, co uint32, index int) debugger.Frame {
	t.Helper()
	frames, _, err := e.Frames(co, 0, 0)
	require.NoError(t, err)
	require.Less(t, index, len(frames))
	return frames[index]
}

// errbpEval evaluates text in the frame as the user's expression.
func errbpEval(e *debugger.Engine, frame debugger.Frame, text string) (debugger.Variable, error) {
	return e.Evaluate(context.Background(), frame.ID, text, debugger.EvalRepl)
}

// errbpCase is a program that raises one error, and what each filter makes of it.
type errbpCase struct {
	name string
	src  string

	// top is the innermost frame at the stop, and the others describe the error.
	top          string
	message      string
	recoverable  bool
	willBeCaught bool

	// stops are the filters that stop the program when each is the only one on, and
	// all is the one that stops it when all three are on.
	stops []debugger.ErrorFilter
	all   debugger.ErrorFilter
}

// errbpRun is a run of the program of a case: the filters that are on, and the one that
// is to stop the program, 0 if none.
type errbpRun struct {
	name string
	on   []debugger.ErrorFilter
	stop debugger.ErrorFilter
}

// runs returns the runs of the case: no filter on, each alone, and all of them.
func (c errbpCase) runs() []errbpRun {
	runs := []errbpRun{{name: "none"}}
	for _, f := range errbpAll {
		run := errbpRun{name: f.String(), on: []debugger.ErrorFilter{f}}
		if slices.Contains(c.stops, f) {
			run.stop = f
		}
		runs = append(runs, run)
	}
	return append(runs, errbpRun{name: "all", on: errbpAll, stop: c.all})
}

// The filters, each on and off, for the errors of the language: a throw that is caught
// and one that is not, a fault that cannot be caught, an error that a native function
// returns inside a try (with a type, which the try catches, and a plain one, a fault,
// which it does not), and a throw in the callback of a native function, which a try
// outside the native function catches or does not. What the program does after the stop
// is what it does with no filter on.
func TestErrorFilterMatrix(t *testing.T) {
	cases := []errbpCase{
		{
			name: "caught throw",
			src: `
func main() {
	try {
		throw "boom"
	} catch e {
		print("caught", e.message)
	}
	print("after")
}
`,
			top: "main", message: "boom", recoverable: true, willBeCaught: true,
			stops: []debugger.ErrorFilter{debugger.FilterThrow}, all: debugger.FilterThrow,
		},
		{
			name: "caught throw of an error that a type created",
			src: `
import "error"

var ParseError = error.new("failed to parse")

func main() {
	try {
		throw ParseError("string is empty")
	} catch e {
		print("caught", e.message)
	}
	print("after")
}
`,
			top: "main", message: "failed to parse: string is empty", recoverable: true, willBeCaught: true,
			stops: []debugger.ErrorFilter{debugger.FilterThrow}, all: debugger.FilterThrow,
		},
		{
			name: "uncaught throw",
			src: `
func main() {
	print("before")
	throw "boom"
}
`,
			top: "main", message: "boom", recoverable: true,
			stops: []debugger.ErrorFilter{debugger.FilterUncaught, debugger.FilterThrow},
			all:   debugger.FilterUncaught,
		},
		{
			name: "divide by zero",
			src: `
func main() {
	var a = 1
	var b = 0
	print(a / b)
}
`,
			top: "main", message: "divide by zero",
			stops: []debugger.ErrorFilter{debugger.FilterRuntime}, all: debugger.FilterRuntime,
		},
		{
			name: "native error inside try",
			src: `
import "dbg"

func main() {
	try {
		dbg.fail()
	} catch e {
		print("caught", e.message)
	}
}
`,
			top: "dbg.fail", message: "native failure", recoverable: true, willBeCaught: true,
			stops: []debugger.ErrorFilter{debugger.FilterThrow}, all: debugger.FilterThrow,
		},
		{
			name: "native fault inside try",
			src: `
import "dbg"

func main() {
	try {
		dbg.fault()
	} catch e {
		print("caught", e.message)
	}
}
`,
			top: "dbg.fault", message: "native fault",
			stops: []debugger.ErrorFilter{debugger.FilterRuntime}, all: debugger.FilterRuntime,
		},
		{
			name: "throw in a native callback",
			src: `
import "dbg"

func main() {
	dbg.call(func() { throw "boom" })
}
`,
			top: "<lambda>", message: "boom", recoverable: true,
			stops: []debugger.ErrorFilter{debugger.FilterUncaught, debugger.FilterThrow},
			all:   debugger.FilterUncaught,
		},
		{
			name: "throw in a native callback inside try",
			src: `
import "dbg"

func main() {
	try {
		dbg.call(func() { throw "boom" })
	} catch e {
		print("caught", e.message)
	}
}
`,
			top: "<lambda>", message: "boom", recoverable: true, willBeCaught: true,
			stops: []debugger.ErrorFilter{debugger.FilterThrow}, all: debugger.FilterThrow,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: c.src}, errbpNatives()...)

			// What the program does by itself.
			plain := dbgtest.NewProgram(t, prog)
			wantOutput, wantErr := errbpEnd(t, plain)
			require.Zero(t, engineCountStops(plain.Events()))

			for _, run := range c.runs() {
				t.Run(run.name, func(t *testing.T) {
					s := dbgtest.NewProgram(t, prog, dbgtest.WaitForStart())
					e := s.Engine()
					require.NoError(t, e.SetErrorFilters(run.on...))
					require.NoError(t, e.Start(debugger.StartOptions{}))

					wantStops := 0
					if run.stop != 0 {
						wantStops = 1
						stop := errbpNextStop(t, s)
						require.Equal(t, uint32(1), stop.CoroutineID)
						errbpRequireInfo(t, stop, run.stop, c.message, c.recoverable, c.willBeCaught)

						cur, ok := e.CurrentStop()
						require.True(t, ok)
						require.Equal(t, stop.Info(), cur)
						require.Equal(t, c.top, errbpFrame(t, e, 1, 0).Name, "the raise site is the innermost frame")

						require.NoError(t, e.Continue())
					}

					output, errText := errbpEnd(t, s)
					require.Equal(t, wantOutput, output, "the program does what it does with no filter on")
					require.Equal(t, wantErr, errText)
					require.Equal(t, wantStops, engineCountStops(s.Events()))
				})
			}
		})
	}
}

// The stop is at the raise site: the failing frame is the innermost, at the statement
// that raised the error, and its parameters and locals are readable, with $error at
// the top of the Locals scope. $error is the error, whose children are its message
// and the raise-site stack, and is read-only. It is there until the program runs
// again.
func TestErrorStopLocalsAndDollarError(t *testing.T) {
	const src = `
func fail(n) {
	var local = n * 2
	throw "boom"
}

func main() {
	var x = 1
	try {
		fail(21)
	} catch e {
		print("caught", e.message)
	}
	print("after", x)
}
`
	s := errbpStart(t, src, false, debugger.FilterThrow)
	e := s.Engine()
	stop := errbpNextStop(t, s)
	errbpRequireInfo(t, stop, debugger.FilterThrow, "boom", true, true)
	bp := bpSetAt(t, e, src, `print("after", x)`)

	frames, _, err := e.Frames(1, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"fail", "main", "<program>"}, varsFrameNames(frames))
	require.Equal(t, engineLineOf(t, src, `throw "boom"`), frames[0].Line)
	require.Equal(t, engineLineOf(t, src, "fail(21)"), frames[1].Line)

	locals := stepLocals(t, e, 1)
	require.Equal(t, []string{"$error", "n", "local"}, varsNames(locals))
	require.Equal(t, map[string]string{"$error": "boom", "n": "21", "local": "42"}, varsValues(locals))
	dollarError := locals[0]
	require.Equal(t, "error.Error", dollarError.Type)
	require.True(t, dollarError.ReadOnly)
	children, err := e.Children(dollarError.Handle, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"message", "stack"}, varsNames(children))
	require.Equal(t, `"boom"`, varsFind(t, children, "message").Value)
	require.Equal(t, "stack(3)", varsFind(t, children, "stack").Value)

	v, err := errbpEval(e, frames[0], "$error.message")
	require.NoError(t, err)
	require.Equal(t, `"boom"`, v.Value)
	v, err = errbpEval(e, frames[0], `f"{$error.message} {n}"`)
	require.NoError(t, err)
	require.Equal(t, `"boom 21"`, v.Value)
	v, err = errbpEval(e, frames[0], "type_of($error)")
	require.NoError(t, err)
	require.Equal(t, "error.Error", v.Value)
	_, err = errbpEval(e, frames[0], "$error.type")
	require.ErrorContains(t, err, `error.Error does not have field "type": the type of an error e is type_of(e)`)
	completions, err := e.Complete(context.Background(), frames[0].ID, "$error.", len("$error."))
	require.NoError(t, err)
	require.Equal(t, []string{"data", "message"}, completionNames(completions))
	require.Error(t, e.Assign(context.Background(), frames[0].ID, "$error", "1"), "$error is read-only")
	_, err = errbpEval(e, frames[1], "$error")
	require.Error(t, err, "only the frame of the failing call has it")

	// The next stop does not have it.
	bpContinue(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, []string{"x"}, varsNames(stepLocals(t, e, 1)))
	_, err = errbpEval(e, errbpFrame(t, e, 1, 0), "$error")
	require.Error(t, err)
}

// errbpLocals returns the variables of the Locals scope of the frame.
func errbpLocals(t *testing.T, e *debugger.Engine, frame debugger.Frame) []debugger.Variable {
	t.Helper()
	scopes, err := e.Scopes(frame.ID)
	require.NoError(t, err)
	require.Equal(t, debugger.ScopeLocals, scopes[0].Kind)
	vars, err := e.Children(scopes[0].Handle, 0, 0)
	require.NoError(t, err)
	return vars
}

// When a native function raises the error its frame is the innermost, still on the
// stack, with the function of Bag3l that called it right below. $error is evaluable in
// both, and listed in the Locals scope of the one that has one; no other frame has it.
func TestErrorStopInNativeFunction(t *testing.T) {
	s := errbpStart(t, `
import "dbg"

func main() {
	var x = 7
	try {
		dbg.fail()
	} catch e {
		print("caught", e.message)
	}
}
`, false, debugger.FilterThrow)
	e := s.Engine()
	stop := errbpNextStop(t, s)
	errbpRequireInfo(t, stop, debugger.FilterThrow, "native failure", true, true)

	frames, _, err := e.Frames(1, 0, 0)
	require.NoError(t, err)
	require.Equal(t, []string{"dbg.fail", "main", "<program>"}, varsFrameNames(frames))
	require.True(t, frames[0].Native)

	for _, f := range frames[:2] {
		v, err := errbpEval(e, f, "$error.message")
		require.NoError(t, err, f.Name)
		require.Equal(t, `"native failure"`, v.Value, f.Name)
	}
	_, err = errbpEval(e, frames[2], "$error")
	require.Error(t, err)

	locals := errbpLocals(t, e, frames[1])
	require.Equal(t, []string{"$error", "x"}, varsNames(locals))
	require.Equal(t, "native failure", locals[0].Value)
}

// Continuing from an error stop lets the program go on as it would have without the
// debugger: the catch block of the first error runs, the defers of the second run as it
// unwinds, and the program ends with it.
func TestErrorStopContinueRunsCatchAndDefers(t *testing.T) {
	const src = `
func cleanup() {
	print("cleanup")
}

func work() {
	defer cleanup()
	try {
		throw "first"
	} catch e {
		print("caught", e.message)
	}
	print("after catch")
	throw "second"
}

func main() {
	defer print("main done")
	work()
}
`
	plain := dbgtest.New(t, src)
	wantOutput, wantErr := errbpEnd(t, plain)
	require.Equal(t, "caught first\nafter catch\ncleanup\nmain done\n", wantOutput)
	require.Contains(t, wantErr, "second")

	s := errbpStart(t, src, false, debugger.FilterThrow, debugger.FilterUncaught)
	e := s.Engine()

	stop := errbpNextStop(t, s)
	errbpRequireInfo(t, stop, debugger.FilterThrow, "first", true, true)
	require.Empty(t, s.Output(), "nothing has unwound yet")
	require.NoError(t, e.Continue())

	stop = errbpNextStop(t, s)
	errbpRequireInfo(t, stop, debugger.FilterUncaught, "second", true, false)
	require.Equal(t, "caught first\nafter catch\n", s.Output(), "the catch block ran, the defers have not")
	require.NoError(t, e.Continue())

	output, errText := errbpEnd(t, s)
	require.Equal(t, wantOutput, output)
	require.Equal(t, wantErr, errText)
}

// An error that an expression of the debugger raises does not stop the program, not for
// the fault, not for the error thrown and not caught, and not for the one that is
// caught inside the expression: the expression fails or returns, and the program is
// stopped where it was.
func TestErrorsInEvaluationsDoNotStop(t *testing.T) {
	s := errbpStart(t, `
func main() {
	print("done")
}
`, true, errbpAll...)
	e := s.Engine()
	stop := errbpNextStop(t, s)
	require.Equal(t, debugger.StopEntry, stop.Reason)
	frame := errbpFrame(t, e, stop.CoroutineID, 0)

	var rerr *vm.RuntimeError
	_, err := errbpEval(e, frame, "1 / 0")
	require.ErrorAs(t, err, &rerr)
	require.Equal(t, "divide by zero", rerr.Message())
	_, err = errbpEval(e, frame, `(func() { throw "inside" })()`)
	require.ErrorAs(t, err, &rerr)
	require.Equal(t, "inside", rerr.Message())
	v, err := errbpEval(e, frame, `(func() { try { throw "inner" } catch e { return 5 } })()`)
	require.NoError(t, err)
	require.Equal(t, "5", v.Value)

	cur, ok := e.CurrentStop()
	require.True(t, ok)
	require.Equal(t, debugger.StopEntry, cur.Reason, "the program is stopped where it was")
	require.NoError(t, e.Continue())
	output, errText := errbpEnd(t, s)
	require.Equal(t, "done\n", output)
	require.Empty(t, errText)
	require.Equal(t, 1, engineCountStops(s.Events()), "the entry stop is the only one")
}

// Errors that are not raised by the program do not stop it, and an error is judged once:
// the termination of the program, in the places it is delivered; an error that is
// injected from outside; and the rethrow of an error that stopped the program already.
func TestErrorStopIgnoresTerminationAndRethrow(t *testing.T) {
	// The program is stopped at the error when it is terminated, and goes on to run a
	// defer, which is where the termination is delivered.
	t.Run("terminated at an error stop", func(t *testing.T) {
		s := errbpStart(t, `
import "dbg"

func main() {
	defer dbg.tick()
	var a = 1
	var b = 0
	print(a / b)
}
`, false, errbpAll...)
		e := s.Engine()
		errbpRequireInfo(t, errbpNextStop(t, s), debugger.FilterRuntime, "divide by zero", false, false)

		require.NoError(t, e.Terminate())
		require.Error(t, s.WaitExit())
		events := s.Events()
		engineCheckEventOrder(t, events)
		require.Equal(t, 1, engineCountStops(events), "the stop at the error is the only one")
	})

	// The native function that is woken up returns its own error first, which is not the
	// injected one: it is the termination all the same.
	t.Run("terminated in a native function", func(t *testing.T) {
		s := errbpStart(t, `
import "dbg"

func main() {
	dbg.block()
}
`, false, errbpAll...)
		s.WaitBlocked(1)

		require.NoError(t, s.Engine().Terminate())
		engineRequireTerminated(t, s, s.WaitExit())
		require.Zero(t, engineCountStops(s.Events()))
	})

	t.Run("injected from outside", func(t *testing.T) {
		s := errbpStart(t, engineBusyProgram, false, errbpAll...)
		s.WaitTicks(10)

		s.VM().SignalError(errors.New("interrupted"))
		err := s.WaitExit()
		require.ErrorContains(t, err, "interrupted")
		require.Zero(t, engineCountStops(s.Events()))
	})

	const rethrow = `
func main() {
	try {
		throw "boom"
	} catch e {
		print("caught", e.message)
		throw e
	}
}
`
	t.Run("rethrown", func(t *testing.T) {
		s := errbpStart(t, rethrow, false, errbpAll...)
		errbpRequireInfo(t, errbpNextStop(t, s), debugger.FilterThrow, "boom", true, true)

		require.NoError(t, s.Engine().Continue())
		output, errText := errbpEnd(t, s)
		require.Equal(t, "caught boom\n", output)
		require.Contains(t, errText, "boom")
		require.Equal(t, 1, engineCountStops(s.Events()), "the rethrow is the same error")
	})

	// The error was caught when it was raised, and what the catch block does with it
	// is not known then: it leaves the program unnoticed by the filter that is for the
	// errors that nothing catches (spec 9.4).
	t.Run("rethrown, uncaught filter only", func(t *testing.T) {
		s := errbpStart(t, rethrow, false, debugger.FilterUncaught)
		_, errText := errbpEnd(t, s)
		require.Contains(t, errText, "boom")
		require.Zero(t, engineCountStops(s.Events()))
	})
}

// The filters can be set while the program runs, and the next error is judged by them.
func TestErrorFiltersSetWhileRunning(t *testing.T) {
	s := dbgtest.New(t, `
import "dbg"

func main() {
	dbg.block()
	var a = 1
	var b = 0
	print(a / b)
}
`)
	engineExpectStarted(t, s)
	s.WaitBlocked(1)
	require.Equal(t, debugger.StateRunning, s.Engine().State())

	require.NoError(t, s.Engine().SetErrorFilters(debugger.FilterRuntime))
	s.Unblock()
	errbpRequireInfo(t, errbpNextStop(t, s), debugger.FilterRuntime, "divide by zero", false, false)
}

// The set of filters is replaced as a whole, an invalid one changes nothing, and
// ClearBreakpoints, which a client that detaches makes the engine call, turns them all
// off. The ones that are set before the VM runs are in force when it does.
func TestErrorFilterSet(t *testing.T) {
	s := dbgtest.New(t, `
func main() {
	var a = 1
	var b = 0
	print(a / b)
}
`, dbgtest.NoRun())
	e := s.Engine()
	require.Equal(t, debugger.StateCreated, e.State())
	require.Empty(t, e.ErrorFilters(), "all off by default")

	require.NoError(t, e.SetErrorFilters(debugger.FilterThrow, debugger.FilterRuntime, debugger.FilterThrow))
	on := []debugger.ErrorFilter{debugger.FilterRuntime, debugger.FilterThrow}
	require.Equal(t, on, e.ErrorFilters())

	require.ErrorIs(t, e.SetErrorFilters(debugger.FilterUncaught, 0), debugger.ErrInvalidErrorFilter)
	require.ErrorIs(t, e.SetErrorFilters(debugger.ErrorFilter(4)), debugger.ErrInvalidErrorFilter)
	require.Equal(t, on, e.ErrorFilters(), "an invalid filter changes nothing")

	require.NoError(t, e.SetErrorFilters(debugger.FilterUncaught))
	require.Equal(t, []debugger.ErrorFilter{debugger.FilterUncaught}, e.ErrorFilters(), "the set is replaced")

	require.NoError(t, e.ClearBreakpoints())
	require.Empty(t, e.ErrorFilters())

	require.NoError(t, e.SetErrorFilters(errbpAll...))
	require.NoError(t, e.SetErrorFilters())
	require.Empty(t, e.ErrorFilters(), "no filters turns them all off")

	for _, f := range errbpAll {
		got, ok := debugger.ParseErrorFilter(f.String())
		require.True(t, ok, f.String())
		require.Equal(t, f, got)
	}
	_, ok := debugger.ParseErrorFilter("exception")
	require.False(t, ok)

	require.NoError(t, e.SetErrorFilters(debugger.FilterRuntime))
	s.Run()
	errbpRequireInfo(t, errbpNextStop(t, s), debugger.FilterRuntime, "divide by zero", false, false)
}
