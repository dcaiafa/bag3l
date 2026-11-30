package dapserver_test

import (
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// configurationDone starts the program, with the client's stopOnEntry, and succeeds
// when there is nothing to start.
func TestConfigurationDone(t *testing.T) {
	t.Run("starts the program with stopOnEntry", func(t *testing.T) {
		engine := newFakeEngine(debugger.StateWaiting)
		h := startServer(t, withEngine(engine))
		c := h.dial()
		c.Initialize()
		c.Attach(dapwire.AttachArguments{Token: testToken, StopOnEntry: true})
		c.ConfigurationDone()
		require.Equal(t, []debugger.StartOptions{{StopOnEntry: true}}, engine.StartOptions())
	})

	t.Run("starts the program without it by default", func(t *testing.T) {
		engine := newFakeEngine(debugger.StateWaiting)
		h := startServer(t, withEngine(engine))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()
		require.Equal(t, []debugger.StartOptions{{StopOnEntry: false}}, engine.StartOptions())
	})

	t.Run("launch asks for it the same way", func(t *testing.T) {
		engine := newFakeEngine(debugger.StateWaiting)
		h := startServer(t, withEngine(engine))
		c := h.dial()
		c.Initialize()
		c.Launch(dapwire.AttachArguments{Token: testToken, StopOnEntry: true})
		c.ConfigurationDone()
		require.Equal(t, []debugger.StartOptions{{StopOnEntry: true}}, engine.StartOptions())
	})

	tolerated := []struct {
		name string
		err  error
	}{
		{"a program that is running already", debugger.ErrAlreadyStarted},
		{"a program that has exited", debugger.ErrExited},
		{"an error wrapping that of a program running already", errors.Join(errors.New("x"), debugger.ErrAlreadyStarted)},
	}
	for _, tt := range tolerated {
		t.Run("is a no-op for "+tt.name, func(t *testing.T) {
			engine := newFakeEngine(debugger.StateRunning)
			engine.setStartErr(tt.err)
			h := startServer(t, withEngine(engine))
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			resp := c.Call(&dap.ConfigurationDoneRequest{Request: dapwire.RequestHeader("configurationDone")})
			require.IsType(t, &dap.ConfigurationDoneResponse{}, resp)
			require.True(t, resp.GetResponse().Success)
		})
	}

	t.Run("fails if the engine cannot start the program, and the events wait", func(t *testing.T) {
		sink := dapserver.NewEventSink()
		engine := newFakeEngine(debugger.StateWaiting)
		engine.setStartErr(errors.New("cannot start"))
		h := startServer(t, withEngine(engine), withSink(sink))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})

		errResp, ok := c.Call(&dap.ConfigurationDoneRequest{Request: dapwire.RequestHeader("configurationDone")}).(*dap.ErrorResponse)
		require.True(t, ok)
		require.Contains(t, errResp.Body.Error.Format, "cannot start")

		// The client is not configured: an event still waits.
		deliver(sink, debugger.CoroutineStarted{ID: 1})()
		c.Status()
		require.NotContains(t, h.tr.Summary(), "event:thread")

		// A second try that succeeds configures it, and releases the event.
		engine.setStartErr(nil)
		c.ConfigurationDone()
		require.IsType(t, &dap.ThreadEvent{}, c.Next())
	})

	t.Run("a second configurationDone is a no-op", func(t *testing.T) {
		engine := newFakeEngine(debugger.StateRunning)
		h := startServer(t, withEngine(engine))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.ConfigurationDone()
		engine.setStartErr(debugger.ErrAlreadyStarted)
		c.ConfigurationDone()
		require.Equal(t, []string{"Start", "Start"}, engine.Calls())
	})
}

