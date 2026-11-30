package dapserver_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// threads answers from the group's own record while the program runs, and from the
// engine at a stop, which is where the coroutines have the names with their entry
// functions. The stack of a coroutine that is blocked has the native function on top,
// with no source. A coroutine that ends with an error is told of in an output event,
// before its thread event, and the thread events say what ended.
func TestThreadsAreTheCoroutines(t *testing.T) {
	src := `
import "co"
import "dbg"

func worker() {
	dbg.block()
	throw "worker failed"
}

func main() {
	co.start(worker)
	dbg.block()
}
`
	eh := startExec(t, src)
	c := eh.connect()
	blockLine := lineOf(t, src, "dbg.block()")

	// Before the program starts there is the main coroutine, which has started.
	require.Equal(t, []dap.Thread{{Id: 1, Name: "main"}}, callThreads(t, c))

	// While it runs, the record answers. It knows the coroutine by its id, the events
	// not having said more.
	c.ConfigurationDone()
	started := daptest.ExpectEvent[*dap.ThreadEvent](c)
	require.Equal(t, "started", started.Body.Reason)
	require.Equal(t, 2, started.Body.ThreadId)
	eh.s.WaitBlocked(2)
	require.Equal(t, []dap.Thread{{Id: 1, Name: "main"}, {Id: 2, Name: "co 2"}}, callThreads(t, c))

	// At a stop, the engine's list has the names. Every coroutine is blocked, so the
	// stop is the one of an idle world, which is of the lowest of them.
	mark := len(eh.tr.Summary())
	callPause(t, c)
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, []string{"response:pause", "event:stopped"}, eh.since(mark), "the response is first")
	require.Equal(t, "pause", stopped.Body.Reason)
	require.Equal(t, 1, stopped.Body.ThreadId)
	require.Equal(t, []dap.Thread{{Id: 1, Name: "main"}, {Id: 2, Name: "co 2: worker"}}, callThreads(t, c))

	// The names are known from then on.
	stack := callStackTrace(t, c, 2, 0, 0)
	require.Equal(t, 2, stack.TotalFrames)
	native, worker := stack.StackFrames[0], stack.StackFrames[1]
	require.Equal(t, "dbg.block", native.Name)
	require.Nil(t, native.Source, "a native function has no source")
	require.Equal(t, "subtle", native.PresentationHint)
	require.Empty(t, native.InstructionPointerReference)
	require.Equal(t, "worker", worker.Name)
	require.Equal(t, blockLine, worker.Line, "where it called the native function")
	require.Equal(t, "main.b3", worker.Source.Path)

	notAThread := callError(t, c, &dap.StackTraceRequest{
		Request:   dapwire.RequestHeader("stackTrace"),
		Arguments: dap.StackTraceArguments{ThreadId: 99},
	})
	require.Equal(t, "unknown thread", notAThread.Message)

	// The coroutines go on: the worker fails, and the client is told why before it is
	// told that the thread has exited. Which of the two coroutines ends first is for the
	// scheduler to say.
	eh.s.Unblock()
	mark = len(eh.tr.Summary())
	callContinue(t, c)
	var got []string
	for {
		switch ev := c.Next().(type) {
		case *dap.ContinuedEvent:
			got = append(got, "continued")
		case *dap.ThreadEvent:
			got = append(got, fmt.Sprintf("thread %s %d", ev.Body.Reason, ev.Body.ThreadId))
		case *dap.OutputEvent:
			require.Equal(t, "console", ev.Body.Category)
			got = append(got, "output: "+ev.Body.Output)
		case *dap.ExitedEvent:
			got = append(got, fmt.Sprintf("exited %d", ev.Body.ExitCode))
		case *dap.TerminatedEvent:
			got = append(got, "terminated")
		default:
			t.Fatalf("unexpected %T", ev)
		}
		if got[len(got)-1] == "terminated" {
			break
		}
	}
	require.Equal(t, "continued", got[0])
	require.Equal(t, []string{"exited 1", "terminated"}, got[len(got)-2:], "the program ended with an error")
	require.Contains(t, got, "thread exited 1")
	failed := slices.Index(got, `output: coroutine "co 2: worker" ended with an error: worker failed`+"\n")
	require.GreaterOrEqual(t, failed, 0, "events: %q", got)
	require.Equal(t, "thread exited 2", got[failed+1])
	require.Equal(t, "response:continue", eh.since(mark)[0])

	// Nothing is alive when the program has ended.
	require.Empty(t, callThreads(t, c))
}
