package debugger_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// A step belongs to one coroutine (spec 8). The others run freely while it is in
// progress, and nothing they execute ends it, but a breakpoint that one of them hits
// is a stop, and the step is over.

// A coroutine that the step starts hits a breakpoint: that stop is the one reported,
// with its coroutine and its breakpoint, and the step is cancelled, so the program
// goes on to its end when it is continued, with no stop at the statement the step
// would have ended at.
func TestBreakpointInAnotherCoroutineCancelsTheStep(t *testing.T) {
	src := `
import "co"

func worker() {
	print("in worker")
}

func main() {
	print("before")
	co.start(worker)
	print("after")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	inMain := bpSetAt(t, e, src, `print("before")`)
	inWorker := bpSetAt(t, e, src, `print("in worker")`)
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, inMain.ID)

	g := debugger.GranularityStatement
	require.Equal(t, stepAt{Name: "main", Text: "co.start(worker)", Depth: 2}, stepOver(t, s, src, g))

	// This step runs the call that starts the worker, which hits its breakpoint.
	require.NoError(t, e.StepOver(1, g))
	dbgtest.Expect[debugger.Continued](s)
	worker := dbgtest.Expect[debugger.CoroutineStarted](s).ID
	bpExpectStopped(t, s, debugger.StopBreakpoint, worker, inWorker.ID)
	require.Equal(t, "worker", stepWhere(t, e, src, worker).Name)
	require.Equal(t, "before\n", s.Output())
	require.False(t, e.SteppingForTest(), "the step is over")

	bpContinue(t, s)
	require.NoError(t, s.WaitExit())
	require.Equal(t, "before\nin worker\nafter\n", s.Output())
	require.Equal(t, 3, engineCountStops(s.Events()),
		"two breakpoints and one step: the cancelled step did not stop at after: %v", s.Events())
}

// If the stepping frame returns out of the coroutine's last frame the step ends when
// the coroutine exits, and the program continues: no stop is made for it.
func TestStepEndsWhenItsCoroutineExits(t *testing.T) {
	src := `
import "co"

func worker() {
	print("in worker")
}

func main() {
	co.start(worker)
	print("main")
}
`
	g := debugger.GranularityStatement
	tests := []struct {
		name string
		step func(e *debugger.Engine, co uint32) error
	}{
		{"out", func(e *debugger.Engine, co uint32) error { return e.StepOut(co, g) }},
		{"over", func(e *debugger.Engine, co uint32) error { return e.StepOver(co, g) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := bpStart(t, src)
			bp := bpSetAt(t, s.Engine(), src, `print("in worker")`)
			bpRun(t, s)
			worker := dbgtest.Expect[debugger.CoroutineStarted](s).ID
			bpExpectStopped(t, s, debugger.StopBreakpoint, worker, bp.ID)
			_, depth := stepFrame(t, s.Engine(), worker)
			require.Equal(t, 1, depth, "the function of the coroutine is its last frame")

			require.NoError(t, tt.step(s.Engine(), worker))
			dbgtest.Expect[debugger.Continued](s)
			require.NoError(t, s.WaitExit())
			require.Equal(t, "in worker\nmain\n", s.Output())
			require.Equal(t, 1, engineCountStops(s.Events()),
				"the step ended with the coroutine, and made no stop: %v", s.Events())
			require.False(t, s.Engine().SteppingForTest(), "it ended with the coroutine")
		})
	}
}

// The risk of one step for the rest of the program: another coroutine runs the same
// function, at the same depth, while the step is in progress, and its statements are
// the kind of statement a step over stops at. The step is main's, so it must not
// stop there: it ends in main, at the next statement.
func TestStepOverIgnoresAnotherCoroutineRunningTheSameFunction(t *testing.T) {
	src := `
import "co"
import "dbg"

func work(tag) {
	print(tag, "start")
	dbg.nap()
	print(tag, "end")
}

func mid() {
	work("b")
}

func blocker() {
	dbg.block()
}

func second() {
	co.start(blocker)
	mid()
}

func main() {
	co.start(second)
	work("a")
}
`
	s := bpStart(t, src)
	e := s.Engine()
	bp := bpSetAt(t, e, src, "dbg.nap()")
	bpRun(t, s)

	// The second coroutine started the third, which blocks, and is ready to run the
	// same function as main as soon as main blocks: its work is at depth 3, like
	// main's (the program, then main and work; second, mid and work).
	second := dbgtest.Expect[debugger.CoroutineStarted](s).ID
	third := dbgtest.Expect[debugger.CoroutineStarted](s).ID
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.Equal(t, stepAt{Name: "work", Text: "dbg.nap()", Depth: 3}, stepWhere(t, e, src, 1))
	require.NotEqual(t, second, third)
	require.Equal(t, "a start\n", s.Output())
	require.NoError(t, e.DeleteBreakpoints(bp.ID), "the other coroutine must not hit it")

	// Main blocks, and the second coroutine runs its work meanwhile.
	g := debugger.GranularityStatement
	require.Equal(t, stepAt{Name: "work", Text: `print(tag, "end")`, Depth: 3}, stepOver(t, s, src, g))
	require.Equal(t, "a start\nb start\n", s.Output(), "the other coroutine ran during the step")
}