// A client that goes away cleanly, with a disconnect that does not terminate: the
// hooks run first (they remove the breakpoints), then the program is resumed, then
// the response, and the connection is closed. Absent terminateDebuggee means this.
func TestDisconnectDetaches(t *testing.T) {
	arguments := []struct {
		name string
		args *dap.DisconnectArguments
	}{
		{"no arguments", nil},
		{"terminateDebuggee false", &dap.DisconnectArguments{TerminateDebuggee: false}},
		{"restart and suspendDebuggee are ignored", &dap.DisconnectArguments{Restart: true, SuspendDebuggee: true}},
	}
	for _, tt := range arguments {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				engine := newFakeEngine(debugger.StateStopped)
				h := startServer(t, withEngine(engine))
				h.srv.OnDetach(func(*dapserver.Session) { engine.Mark("hook:detach") })
				h.srv.OnConnectionLost(func(*dapserver.Session) { engine.Mark("hook:lost") })

				c := h.dial()
				c.Connect(dapwire.AttachArguments{Token: testToken})
				resp := c.Call(&dap.DisconnectRequest{Request: dapwire.RequestHeader("disconnect"), Arguments: tt.args})
				require.IsType(t, &dap.DisconnectResponse{}, resp)
				require.True(t, resp.GetResponse().Success)
				require.Error(t, c.ExpectClosed())
				synctest.Wait()

				// The hook, then the program is started (if it never was) and continued
				// (if it is stopped), and no hook for a lost connection.
				require.Equal(t, []string{"hook:detach", "Start", "Continue"}, engine.Calls())
				require.Equal(t, []debugger.StartOptions{{}}, engine.StartOptions())

				// The listener keeps accepting.
				again := h.dial()
				again.Connect(dapwire.AttachArguments{Token: testToken})
			})
		})
	}
}

// A disconnect that detaches ends the handlers before it touches anything else: the
// one that runs is told to stop (its context is cancelled) and is waited for, the
// ones that wait never run, and only then do the detach hooks run and the program
// resume. A setBreakpoints that was pipelined behind a slow request cannot install
// breakpoints for a client that is gone, behind the hook that removed them all.
func TestDisconnectEndsTheHandlersBeforeTheHooksRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := newFakeEngine(debugger.StateStopped)
		h := startServer(t, withEngine(engine))
		started := make(chan struct{})
		release := make(chan struct{})
		err := dapserver.Register(h.srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				close(started)
				select {
				case <-rc.Context().Done():
					engine.Mark("evaluate:cancelled")
				case <-release:
					engine.Mark("evaluate:finished by itself")
				}
				return &dap.EvaluateResponse{}, nil
			})
		require.NoError(t, err)
		err = dapserver.Register(h.srv, "setBreakpoints",
			func(rc *dapserver.RequestContext, req *dap.SetBreakpointsRequest) (*dap.SetBreakpointsResponse, error) {
				engine.Mark("setBreakpoints:ran")
				return &dap.SetBreakpointsResponse{Body: dap.SetBreakpointsResponseBody{Breakpoints: []dap.Breakpoint{}}}, nil
			})
		require.NoError(t, err)
		// What the hook does lets the slow handler go on, if it is still running.
		h.srv.OnDetach(func(*dapserver.Session) {
			engine.Mark("hook:detach")
			close(release)
		})

		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
		<-started
		c.Send(&dap.SetBreakpointsRequest{Request: dapwire.RequestHeader("setBreakpoints")})

		// The requests that were not answered stay unanswered: the response to the
		// disconnect is the first thing the client gets.
		require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
		require.Error(t, c.ExpectClosed())
		synctest.Wait()

		require.Equal(t, []string{"evaluate:cancelled", "hook:detach", "Start", "Continue"}, engine.Calls())
	})
}

// What a program that needs nothing says is tolerated when a client detaches, and
// what is unexpected is logged.
func TestDisconnectToleratesWhatTheEngineSays(t *testing.T) {
	tolerated := []struct {
		name     string
		startErr error
		contErr  error
	}{
		{"already started and not stopped", debugger.ErrAlreadyStarted, debugger.ErrNotStopped},
		{"exited", debugger.ErrExited, debugger.ErrExited},
		{"not started", nil, debugger.ErrNotStarted},
	}
	for _, tt := range tolerated {
		t.Run(tt.name, func(t *testing.T) {
			engine := newFakeEngine(debugger.StateRunning)
			engine.setStartErr(tt.startErr)
			engine.setContinueErr(tt.contErr)
			h := startServer(t, withEngine(engine))
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
			require.Error(t, c.ExpectClosed())
			require.Empty(t, h.logs.Messages())
		})
	}

	t.Run("an unexpected error is logged, and the client is still answered", func(t *testing.T) {
		engine := newFakeEngine(debugger.StateRunning)
		engine.setContinueErr(errors.New("engine on fire"))
		h := startServer(t, withEngine(engine), expectingLogs())
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
		require.Len(t, h.logs.Messages(), 1)
		require.Contains(t, h.logs.Messages()[0], "engine on fire")
	})
}

