package dapserver_test

import (
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// These tests run the server over the real engine, with Bag3l programs from
// dbgtest. They wait for what the program does (dbg.tick, dbg.block) and for the
// engine's events, never for time.

// busyProgram loops for ever, counting its iterations with dbg.tick.
const busyProgram = `
import "dbg"

func main() {
	while true {
		dbg.tick()
	}
}
`

// blockProgram blocks in dbg.block until the test unblocks it, and then prints.
const blockProgram = `
import "dbg"

func main() {
	dbg.tick()
	dbg.block()
	print("after")
}
`

// printProgram prints and ends.
const printProgram = `
func main() {
	print("hello")
}
`

type engineHarness struct {
	*harness
	s *dbgtest.Session
}

// sinkHandler returns the handler to give dbgtest, which passes the engine's events
// to the sink, and a function that waits until the sink has handled the first of
// them. The first event is always the start of the main coroutine, which the
// engine delivers from a goroutine of its own, when it likes. A test that attaches
// a client before that would sometimes be told of the thread as news: legitimately,
// but the tests that follow the events one by one want to know what they get.
func sinkHandler(sink *dapserver.EventSink) (handler func(debugger.Event), waitFirst func()) {
	first := make(chan struct{})
	var once sync.Once
	handler = func(ev debugger.Event) {
		sink.Handle(ev)
		once.Do(func() { close(first) })
	}
	return handler, func() { <-first }
}

// startEngineServer runs src under an engine and puts a server in front of it. The
// program waits at the start gate, as a debuggee does by default, unless nowait.
func startEngineServer(t *testing.T, src string, nowait bool, opts ...harnessOption) *engineHarness {
	t.Helper()
	sink := dapserver.NewEventSink()
	handler, waitFirst := sinkHandler(sink)
	dbgOpts := []dbgtest.Option{dbgtest.WithEventHandler(handler)}
	if !nowait {
		dbgOpts = append(dbgOpts, dbgtest.WaitForStart())
	}
	s := dbgtest.New(t, src, dbgOpts...)
	waitFirst()
	opts = append([]harnessOption{withEngine(s.Engine()), withSink(sink)}, opts...)
	return &engineHarness{harness: startServer(t, opts...), s: s}
}

// expectEvents reads events from the client and returns their names, until it has n.
func expectEvents(t *testing.T, c *daptest.Client, n int) []dap.EventMessage {
	t.Helper()
	var events []dap.EventMessage
	for range n {
		msg := c.Next()
		ev, ok := msg.(dap.EventMessage)
		require.True(t, ok, "%T", msg)
		events = append(events, ev)
	}
	return events
}

// configurationDone starts a program that waits at the gate, and with stopOnEntry
// the program stops at its first statement, which the client is told after the
// response.
func TestConfigurationDoneStartsTheProgramAndStopsOnEntry(t *testing.T) {
	eh := startEngineServer(t, printProgram, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken, StopOnEntry: true})
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
	require.Empty(t, eh.s.Output())

	c.ConfigurationDone()
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "entry", stopped.Body.Reason)
	require.Equal(t, 1, stopped.Body.ThreadId)
	require.True(t, stopped.Body.AllThreadsStopped)

	// The response is first on the wire.
	require.Equal(t, []string{
		"response:initialize", "response:attach", "event:initialized",
		"response:bag3l/status", "response:configurationDone", "event:stopped",
	}, eh.tr.Summary())

	st := c.Status()
	require.Equal(t, dapwire.StateStopped, st.State)
	require.Equal(t, "entry", st.StopReason)
	require.Equal(t, 1, st.ThreadID)
	require.Empty(t, eh.s.Output(), "the program stopped before its first statement")

	// Continue, which is the engine's here (the request is a handler of a later
	// task): the client is told, and then of the end of the program.
	require.NoError(t, eh.s.Engine().Continue())
	events := expectEvents(t, c, 4)
	require.IsType(t, &dap.ContinuedEvent{}, events[0])
	thread, ok := events[1].(*dap.ThreadEvent)
	require.True(t, ok)
	require.Equal(t, "exited", thread.Body.Reason)
	exited, ok := events[2].(*dap.ExitedEvent)
	require.True(t, ok)
	require.Equal(t, 0, exited.Body.ExitCode)
	require.IsType(t, &dap.TerminatedEvent{}, events[3])
	require.Equal(t, "hello\n", eh.s.Output())
	require.Equal(t, dapwire.StateExited, c.Status().State)
}

