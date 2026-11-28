package debugger_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests of stepping stop a program at a breakpoint, with the helpers of the
// breakpoint tests (bp*), step it, and look at where each step ends. The helpers of
// the step tests start with step.

// stepProgram is the program most of the tests step through: a call in the middle of
// main, and statements after it.
const stepProgram = `
func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	var x = add(1, 2)
	print("x", x)
	print("end")
}
`

// stepAt is where a coroutine is: the name of its innermost frame as Frames gives it,
// the text of the source line it is on, without its indentation, and the number of
// frames of its call stack. Mid says that the instruction is not the first of a
// statement (the position table gives only the line to such an instruction).
type stepAt struct {
	Name  string
	Text  string
	Depth int
	Mid   bool
}

// stepFrame returns the innermost frame of the coroutine and its depth.
func stepFrame(t *testing.T, e *debugger.Engine, co uint32) (debugger.Frame, int) {
	t.Helper()
	frames, depth, err := e.Frames(co, 0, 1)
	require.NoError(t, err)
	require.Len(t, frames, 1)
	return frames[0], depth
}

// stepWhere returns where the coroutine is, in the stop.
func stepWhere(t *testing.T, e *debugger.Engine, src string, co uint32) stepAt {
	t.Helper()
	f, depth := stepFrame(t, e, co)
	text := ""
	if f.Line > 0 {
		text = strings.TrimSpace(strings.Split(src, "\n")[f.Line-1])
	}
	return stepAt{Name: f.Name, Text: text, Depth: depth, Mid: f.Col == 0}
}

// stepStopAt runs src to a breakpoint on the line that has text, which stops the
// main coroutine, and deletes the breakpoint: the steps that follow are not
// affected by it.
func stepStopAt(t *testing.T, src, text string) *dbgtest.Session {
	t.Helper()
	s := bpStart(t, src)
	bp := bpSetAt(t, s.Engine(), src, text)
	bpRun(t, s)
	bpExpectStopped(t, s, debugger.StopBreakpoint, 1, bp.ID)
	require.NoError(t, s.Engine().DeleteBreakpoints(bp.ID))
	return s
}

// stepRun calls a step method of the engine, which resumes the program, and waits for
// what comes of it: the Continued of the stop, and the Stopped, with reason step, of
// its end in the coroutine. It returns where the coroutine is.
func stepRun(
	t *testing.T,
	s *dbgtest.Session,
	src string,
	co uint32,
	step func(e *debugger.Engine) error,
) stepAt {
	t.Helper()
	require.NoError(t, step(s.Engine()))
	dbgtest.Expect[debugger.Continued](s)
	stop := dbgtest.Expect[debugger.Stopped](s)
	require.Equal(t, debugger.Stopped{Reason: debugger.StopStep, CoroutineID: co}, stop)
	return stepWhere(t, s.Engine(), src, co)
}

// stepInto steps coroutine 1 into, and waits for the step to end.
func stepInto(t *testing.T, s *dbgtest.Session, src string, g debugger.StepGranularity) stepAt {
	t.Helper()
	return stepRun(t, s, src, 1, func(e *debugger.Engine) error { return e.StepInto(1, g) })
}

// stepOver steps coroutine 1 over, and waits for the step to end.
func stepOver(t *testing.T, s *dbgtest.Session, src string, g debugger.StepGranularity) stepAt {
	t.Helper()
	return stepRun(t, s, src, 1, func(e *debugger.Engine) error { return e.StepOver(1, g) })
}

// stepOut steps coroutine 1 out, and waits for the step to end.
func stepOut(t *testing.T, s *dbgtest.Session, src string) stepAt {
	t.Helper()
	return stepRun(t, s, src, 1, func(e *debugger.Engine) error {
		return e.StepOut(1, debugger.GranularityStatement)
	})
}

// stepLocals returns the Locals scope of the innermost frame of the coroutine, which
// is where the program is stopped.
func stepLocals(t *testing.T, e *debugger.Engine, co uint32) []debugger.Variable {
	t.Helper()
	f, _ := stepFrame(t, e, co)
	scopes, err := e.Scopes(f.ID)
	require.NoError(t, err)
	require.Equal(t, debugger.ScopeLocals, scopes[0].Kind)
	vars, err := e.Children(scopes[0].Handle, 0, 0)
	require.NoError(t, err)
	return vars
}