// disconnect with terminateDebuggee, and terminate: the program is terminated, not
// resumed, and the connection is closed after terminated has been sent.
func TestTerminate(t *testing.T) {
	requests := []struct {
		name string
		req  func() dap.RequestMessage
		resp dap.ResponseMessage
	}{
		{"disconnect with terminateDebuggee", func() dap.RequestMessage {
			return &dap.DisconnectRequest{
				Request:   dapwire.RequestHeader("disconnect"),
				Arguments: &dap.DisconnectArguments{TerminateDebuggee: true},
			}
		}, &dap.DisconnectResponse{}},
		{"terminate", func() dap.RequestMessage {
			return &dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")}
		}, &dap.TerminateResponse{}},
	}
	for _, tt := range requests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				sink := dapserver.NewEventSink()
				engine := newFakeEngine(debugger.StateStopped)
				h := startServer(t, withEngine(engine), withSink(sink))
				var hookCalls []string
				var mu sync.Mutex
				h.srv.OnDetach(func(*dapserver.Session) { mu.Lock(); hookCalls = append(hookCalls, "detach"); mu.Unlock() })
				h.srv.OnConnectionLost(func(*dapserver.Session) { mu.Lock(); hookCalls = append(hookCalls, "lost"); mu.Unlock() })

				// The engine ends the program: its event goroutine delivers the events, while
				// the request is still being handled.
				engine.setTerminateFn(func() {
					deliver(sink,
						debugger.Continued{CoroutineID: 1},
						debugger.Exited{Err: debugger.ErrTerminated},
						debugger.Terminated{},
					)
				})

				c := h.dial()
				c.Connect(dapwire.AttachArguments{Token: testToken})
				c.ConfigurationDone()
				resp := c.Call(tt.req())
				require.IsType(t, tt.resp, resp)
				require.True(t, resp.GetResponse().Success)

				// The events follow the response, and then the connection is closed.
				require.Error(t, c.DrainUntilClosed())
				synctest.Wait()

				summary := h.tr.Summary()
				require.Equal(t, "response:"+tt.req().GetRequest().Command, summary[4])
				events := summary[5:]
				require.Equal(t, []string{"event:continued", "event:exited", "event:terminated"}, events)
				require.Equal(t, "event:terminated", events[len(events)-1], "terminated is the last thing the client is told")
				require.Equal(t, []string{"Start", "Terminate"}, engine.Calls(),
					"configurationDone started the program, and then it was terminated, not resumed")

				mu.Lock()
				require.Equal(t, []string{"lost"}, hookCalls, "the session did not detach")
				mu.Unlock()
			})
		})
	}
}

// If the client closes the connection itself after terminate, the session ends.
func TestTerminateThenTheClientCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		engine := newFakeEngine(debugger.StateRunning)
		h := startServer(t, withEngine(engine))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		require.IsType(t, &dap.TerminateResponse{}, c.Call(&dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")}))
		c.Close()
		synctest.Wait()
		require.Equal(t, []string{"Terminate"}, engine.Calls())
	})
}

