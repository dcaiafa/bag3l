package dapserver_test

import (
	"encoding/json"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// withoutSeq returns a frame's JSON with its seq removed, so that a test compares
// what an event says and not where it is in the stream.
func withoutSeq(t *testing.T, frame string) string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal([]byte(frame), &m))
	delete(m, "seq")
	b, err := json.Marshal(m)
	require.NoError(t, err)
	return string(b)
}

// lastServerFrame returns the last frame the server sent.
func (h *harness) lastServerFrame() string {
	h.t.Helper()
	frames := h.tr.ServerFrames()
	require.NotEmpty(h.t, frames)
	return frames[len(frames)-1]
}

// Each event of the engine reaches the attached client in the form DAP has for it
// (spec 13.4): the stop is for every thread, a coroutine is a thread, and the exit
// code is 0 for a program that ended normally and 1 for one that ended with an
// error.
func TestEngineEventsAreForwardedInTheirDAPForm(t *testing.T) {
	tests := []struct {
		name  string
		event debugger.Event
		want  string
	}{
		{"stopped, entry", debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1},
			`{"type":"event","event":"stopped","body":{"reason":"entry","threadId":1,"allThreadsStopped":true}}`},
		{"stopped, pause", debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 7, Idle: true},
			`{"type":"event","event":"stopped","body":{"reason":"pause","threadId":7,"allThreadsStopped":true}}`},
		{"stopped, step", debugger.Stopped{Reason: debugger.StopStep, CoroutineID: 2},
			`{"type":"event","event":"stopped","body":{"reason":"step","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, breakpoint", debugger.Stopped{Reason: debugger.StopBreakpoint, CoroutineID: 2},
			`{"type":"event","event":"stopped","body":{"reason":"breakpoint","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, function breakpoint", debugger.Stopped{Reason: debugger.StopFunctionBreakpoint, CoroutineID: 2},
			`{"type":"event","event":"stopped","body":{"reason":"function breakpoint","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, instruction breakpoint", debugger.Stopped{Reason: debugger.StopInstructionBreakpoint, CoroutineID: 2},
			`{"type":"event","event":"stopped","body":{"reason":"instruction breakpoint","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, data breakpoint", debugger.Stopped{Reason: debugger.StopDataBreakpoint, CoroutineID: 2},
			`{"type":"event","event":"stopped","body":{"reason":"data breakpoint","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, exception", debugger.Stopped{Reason: debugger.StopException, CoroutineID: 2},
			`{"type":"event","event":"stopped","body":{"reason":"exception","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, runtime error", debugger.Stopped{Reason: debugger.StopException, CoroutineID: 2,
			Error: &debugger.ErrorInfo{Filter: debugger.FilterRuntime, Message: "divide by zero"}},
			`{"type":"event","event":"stopped","body":{"reason":"exception","description":"runtime error","text":"divide by zero","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, uncaught error", debugger.Stopped{Reason: debugger.StopException, CoroutineID: 2,
			Error: &debugger.ErrorInfo{Filter: debugger.FilterUncaught, Message: "boom", Recoverable: true}},
			`{"type":"event","event":"stopped","body":{"reason":"exception","description":"uncaught error","text":"boom","threadId":2,"allThreadsStopped":true}}`},
		{"stopped, caught error", debugger.Stopped{Reason: debugger.StopException, CoroutineID: 2,
			Error: &debugger.ErrorInfo{Filter: debugger.FilterThrow, Message: "boom", Recoverable: true, WillBeCaught: true}},
			`{"type":"event","event":"stopped","body":{"reason":"exception","description":"caught error","text":"boom","threadId":2,"allThreadsStopped":true}}`},
		{"continued", debugger.Continued{CoroutineID: 4},
			`{"type":"event","event":"continued","body":{"threadId":4,"allThreadsContinued":true}}`},
		{"a coroutine starts", debugger.CoroutineStarted{ID: 3},
			`{"type":"event","event":"thread","body":{"reason":"started","threadId":3}}`},
		{"a coroutine exits", debugger.CoroutineExited{ID: 3},
			`{"type":"event","event":"thread","body":{"reason":"exited","threadId":3}}`},
		{"a coroutine exits with an error", debugger.CoroutineExited{ID: 3, Err: errors.New("boom")},
			`{"type":"event","event":"thread","body":{"reason":"exited","threadId":3}}`},
		{"the program ends normally", debugger.Exited{},
			`{"type":"event","event":"exited","body":{"exitCode":0}}`},
		{"the program ends with an error", debugger.Exited{Err: errors.New("division by zero")},
			`{"type":"event","event":"exited","body":{"exitCode":1}}`},
		{"the program is terminated", debugger.Exited{Err: debugger.ErrTerminated},
			`{"type":"event","event":"exited","body":{"exitCode":1}}`},
		{"terminated", debugger.Terminated{},
			`{"type":"event","event":"terminated","body":{}}`},
	}

	sink := dapserver.NewEventSink()
	h := startServer(t, withSink(sink))
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wait := deliver(sink, tt.event)
			c.Next()
			wait()
			require.JSONEq(t, tt.want, withoutSeq(t, h.lastServerFrame()))
		})
	}
}

// Events are not sent before the client has configured: it sees nothing but
// responses between initialized and the response to configurationDone, and then the
// events that came meanwhile, after the response and in order.
func TestEventsWaitForConfigurationDone(t *testing.T) {
	sink := dapserver.NewEventSink()
	h := startServer(t, withSink(sink))
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	deliver(sink,
		debugger.CoroutineStarted{ID: 2},
		debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 2},
		debugger.Continued{CoroutineID: 2},
	)()
	// Nothing was written: the client is not configured.
	require.Equal(t, []string{"response:initialize", "response:attach", "event:initialized"}, h.tr.Summary())

	// Other requests are answered, and the events still wait.
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
	require.Len(t, h.tr.Summary(), 4)

	c.ConfigurationDone()
	// The response to configurationDone, and then the events, which are written by
	// the dispatcher after it, in the order they came.
	for range 3 {
		c.Next()
	}
	require.Equal(t, []string{
		"response:initialize", "response:attach", "event:initialized",
		"response:bag3l/status",
		"response:configurationDone", "event:thread", "event:stopped", "event:continued",
	}, h.tr.Summary())
}

// An event that arrives while a request is being handled is written after the
// request's response, whatever the handler does: a handler that resumes the
// program is not overtaken by the stop it causes.
func TestEventsComeAfterTheResponseOfTheRequestBeingHandled(t *testing.T) {
	sink := dapserver.NewEventSink()
	h := startServer(t, withSink(sink))
	err := dapserver.Register(h.srv, "next",
		func(rc *dapserver.RequestContext, req *dap.NextRequest) (*dap.NextResponse, error) {
			// The engine resumes the program, and its event goroutine reports the stop
			// before the handler has returned.
			deliver(sink,
				debugger.Continued{CoroutineID: 1},
				debugger.Stopped{Reason: debugger.StopStep, CoroutineID: 1},
			)()
			return &dap.NextResponse{}, nil
		})
	require.NoError(t, err)

	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	for range 20 {
		c.Send(&dap.NextRequest{Request: dapwire.RequestHeader("next"), Arguments: dap.NextArguments{ThreadId: 1}})
		require.IsType(t, &dap.NextResponse{}, c.NextResponse())
		require.IsType(t, &dap.ContinuedEvent{}, c.Next())
		require.IsType(t, &dap.StoppedEvent{}, c.Next())
	}
	summary := h.tr.Summary()
	for i := 4; i+2 < len(summary); i += 3 {
		require.Equal(t, []string{"response:next", "event:continued", "event:stopped"}, summary[i:i+3])
	}
}

// An error response is also written before the events of the request: the rule is
// about the request, not about its outcome.
func TestEventsComeAfterTheErrorResponseToo(t *testing.T) {
	sink := dapserver.NewEventSink()
	h := startServer(t, withSink(sink))
	err := dapserver.Register(h.srv, "next",
		func(rc *dapserver.RequestContext, req *dap.NextRequest) (*dap.NextResponse, error) {
			deliver(sink, debugger.Continued{CoroutineID: 1})()
			return nil, debugger.ErrNotStopped
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	c.Send(&dap.NextRequest{Request: dapwire.RequestHeader("next")})
	errResp, ok := c.NextResponse().(*dap.ErrorResponse)
	require.True(t, ok)
	require.Equal(t, "notStopped", errResp.Message)
	require.IsType(t, &dap.ContinuedEvent{}, c.Next())
}

// The events that handler groups send themselves are ordered with the engine's.
func TestSendEventIsOrderedWithTheEnginesEvents(t *testing.T) {
	sink := dapserver.NewEventSink()
	h := startServer(t, withSink(sink))
	err := dapserver.Register(h.srv, "setBreakpoints",
		func(rc *dapserver.RequestContext, req *dap.SetBreakpointsRequest) (*dap.SetBreakpointsResponse, error) {
			rc.Session().SendEvent(&dap.BreakpointEvent{
				Event: dapwire.EventHeader("breakpoint"),
				Body:  dap.BreakpointEventBody{Reason: "changed", Breakpoint: dap.Breakpoint{Id: 1, Verified: true}},
			})
			h.srv.SendEvent(&dap.OutputEvent{
				Event: dapwire.EventHeader("output"),
				Body:  dap.OutputEventBody{Category: "console", Output: "hello\n"},
			})
			return &dap.SetBreakpointsResponse{Body: dap.SetBreakpointsResponseBody{Breakpoints: []dap.Breakpoint{}}}, nil
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	c.Send(&dap.SetBreakpointsRequest{Request: dapwire.RequestHeader("setBreakpoints")})
	require.IsType(t, &dap.SetBreakpointsResponse{}, c.NextResponse())
	require.IsType(t, &dap.BreakpointEvent{}, c.Next())
	out := daptest.ExpectEvent[*dap.OutputEvent](c)
	require.Equal(t, "hello\n", out.Body.Output)
}

// Events before the client attached are not lost to the server: a client that
// attaches while the program is stopped is told of the stop, after
// configurationDone, with the reason and the coroutine.
func TestAttachWhileStoppedLearnsTheStop(t *testing.T) {
	sink := dapserver.NewEventSink()
	engine := newFakeEngine(debugger.StateStopped)
	engine.set(debugger.StateStopped, &debugger.StopInfo{Reason: debugger.StopBreakpoint, CoroutineID: 3})
	h := startServer(t, withSink(sink), withEngine(engine))

	// The program stopped before anybody attached, and there was another stop and
	// resume before that.
	deliver(sink,
		debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 1},
		debugger.Continued{CoroutineID: 1},
		debugger.Stopped{Reason: debugger.StopBreakpoint, CoroutineID: 3},
	)()

	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "breakpoint", stopped.Body.Reason)
	require.Equal(t, 3, stopped.Body.ThreadId)
	require.True(t, stopped.Body.AllThreadsStopped)
	require.Equal(t, []string{
		"response:initialize", "response:attach", "event:initialized",
		"response:configurationDone", "event:stopped",
	}, h.tr.Summary())

	st := c.Status()
	require.Equal(t, dapwire.StateStopped, st.State)
	require.Equal(t, "breakpoint", st.StopReason)
	require.Equal(t, 3, st.ThreadID)
}

// The stopped event carries the ids of the breakpoints that caused the stop (spec
// 13.4, hitBreakpointIds), both when it is forwarded and when a client that attaches
// later is told of a stop that happened before.
func TestStoppedEventCarriesTheHitBreakpointIDs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := dapserver.NewEventSink()
		h := startServer(t, withSink(sink), withEngine(newFakeEngine(debugger.StateRunning)))

		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()
		wait := deliver(sink, debugger.Stopped{
			Reason:           debugger.StopBreakpoint,
			CoroutineID:      2,
			HitBreakpointIDs: []debugger.BreakpointID{3, 7},
		})
		live := daptest.ExpectEvent[*dap.StoppedEvent](c)
		wait()
		require.Equal(t, []int{3, 7}, live.Body.HitBreakpointIds)
		require.Contains(t, h.lastServerFrame(), `"hitBreakpointIds":[3,7]`)

		// The client goes away and the program stays stopped: the next client is told.
		c.Close()
		synctest.Wait()
		late := h.dial()
		late.Connect(dapwire.AttachArguments{Token: testToken})
		late.ConfigurationDone()
		told := daptest.ExpectEvent[*dap.StoppedEvent](late)
		require.Equal(t, "breakpoint", told.Body.Reason)
		require.Equal(t, 2, told.Body.ThreadId)
		require.Equal(t, []int{3, 7}, told.Body.HitBreakpointIds)
	})
}

// A program that resumed before the client attached has nothing to tell.
func TestAttachWhileRunningHasNoStopToLearn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := dapserver.NewEventSink()
		h := startServer(t, withSink(sink), withEngine(newFakeEngine(debugger.StateRunning)))
		deliver(sink,
			debugger.CoroutineStarted{ID: 1},
			debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 1},
			debugger.Continued{CoroutineID: 1},
		)()

		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()
		synctest.Wait()
		require.Equal(t, []string{
			"response:initialize", "response:attach", "event:initialized", "response:configurationDone",
		}, h.tr.Summary(), "no event is sent for what happened before the attach")
	})
}

// A client that attaches after the program exited is accepted, and is told it:
// exited with the exit code, and terminated, after configurationDone. It can read
// the state too.
func TestAttachAfterExitIsTold(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
	}{
		{"a program that ended normally", nil, 0},
		{"a program that ended with an error", errors.New("boom"), 1},
		{"a program that was terminated", debugger.ErrTerminated, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sink := dapserver.NewEventSink()
			engine := newFakeEngine(debugger.StateExited)
			engine.setStartErr(debugger.ErrExited)
			h := startServer(t, withSink(sink), withEngine(engine))
			deliver(sink, debugger.Exited{Err: tt.err}, debugger.Terminated{})()

			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			c.ConfigurationDone()
			exited := daptest.ExpectEvent[*dap.ExitedEvent](c)
			require.Equal(t, tt.wantCode, exited.Body.ExitCode)
			daptest.ExpectEvent[*dap.TerminatedEvent](c)
			require.Equal(t, dapwire.StateExited, c.Status().State)

			// The server keeps answering: the connection is not closed.
			require.Equal(t, dapwire.StateExited, c.Status().State)
		})
	}
}

// If exited was seen and terminated was not yet, the client is told exited, and
// terminated follows when it comes.
func TestAttachBetweenExitedAndTerminated(t *testing.T) {
	sink := dapserver.NewEventSink()
	engine := newFakeEngine(debugger.StateExited)
	h := startServer(t, withSink(sink), withEngine(engine))
	deliver(sink, debugger.Exited{})()

	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.ExitedEvent](c)

	wait := deliver(sink, debugger.Terminated{})
	daptest.ExpectEvent[*dap.TerminatedEvent](c)
	wait()
}

// Events are sent to an attached client only: not to a peer that is in pre-auth, and
// not to one that is refused.
func TestEventsAreNeverSentBeforeAttach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := dapserver.NewEventSink()
		h := startServer(t, withSink(sink))

		pre := h.dial()
		pre.Initialize() // In pre-auth.
		deliver(sink, debugger.CoroutineStarted{ID: 1}, debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1})()
		synctest.Wait()
		require.Equal(t, []string{"response:initialize"}, h.tr.Summary())

		pre.Attach(dapwire.AttachArguments{Token: testToken})
		pre.ConfigurationDone()
		// Told of the stop: it is a sync from the picture of the program, which has the
		// stop, and not a replay of what happened before it attached.
		require.IsType(t, &dap.StoppedEvent{}, pre.Next())
	})
}

// The sink keeps what the engine delivers before the server attaches to it, and hands
// it over in order.
func TestEventSink(t *testing.T) {
	t.Run("events before the attach are delivered in order", func(t *testing.T) {
		sink := dapserver.NewEventSink()
		sink.Handle(debugger.CoroutineStarted{ID: 1})
		sink.Handle(debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1})

		var got []debugger.Event
		require.NoError(t, sink.Attach(func(ev debugger.Event) { got = append(got, ev) }))
		sink.Handle(debugger.Continued{CoroutineID: 1})

		require.Equal(t, []debugger.Event{
			debugger.CoroutineStarted{ID: 1},
			debugger.Stopped{Reason: debugger.StopEntry, CoroutineID: 1},
			debugger.Continued{CoroutineID: 1},
		}, got)
	})

	t.Run("it attaches once", func(t *testing.T) {
		sink := dapserver.NewEventSink()
		require.NoError(t, sink.Attach(func(debugger.Event) {}))
		require.ErrorIs(t, sink.Attach(func(debugger.Event) {}), dapserver.ErrSinkAttached)
	})

	t.Run("it needs a target", func(t *testing.T) {
		require.Error(t, dapserver.NewEventSink().Attach(nil))
	})

	t.Run("a server can use a sink once", func(t *testing.T) {
		sink := dapserver.NewEventSink()
		startServer(t, withSink(sink))
		_, err := dapserver.New(dapserver.Config{
			Engine:   newFakeEngine(debugger.StateWaiting),
			Listener: daptest.NewListener(),
			Events:   sink,
		})
		require.ErrorIs(t, err, dapserver.ErrSinkAttached)
	})

	t.Run("events that arrive while the kept ones are delivered go after them", func(t *testing.T) {
		sink := dapserver.NewEventSink()
		for i := range 100 {
			sink.Handle(debugger.CoroutineStarted{ID: uint32(i + 1)})
		}
		var got []uint32
		inside := make(chan struct{})
		release := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- sink.Attach(func(ev debugger.Event) {
				got = append(got, ev.(debugger.CoroutineStarted).ID)
				if len(got) == 50 {
					close(inside)
					<-release
				}
			})
		}()
		<-inside
		for i := 100; i < 150; i++ {
			sink.Handle(debugger.CoroutineStarted{ID: uint32(i + 1)}) // Kept: the kept ones are being delivered.
		}
		close(release)
		require.NoError(t, <-done)
		sink.Handle(debugger.CoroutineStarted{ID: 151})

		want := make([]uint32, 151)
		for i := range want {
			want[i] = uint32(i + 1)
		}
		require.Equal(t, want, got)
	})
}

// A handler that can run long is registered DoNotHoldEvents, and then the events go
// out while it runs; for every other handler they wait for its response.
func TestDoNotHoldEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := dapserver.NewEventSink()
		h := startServer(t, withSink(sink))
		unheldStarted, unheldRelease := make(chan struct{}), make(chan struct{})
		heldStarted, heldRelease := make(chan struct{}), make(chan struct{})
		err := dapserver.Register(h.srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				close(unheldStarted)
				<-unheldRelease
				return &dap.EvaluateResponse{}, nil
			}, dapserver.DoNotHoldEvents())
		require.NoError(t, err)
		err = dapserver.Register(h.srv, "stackTrace",
			func(rc *dapserver.RequestContext, req *dap.StackTraceRequest) (*dap.StackTraceResponse, error) {
				close(heldStarted)
				<-heldRelease
				return &dap.StackTraceResponse{Body: dap.StackTraceResponseBody{StackFrames: []dap.StackFrame{}}}, nil
			})
		require.NoError(t, err)

		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()

		// An event that comes while an unheld handler runs is written at once.
		evalSeq := c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
		<-unheldStarted
		wait := deliver(sink, debugger.CoroutineStarted{ID: 5})
		thread := daptest.ExpectEvent[*dap.ThreadEvent](c)
		wait()
		require.Equal(t, 5, thread.Body.ThreadId)
		close(unheldRelease)
		require.Equal(t, evalSeq, c.NextResponse().GetResponse().RequestSeq)

		// An event that comes while a normal handler runs waits for its response.
		stackSeq := c.Send(&dap.StackTraceRequest{Request: dapwire.RequestHeader("stackTrace")})
		<-heldStarted
		deliver(sink, debugger.CoroutineStarted{ID: 6})()
		c.SetTimeout(time.Second)
		msg, err := c.TryRead()
		require.NoError(t, err)
		require.Nil(t, msg, "the event was written while the handler ran")
		c.SetTimeout(daptest.DefaultTimeout)

		close(heldRelease)
		require.Equal(t, stackSeq, c.NextResponse().GetResponse().RequestSeq)
		thread = daptest.ExpectEvent[*dap.ThreadEvent](c)
		require.Equal(t, 6, thread.Body.ThreadId)
	})
}