// Without stopOnEntry the program simply runs.
func TestConfigurationDoneWithoutStopOnEntry(t *testing.T) {
	eh := startEngineServer(t, printProgram, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	events := expectEvents(t, c, 3)
	require.IsType(t, &dap.ThreadEvent{}, events[0])
	require.IsType(t, &dap.ExitedEvent{}, events[1])
	require.IsType(t, &dap.TerminatedEvent{}, events[2])
	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "hello\n", eh.s.Output())
}

// The response to configurationDone is always before the stop it causes: the
// program starts in the handler, and can stop before the handler has returned. Run
// it over and over.
func TestConfigurationDoneResponseIsBeforeTheStop(t *testing.T) {
	prog := dbgtest.Compile(t, map[string]string{dbgtest.MainFile: printProgram})
	for i := range 40 {
		sink := dapserver.NewEventSink()
		handler, waitFirst := sinkHandler(sink)
		s := dbgtest.NewProgram(t, prog, dbgtest.WaitForStart(), dbgtest.WithEventHandler(handler))
		waitFirst()
		h := startServer(t, withEngine(s.Engine()), withSink(sink))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken, StopOnEntry: true})
		c.ConfigurationDone()
		daptest.ExpectEvent[*dap.StoppedEvent](c)
		require.Equal(t, []string{
			"response:initialize", "response:attach", "event:initialized",
			"response:configurationDone", "event:stopped",
		}, h.tr.Summary(), "iteration %d", i)
		c.Close()
		require.NoError(t, h.srv.Close())
		s.Close()
	}
}

// With the program running already (nowait), configurationDone starts nothing, and
// stopOnEntry, which has no meaning for a program that has started, changes
// nothing.
func TestConfigurationDoneWithTheProgramRunning(t *testing.T) {
	eh := startEngineServer(t, blockProgram, true)
	eh.s.WaitBlocked(1) // The program is running, blocked in dbg.block.

	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken, StopOnEntry: true})
	require.Equal(t, dapwire.StateRunning, c.Status().State)
	c.ConfigurationDone()
	require.Equal(t, dapwire.StateRunning, c.Status().State)
	require.Equal(t, []string{
		"response:initialize", "response:attach", "event:initialized",
		"response:bag3l/status", "response:configurationDone", "response:bag3l/status",
	}, eh.tr.Summary(), "no stopped event: the program had started")

	// What the program does from now on is reported.
	eh.s.Unblock()
	events := expectEvents(t, c, 3)
	require.IsType(t, &dap.ThreadEvent{}, events[0])
	require.IsType(t, &dap.ExitedEvent{}, events[1])
	require.IsType(t, &dap.TerminatedEvent{}, events[2])
	require.Equal(t, "after\n", eh.s.Output())
}

// disconnect with a program that waits at the gate: the program starts, and runs
// to its end, which nobody is told of.
func TestDetachWhileTheProgramWaitsAtTheGate(t *testing.T) {
	eh := startEngineServer(t, printProgram, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Error(t, c.ExpectClosed())

	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "hello\n", eh.s.Output())
	for _, word := range eh.tr.Summary() {
		require.NotContains(t, word, "event:exited", "a client that has gone is not told")
	}
}

// disconnect with a program that is running: it goes on.
func TestDetachWhileTheProgramRuns(t *testing.T) {
	eh := startEngineServer(t, blockProgram, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	eh.s.WaitBlocked(1)

	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Error(t, c.ExpectClosed())
	require.Equal(t, debugger.StateRunning, eh.s.Engine().State())
	require.Empty(t, eh.s.Output())

	eh.s.Unblock()
	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "after\n", eh.s.Output())
}

// disconnect with a program that is stopped: it resumes and runs.
func TestDetachWhileTheProgramIsStopped(t *testing.T) {
	eh := startEngineServer(t, busyProgram, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	eh.s.WaitTicks(100)

	require.NoError(t, eh.s.Engine().Pause())
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "pause", stopped.Body.Reason)
	require.Equal(t, dapwire.StateStopped, c.Status().State)

	// The program does not run while it is stopped.
	ticks := eh.s.Ticks()
	require.Equal(t, ticks, eh.s.Ticks())

	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Error(t, c.ExpectClosed())
	eh.s.WaitTicks(ticks + 1000)
	require.Equal(t, debugger.StateRunning, eh.s.Engine().State())
}

// A pause that was still on its way when the client disconnected is resumed when it
// arrives: the program is not left stopped with nobody to continue it.
func TestDetachRightAfterPause(t *testing.T) {
	for range 25 {
		eh := startEngineServer(t, busyProgram, false)
		c := eh.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()
		eh.s.WaitTicks(10)

		require.NoError(t, eh.s.Engine().Pause())
		require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
		// The client may be told of the stop before the disconnect is handled.
		require.Error(t, c.DrainUntilClosed())

		// Whether the stop beat the disconnect or not, the program ends up running.
		ticks := eh.s.Ticks()
		eh.s.WaitTicks(ticks + 100)
		require.Equal(t, debugger.StateRunning, eh.s.Engine().State())
		require.NoError(t, eh.srv.Close())
		eh.s.Close()
	}
}