// terminate after the program has exited has nothing to end and no terminated to
// wait for, since the client has been told already, or is owed it. The request is
// answered and the connection is closed, once what is owed has been sent.
func TestTerminateAfterTheProgramExited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := dapserver.NewEventSink()
		engine := newFakeEngine(debugger.StateExited)
		h := startServer(t, withEngine(engine), withSink(sink))
		deliver(sink, debugger.Exited{}, debugger.Terminated{})()
		terminate := func() dap.RequestMessage {
			return &dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")}
		}

		// A client that has been told of the end of the program.
		told := h.dial()
		told.Connect(dapwire.AttachArguments{Token: testToken})
		told.ConfigurationDone()
		daptest.ExpectEvent[*dap.ExitedEvent](told)
		daptest.ExpectEvent[*dap.TerminatedEvent](told)
		resp := told.Call(terminate())
		require.IsType(t, &dap.TerminateResponse{}, resp)
		require.True(t, resp.GetResponse().Success)
		require.Error(t, told.ExpectClosed())
		synctest.Wait() // The session is over, and the slot is free.

		// One that asks before it has configured is owed exited and terminated: they
		// come after the response, and the connection is closed after them.
		owed := h.dial()
		owed.Connect(dapwire.AttachArguments{Token: testToken})
		resp = owed.Call(terminate())
		require.IsType(t, &dap.TerminateResponse{}, resp)
		require.True(t, resp.GetResponse().Success)
		daptest.ExpectEvent[*dap.ExitedEvent](owed)
		daptest.ExpectEvent[*dap.TerminatedEvent](owed)
		require.Error(t, owed.ExpectClosed())
	})
}

// A program that is stopped when the client detaches is resumed, and a pause that
// was still on its way is resumed when it arrives, so the program is never left
// stopped with nobody to continue it.
func TestDetachResumesAStopThatArrivesLater(t *testing.T) {
	sink := dapserver.NewEventSink()
	engine := newFakeEngine(debugger.StateRunning)
	engine.setContinueErr(debugger.ErrNotStopped) // The pause has not arrived yet.
	h := startServer(t, withEngine(engine), withSink(sink))
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Error(t, c.ExpectClosed())
	require.Equal(t, 1, countCalls(engine.Calls(), "Continue"))

	// The stop arrives: nobody is attached, and the program is resumed (which the
	// engine reports, as it does).
	engine.setContinueErr(nil)
	deliver(sink, debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 1})()
	require.Equal(t, 2, countCalls(engine.Calls(), "Continue"))
	deliver(sink, debugger.Continued{CoroutineID: 1})()

	// A client that attaches again finds the program running, and a stop that
	// arrives with a client attached is not resumed behind its back.
	again := h.dial()
	again.Connect(dapwire.AttachArguments{Token: testToken})
	again.ConfigurationDone()
	wait := deliver(sink, debugger.Stopped{Reason: debugger.StopBreakpoint, CoroutineID: 1})
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](again)
	wait()
	require.Equal(t, "breakpoint", stopped.Body.Reason)
	require.Equal(t, 2, countCalls(engine.Calls(), "Continue"))
}

// The pause that arrives while the server resumes the program for a client that is
// detaching is resumed too, and not told to the client that is leaving.
func TestDetachResumesAStopThatArrivesWhileResuming(t *testing.T) {
	sink := dapserver.NewEventSink()
	engine := newFakeEngine(debugger.StateRunning)
	engine.setContinueErr(debugger.ErrNotStopped)
	h := startServer(t, withEngine(engine), withSink(sink))
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	c.ConfigurationDone()

	// While the detach calls Continue, the pause that was on its way happens, and its
	// event is delivered by the engine's goroutine.
	var delivered atomic.Bool // Not a sync.Once: the hub calls Continue again from the delivery.
	engine.setContinueFn(func() {
		if delivered.CompareAndSwap(false, true) {
			deliver(sink, debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 1})()
		}
	})
	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Error(t, c.DrainUntilClosed())

	// The stop was resumed by the hub: a Continue for the detach, and one for the stop.
	require.Equal(t, 2, countCalls(engine.Calls(), "Continue"))
	for _, word := range h.tr.Summary() {
		require.NotEqual(t, "event:stopped", word, "the client that left was told of the stop")
	}
}

// After a connection that is lost, a stop is not resumed: the state is preserved
// until a client comes back.
func TestStopAfterAConnectionLostIsNotResumed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := dapserver.NewEventSink()
		engine := newFakeEngine(debugger.StateRunning)
		h := startServer(t, withEngine(engine), withSink(sink))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.Close()
		synctest.Wait()

		deliver(sink, debugger.Stopped{Reason: debugger.StopPause, CoroutineID: 1})()
		require.Empty(t, engine.Calls())
	})
}

