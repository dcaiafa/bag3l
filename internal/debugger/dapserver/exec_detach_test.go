package dapserver_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// A client that disconnects without terminateDebuggee leaves nothing of its
// breakpoints in the program: every instruction that a breakpoint of any kind patched
// is back as the compiler emitted it, so the program that goes on runs to its end
// without stopping (spec 5). It holds for a program that is stopped at one of the
// breakpoints, with others ahead, and for one that has not yet started.
func TestDetachRestoresEveryPatchedInstruction(t *testing.T) {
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
	for _, stopFirst := range []bool{true, false} {
		name := "before the program starts"
		if stopFirst {
			name = "stopped at a breakpoint"
		}
		t.Run(name, func(t *testing.T) {
			eh := startExec(t, src)
			eng := eh.s.Engine()
			c := eh.connect()
			tickLine := lineOf(t, src, "dbg.tick()")

			callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: tickLine})
			fn := callSetFunctionBreakpoints(t, c, "add").Body.Breakpoints[0]
			callSetInstructionBreakpoints(t, c, dap.InstructionBreakpoint{
				InstructionReference: fn.InstructionReference, Offset: 1,
			})
			require.Equal(t, 3, eng.PatchedSitesForTest())

			if stopFirst {
				c.ConfigurationDone()
				stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
				require.Equal(t, "function breakpoint", stopped.Body.Reason)
			}

			require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
			require.Error(t, c.ExpectClosed())

			// The program runs to its end without stopping again, at a breakpoint that is
			// still patched (the server would continue it for the client that is gone, which
			// is why the stops are counted in the engine's events, and not looked for on
			// the wire).
			require.NoError(t, eh.s.WaitExit())
			require.Equal(t, "3\n", eh.s.Output())
			require.Zero(t, eng.PatchedSitesForTest())
			require.Empty(t, eng.Breakpoints())
			stops := 0
			for _, ev := range eh.s.Events() {
				_, ok := ev.(debugger.Stopped)
				if ok {
					stops++
				}
			}
			wantStops := 0
			if stopFirst {
				wantStops = 1
			}
			require.Equal(t, wantStops, stops, "events: %v", eh.s.Events())
		})
	}
}

// A request that waits for the program to stop does not hold up the disconnect that
// comes while it waits: the program is in a native function that never yields, a
// setBreakpoints waits for the world to stop, and the disconnect gets as far as the
// detach hooks, which is after the handlers have returned, while the program is still
// in the native function. The breakpoint that the request would have set is not
// there when the hooks have done.
func TestDetachDoesNotWaitForARequestThatWaitsForTheProgram(t *testing.T) {
	src := `
import "dbg"

func main() {
	dbg.spin()
	print("done")
}
`
	var eng atomic.Pointer[debugger.Engine]
	waiting := make(chan struct{}) // Closed when the engine is waiting for the native function.
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseNative := func() { releaseOnce.Do(func() { close(release) }) }
	spin := dbgtest.WithNative("spin", func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		// The VM is held here and does not yield: the world cannot stop. Wait until a
		// request asks it to, which is the engine stopping, and tell the test.
		deadline := time.Now().Add(30 * time.Second)
		for eng.Load().State() != debugger.StateStopping && time.Now().Before(deadline) {
			runtime.Gosched()
		}
		close(waiting)
		<-release
		return nil, nil
	})

	hooksStarted := make(chan struct{})
	eh := startExecWith(t, src, func(srv *dapserver.Server) {
		// Registered before the group's, so it runs before the group's hook, when the
		// handlers of the session have ended.
		srv.OnDetach(func(*dapserver.Session) { close(hooksStarted) })
	}, spin)
	eng.Store(eh.s.Engine())
	// Registered after the harness's cleanups, so that it runs before them: a test that
	// fails does not leave the program in the native function, which would hold up the
	// close of the server.
	t.Cleanup(releaseNative)
	c := eh.connect()
	printLine := lineOf(t, src, `print("done")`)

	c.ConfigurationDone()
	c.Send(&dap.SetBreakpointsRequest{
		Request:   dapwire.RequestHeader("setBreakpoints"),
		Arguments: dap.SetBreakpointsArguments{Source: dap.Source{Path: "main.b3"}, Breakpoints: []dap.SourceBreakpoint{{Line: printLine}}},
	})
	<-waiting
	c.Send(&dap.DisconnectRequest{
		Request:   dapwire.RequestHeader("disconnect"),
		Arguments: &dap.DisconnectArguments{},
	})

	select {
	case <-hooksStarted:
	case <-time.After(30 * time.Second):
		t.Fatal("the disconnect is waiting for the request that waits for the program")
	}
	require.Equal(t, debugger.StateStopping, eh.s.Engine().State(), "the program is still in the native function")

	// The native function returns: the world stops, the request that gave up is done,
	// and the hooks remove what it set. The client is told only of the disconnect.
	releaseNative()
	require.IsType(t, &dap.DisconnectResponse{}, c.NextResponse())
	require.Error(t, c.ExpectClosed())
	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "done\n", eh.s.Output())
	require.Zero(t, eh.s.Engine().PatchedSitesForTest())
	require.Empty(t, eh.s.Engine().Breakpoints())
	for _, word := range eh.tr.Summary() {
		require.NotEqual(t, "response:setBreakpoints", word)
		require.NotEqual(t, "event:stopped", word)
	}
}