// terminate and disconnect with terminateDebuggee end the program: the response,
// and then thread exited, exited and terminated, in that order, and then the
// connection is closed.
func TestTerminateEndsTheProgram(t *testing.T) {
	ends := []struct {
		name string
		req  func() dap.RequestMessage
	}{
		{"terminate", func() dap.RequestMessage {
			return &dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")}
		}},
		{"disconnect with terminateDebuggee", func() dap.RequestMessage {
			return &dap.DisconnectRequest{
				Request:   dapwire.RequestHeader("disconnect"),
				Arguments: &dap.DisconnectArguments{TerminateDebuggee: true},
			}
		}},
	}
	states := []struct {
		name      string
		src       string
		configure bool
		pause     bool
	}{
		{"a running program", busyProgram, true, false},
		{"a stopped program", busyProgram, true, true},
		{"a program that waits at the gate", busyProgram, false, false},
	}
	for _, end := range ends {
		for _, st := range states {
			t.Run(end.name+", "+st.name, func(t *testing.T) {
				eh := startEngineServer(t, st.src, false)
				c := eh.dial()
				c.Connect(dapwire.AttachArguments{Token: testToken})
				if st.configure {
					c.ConfigurationDone()
					eh.s.WaitTicks(50)
				}
				if st.pause {
					require.NoError(t, eh.s.Engine().Pause())
					daptest.ExpectEvent[*dap.StoppedEvent](c)
				}
				mark := len(eh.tr.Summary())

				resp := c.Call(end.req())
				require.True(t, resp.GetResponse().Success)
				require.ErrorIs(t, c.DrainUntilClosed(), io.EOF, "the connection is closed after terminated")

				summary := eh.tr.Summary()[mark:]
				require.Equal(t, "response:"+end.req().GetRequest().Command, summary[0])
				events := summary[1:]
				require.GreaterOrEqual(t, len(events), 2)
				require.Equal(t, "event:exited", events[len(events)-2])
				require.Equal(t, "event:terminated", events[len(events)-1])
				if st.pause {
					require.Equal(t, "event:continued", events[0], "a stopped program is resumed for the error to reach it")
				}

				// The exit code is the one of a program that ended with an error.
				var exitedFrame string
				for _, f := range eh.tr.ServerFrames() {
					if daptest.Summarize(f) == "event:exited" {
						exitedFrame = f
					}
				}
				require.Contains(t, exitedFrame, `"exitCode":1`)
				require.Equal(t, debugger.StateExited, eh.s.Engine().State())
			})
		}
	}
}

// A program that has exited already cannot be terminated again: the request is
// answered, and there is no terminated to wait for, so the connection stays until
// the client closes it.
func TestTerminateAfterTheProgramExited(t *testing.T) {
	eh := startEngineServer(t, printProgram, true)
	require.NoError(t, eh.s.WaitExit())

	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.ExitedEvent](c)
	daptest.ExpectEvent[*dap.TerminatedEvent](c)

	resp := c.Call(&dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")})
	require.IsType(t, &dap.TerminateResponse{}, resp)
	require.True(t, resp.GetResponse().Success)
	require.Equal(t, dapwire.StateExited, c.Status().State)
}

// A connection lost while the program is stopped leaves it stopped, and a client
// that attaches again is told of the stop after it has configured.
func TestConnectionLostWhileStopped(t *testing.T) {
	eh := startEngineServer(t, busyProgram, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	eh.s.WaitTicks(100)
	require.NoError(t, eh.s.Engine().Pause())
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)

	// The client vanishes without a disconnect.
	lost := make(chan struct{})
	eh.srv.OnConnectionLost(func(*dapserver.Session) { close(lost) })
	c.Close()
	<-lost

	// The program stays stopped: nothing is resumed and nothing is removed.
	require.Equal(t, debugger.StateStopped, eh.s.Engine().State())
	ticks := eh.s.Ticks()

	again := eh.dial()
	again.Initialize()
	again.Attach(dapwire.AttachArguments{Token: testToken})
	require.Equal(t, dapwire.StateStopped, again.Status().State)
	again.ConfigurationDone()
	told := daptest.ExpectEvent[*dap.StoppedEvent](again)
	require.Equal(t, stopped.Body.Reason, told.Body.Reason)
	require.Equal(t, stopped.Body.ThreadId, told.Body.ThreadId)
	require.True(t, told.Body.AllThreadsStopped)
	require.Equal(t, ticks, eh.s.Ticks(), "the program did not run")
	require.Equal(t, debugger.StateStopped, eh.s.Engine().State())
}