// The hooks run in the order of their registration, around the session: the attach
// hooks before the response to attach is sent, with the options of the client.
func TestLifecycleHooks(t *testing.T) {
	t.Run("attach hooks run before the response, in order, with the session", func(t *testing.T) {
		h := startServer(t)
		var mu sync.Mutex
		var log []string
		var sessions []*dapserver.Session
		add := func(label string) {
			h.srv.OnAttach(func(s *dapserver.Session) {
				mu.Lock()
				defer mu.Unlock()
				log = append(log, label+" after "+lastWord(h.tr.Summary()))
				sessions = append(sessions, s)
			})
		}
		add("first")
		add("second")

		c := h.dial()
		c.Initialize()
		c.Attach(dapwire.AttachArguments{Token: testToken, ForwardOutput: true, SourceReferences: true})

		mu.Lock()
		defer mu.Unlock()
		// The hooks ran when the response to initialize was the last thing sent.
		require.Equal(t, []string{"first after response:initialize", "second after response:initialize"}, log)
		require.Len(t, sessions, 2)
		require.Same(t, sessions[0], sessions[1])
		require.Equal(t, uint64(1), sessions[0].ID())
		require.Equal(t, dapserver.SessionOptions{ForwardOutput: true, SourceReferences: true}, sessions[0].Options())
		require.Equal(t, "client-1", sessions[0].RemoteAddr())
		require.Equal(t, "daptest", sessions[0].Client().ClientID)
	})

	t.Run("every attach is paired with one detach or one lost", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			var mu sync.Mutex
			counts := map[string]int{}
			hook := func(kind string) func(*dapserver.Session) {
				return func(*dapserver.Session) { mu.Lock(); counts[kind]++; mu.Unlock() }
			}
			h.srv.OnAttach(hook("attach"))
			h.srv.OnDetach(hook("detach"))
			h.srv.OnConnectionLost(hook("lost"))

			for i := range 12 {
				c := h.dial()
				c.Connect(dapwire.AttachArguments{Token: testToken})
				switch i % 3 {
				case 0:
					c.Disconnect(false)
				case 1:
					c.Close()
				case 2:
					c.Call(&dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")})
					c.Close()
				}
				synctest.Wait()
			}
			mu.Lock()
			defer mu.Unlock()
			require.Equal(t, map[string]int{"attach": 12, "detach": 4, "lost": 8}, counts)
		})
	})

	t.Run("the hooks of a session end before the next session attaches", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			var mu sync.Mutex
			var order []string
			h.srv.OnAttach(func(s *dapserver.Session) { mu.Lock(); order = append(order, "attach"); mu.Unlock() })
			h.srv.OnConnectionLost(func(s *dapserver.Session) { mu.Lock(); order = append(order, "lost"); mu.Unlock() })
			for range 5 {
				c := h.dial()
				c.Connect(dapwire.AttachArguments{Token: testToken})
				c.Close()
				synctest.Wait() // The server has noticed that the client is gone.
			}
			mu.Lock()
			defer mu.Unlock()
			require.Equal(t, []string{
				"attach", "lost", "attach", "lost", "attach", "lost", "attach", "lost", "attach", "lost",
			}, order)
		})
	})

	t.Run("a hook that panics is logged and the others run", func(t *testing.T) {
		h := startServer(t, expectingLogs())
		ran := false
		h.srv.OnAttach(func(*dapserver.Session) { panic("hook broke") })
		h.srv.OnAttach(func(*dapserver.Session) { ran = true })
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		require.True(t, ran)
		logged := h.logs.Messages()
		require.Len(t, logged, 1)
		require.Contains(t, logged[0], "hook broke")
		require.Contains(t, logged[0], "attach")
	})

	t.Run("no hook runs when the server is closed", func(t *testing.T) {
		h := startServer(t)
		var mu sync.Mutex
		var calls []string
		h.srv.OnDetach(func(*dapserver.Session) { mu.Lock(); calls = append(calls, "detach"); mu.Unlock() })
		h.srv.OnConnectionLost(func(*dapserver.Session) { mu.Lock(); calls = append(calls, "lost"); mu.Unlock() })
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		require.NoError(t, h.srv.Close())
		require.Error(t, c.ExpectClosed())
		mu.Lock()
		defer mu.Unlock()
		require.Empty(t, calls)
	})

	t.Run("a hook can be registered after the server started", func(t *testing.T) {
		h := startServer(t)
		first := h.dial()
		first.Connect(dapwire.AttachArguments{Token: testToken})
		first.Disconnect(false)
		require.Error(t, first.ExpectClosed())

		attached := make(chan struct{}, 1)
		h.srv.OnAttach(func(*dapserver.Session) { attached <- struct{}{} })
		second := h.dial()
		second.Connect(dapwire.AttachArguments{Token: testToken})
		<-attached
	})
}

func lastWord(summary []string) string {
	if len(summary) == 0 {
		return "nothing"
	}
	return summary[len(summary)-1]
}

// bag3l/status says what the program is doing, who it is, and which protocol the
// debuggee speaks.
func TestStatus(t *testing.T) {
	workDir, err := os.Getwd()
	require.NoError(t, err)

	tests := []struct {
		name       string
		state      debugger.State
		stop       *debugger.StopInfo
		wantState  string
		wantReason string
		wantThread int
	}{
		{"created", debugger.StateCreated, nil, "waiting", "", 0},
		{"waiting at the gate", debugger.StateWaiting, nil, "waiting", "", 0},
		{"running", debugger.StateRunning, nil, "running", "", 0},
		{"on its way to a stop", debugger.StateStopping, nil, "running", "", 0},
		{"stopped", debugger.StateStopped, &debugger.StopInfo{Reason: debugger.StopBreakpoint, CoroutineID: 5}, "stopped", "breakpoint", 5},
		{"stopped by a pause, idle", debugger.StateStopped, &debugger.StopInfo{Reason: debugger.StopPause, CoroutineID: 2, Idle: true}, "stopped", "pause", 2},
		{"stopped but being resumed", debugger.StateStopped, nil, "running", "", 0},
		{"exited", debugger.StateExited, nil, "exited", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := newFakeEngine(tt.state)
			engine.set(tt.state, tt.stop)
			h := startServer(t, withEngine(engine), withProgram(dapserver.ProgramInfo{
				Path:      "prog.b3",
				Args:      []string{"a", "b c"},
				WorkDir:   "/work/dir",
				VMVersion: "v9.9.9",
			}))
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			st := c.Status()
			require.Equal(t, dapwire.StatusBody{
				State:            tt.wantState,
				StopReason:       tt.wantReason,
				ThreadID:         tt.wantThread,
				Program:          "prog.b3",
				Args:             []string{"a", "b c"},
				WorkingDirectory: "/work/dir",
				VMVersion:        "v9.9.9",
				ProtocolVersion:  dapwire.ProtocolVersion,
			}, st)
		})
	}

	t.Run("defaults", func(t *testing.T) {
		h := startServer(t, withProgram(dapserver.ProgramInfo{Path: "x.b3"}))
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		st := c.Status()
		require.Equal(t, workDir, st.WorkingDirectory, "the working directory is asked of the system")
		require.Equal(t, "devel", st.VMVersion, "a test binary has no module version")
		require.NotNil(t, st.Args)
		require.Empty(t, st.Args)
		require.Equal(t, 1, st.ProtocolVersion)

		// An empty list is [] on the wire, never null.
		frame := h.lastServerFrame()
		require.Contains(t, frame, `"args":[]`)
	})

	t.Run("it is a custom request that reaches the wire through the codec", func(t *testing.T) {
		h := startServer(t)
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		seq := c.Send(&dapwire.StatusRequest{Request: dapwire.RequestHeader(dapwire.CmdStatus)})
		resp, ok := c.NextResponse().(*dapwire.StatusResponse)
		require.True(t, ok)
		require.Equal(t, seq, resp.RequestSeq)
		require.Equal(t, dapwire.CmdStatus, resp.Command)
		require.True(t, resp.Success)
	})

	t.Run("the args of the config are copied", func(t *testing.T) {
		args := []string{"one"}
		h := startServer(t, withProgram(dapserver.ProgramInfo{Path: "x.b3", Args: args}))
		args[0] = "changed"
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		require.Equal(t, []string{"one"}, c.Status().Args)
	})
}