// attach, disconnect, attach, disconnect: each client is accepted and sees the
// program as it is.
func TestReattachAfterDisconnectTwiceInARow(t *testing.T) {
	eh := startEngineServer(t, blockProgram, false)
	for i := range 3 {
		c := eh.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()
		eh.s.WaitBlocked(1)
		require.Equal(t, dapwire.StateRunning, c.Status().State, "client %d", i)
		require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
		// The next client does not wait for this connection to close.
	}
	eh.s.Unblock()
	require.NoError(t, eh.s.WaitExit())
}

// A client that attaches when the program has ended is told so.
func TestAttachAfterTheProgramEnded(t *testing.T) {
	eh := startEngineServer(t, printProgram, true)
	require.NoError(t, eh.s.WaitExit())
	eh.s.Close()

	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	require.IsType(t, &dap.ExitedEvent{}, c.Next())
	require.IsType(t, &dap.TerminatedEvent{}, c.Next())
	require.Equal(t, dapwire.StateExited, c.Status().State)
}

// A pause handler registered Immediate reaches the engine while a slow request is
// being handled, and the stop it causes is written after its response.
func TestPauseWhileASlowRequestRuns(t *testing.T) {
	eh := startEngineServer(t, busyProgram, false)
	release := make(chan struct{})
	started := make(chan struct{})
	err := dapserver.Register(eh.srv, "evaluate",
		func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
			close(started)
			select {
			case <-release:
			case <-rc.Context().Done():
			}
			return &dap.EvaluateResponse{}, nil
		}, dapserver.DoNotHoldEvents())
	require.NoError(t, err)
	err = dapserver.Register(eh.srv, "pause",
		func(rc *dapserver.RequestContext, req *dap.PauseRequest) (*dap.PauseResponse, error) {
			err := eh.s.Engine().Pause()
			if err != nil {
				return nil, err
			}
			return &dap.PauseResponse{}, nil
		}, dapserver.Immediate())
	require.NoError(t, err)

	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	eh.s.WaitTicks(100)

	evalSeq := c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
	<-started
	pauseSeq := c.Send(&dap.PauseRequest{Request: dapwire.RequestHeader("pause")})

	// The pause is answered while the evaluation is blocked, and the stop is reported
	// right behind its response.
	resp := c.NextResponse()
	require.IsType(t, &dap.PauseResponse{}, resp)
	require.Equal(t, pauseSeq, resp.GetResponse().RequestSeq)
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "pause", stopped.Body.Reason)

	close(release)
	resp = c.NextResponse()
	require.Equal(t, evalSeq, resp.GetResponse().RequestSeq)
}

// The coroutines of the program are threads: each start and each exit is a thread
// event, in the order the engine saw them.
func TestThreadEventsForCoroutines(t *testing.T) {
	eh := startEngineServer(t, `
import "co"

func worker() {
	print("worker")
}

func main() {
	co.start(worker)
	print("main")
}
`, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken, StopOnEntry: true})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.NoError(t, eh.s.Engine().Continue())

	var got []string
	for range 6 {
		switch ev := c.Next().(type) {
		case *dap.ContinuedEvent:
			got = append(got, "continued")
		case *dap.ThreadEvent:
			got = append(got, fmt.Sprintf("thread %s %d", ev.Body.Reason, ev.Body.ThreadId))
		case *dap.ExitedEvent:
			got = append(got, fmt.Sprintf("exited %d", ev.Body.ExitCode))
		case *dap.TerminatedEvent:
			got = append(got, "terminated")
		default:
			t.Fatalf("unexpected %T", ev)
		}
	}
	require.Equal(t, []string{
		"continued", "thread started 2", "thread exited 2", "thread exited 1", "exited 0", "terminated",
	}, got)
}

// A program that ends with an error exits with code 1.
func TestExitCodeOfAProgramThatFails(t *testing.T) {
	eh := startEngineServer(t, `
func main() {
	throw "boom"
}
`, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	events := expectEvents(t, c, 3)
	require.IsType(t, &dap.ThreadEvent{}, events[0])
	exited, ok := events[1].(*dap.ExitedEvent)
	require.True(t, ok)
	require.Equal(t, 1, exited.Body.ExitCode)
	require.IsType(t, &dap.TerminatedEvent{}, events[2])
	require.Error(t, eh.s.WaitRun())
}
