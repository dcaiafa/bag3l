package dapserver_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// attached starts a server and attaches a client to it.
func attached(t *testing.T, opts ...harnessOption) (*harness, *daptest.Client) {
	t.Helper()
	h := startServer(t, opts...)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	return h, c
}

// Every command that nothing handles gets an error response with the request's own
// seq and command: the ones go-dap knows and the server does not implement, and the
// ones that no codec knows, custom or not.
func TestUnregisteredCommandsGetAnErrorResponse(t *testing.T) {
	commands := []string{
		"stackTrace", "evaluate", "threads", "variables", "scopes", "next", "stepIn", "stepOut",
		"continue", "pause", "setBreakpoints", "setVariable", "disassemble", "source",
		"readMemory", "writeMemory", "restart", "cancel", "modules", "loadedSources",
		"bag3l/nope", "bag3l/coroutines", "bag3l/functions", "bag3l/functionAt", "bag3l/packages",
		"nonsense", "x",
	}
	_, c := attached(t)
	for _, command := range commands {
		seq := c.Send(daptest.Request(command))
		resp := c.NextResponse()
		errResp, ok := resp.(*dap.ErrorResponse)
		require.True(t, ok, "%s: %T", command, resp)
		require.Equal(t, seq, errResp.RequestSeq, command)
		require.Equal(t, command, errResp.Command)
		require.False(t, errResp.Success)
		require.Equal(t, "unsupported request", errResp.Message, command)
		require.NotNil(t, errResp.Body.Error, command)
		require.Equal(t, dapwire.ErrIDUnsupported, errResp.Body.Error.Id)
		require.Contains(t, errResp.Body.Error.Format, command)
		require.False(t, errResp.Body.Error.ShowUser)
	}
	require.Equal(t, dapwire.StateWaiting, c.Status().State, "the session goes on")
}

// A request that cannot be decoded is answered too, when it has a seq: arguments of
// the wrong type, a missing command.
func TestUndecodableRequestsAreAnswered(t *testing.T) {
	h, c := attached(t)
	_ = h

	// Arguments of the wrong JSON type for a command go-dap knows.
	require.NoError(t, c.SendRaw([]byte(requestFrame(40, "continue", `{"threadId":"x"}`))))
	errResp := c.NextResponse().(*dap.ErrorResponse)
	require.Equal(t, 40, errResp.RequestSeq)
	require.Equal(t, "continue", errResp.Command)
	require.Equal(t, "invalid request", errResp.Message)
	require.Equal(t, dapwire.ErrIDInvalidRequest, errResp.Body.Error.Id)
	require.Contains(t, errResp.Body.Error.Format, "continue")

	// Arguments that are not an object.
	require.NoError(t, c.SendRaw([]byte(requestFrame(41, "threads", `5`))))
	errResp = c.NextResponse().(*dap.ErrorResponse)
	require.Equal(t, 41, errResp.RequestSeq)

	// No command.
	require.NoError(t, c.SendRaw([]byte(frameOf(`{"seq":42,"type":"request"}`))))
	errResp = c.NextResponse().(*dap.ErrorResponse)
	require.Equal(t, 42, errResp.RequestSeq)
	require.Equal(t, "", errResp.Command)
	require.Equal(t, "unsupported request", errResp.Message)

	// The session goes on.
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
}

// What the server cannot make sense of after the attach ends the connection, like a
// connection that is lost.
func TestUnanswerableMessagesEndTheSession(t *testing.T) {
	tests := []struct {
		name string
		send string
	}{
		{"malformed JSON", frameOf(`{"seq":`)},
		{"an empty body", frameOf(``)},
		{"an array", frameOf(`[]`)},
		{"an unknown type", frameOf(`{"seq":1,"type":"nope"}`)},
		{"a response", frameOf(`{"seq":1,"type":"response","request_seq":1,"success":true,"command":"x"}`)},
		{"an event", frameOf(`{"seq":1,"type":"event","event":"stopped"}`)},
		{"a bad header", "Content-Length: nope\r\n\r\n{}"},
		{"an over-limit frame", "Content-Length: 16777217\r\n\r\n"},
		{"a frame header over 512 bytes", "X: " + strings.Repeat("a", 600) + "\r\n\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				lost := make(chan *dapserver.Session, 1)
				h := startServer(t, expectingLogs())
				h.srv.OnConnectionLost(func(s *dapserver.Session) { lost <- s })
				c := h.dial()
				c.Connect(dapwire.AttachArguments{Token: testToken})

				var wg sync.WaitGroup
				wg.Go(func() { _ = c.SendRaw([]byte(tt.send)) })
				require.Error(t, c.ExpectClosed())
				c.Close()
				wg.Wait()
				require.NotNil(t, <-lost, "the connection-lost hooks run")

				// The hooks run while the session still holds the slot, which is released
				// after them: a client that came before that would be refused as busy.
				synctest.Wait()

				// The listener accepts a client again.
				again := h.dial()
				again.Connect(dapwire.AttachArguments{Token: testToken})
			})
		})
	}
}

// A message over 16 MiB is refused from its header: the connection is closed
// without the body being read. The limit after the attach is not the limit before:
// a message of 5 MiB is read and answered.
func TestAttachedSizeLimit(t *testing.T) {
	t.Run("5 MiB is read and answered", func(t *testing.T) {
		_, c := attached(t)
		pad := strings.Repeat("p", 5<<20)
		require.NoError(t, c.SendRaw([]byte(requestFrame(7, "bag3l/nope", fmt.Sprintf(`{"pad":%q}`, pad)))))
		errResp := c.NextResponse().(*dap.ErrorResponse)
		require.Equal(t, 7, errResp.RequestSeq)
		require.Equal(t, "bag3l/nope", errResp.Command)
	})

	t.Run("over 16 MiB closes without a body", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t, expectingLogs())
			c := h.dial()
			c.Connect(dapwire.AttachArguments{Token: testToken})
			// Only the header: if the server wanted the body, this would never be read.
			var wg sync.WaitGroup
			wg.Go(func() { _ = c.SendRaw([]byte("Content-Length: 16777217\r\n\r\n")) })
			require.Error(t, c.ExpectClosed())
			c.Close()
			wg.Wait()
		})
	})
}

// Handlers are registered with a typed request and response; the server fills in
// the header of the response.
func TestRegisterTypedHandler(t *testing.T) {
	h := startServer(t)
	var seen struct {
		seq     int
		command string
		opts    dapserver.SessionOptions
		client  dap.InitializeRequestArguments
		args    dap.StackTraceArguments
	}
	err := dapserver.Register(h.srv, "stackTrace",
		func(rc *dapserver.RequestContext, req *dap.StackTraceRequest) (*dap.StackTraceResponse, error) {
			seen.seq = rc.Seq()
			seen.command = rc.Command()
			seen.opts = rc.Session().Options()
			seen.client = rc.Session().Client()
			seen.args = req.Arguments
			return &dap.StackTraceResponse{
				Body: dap.StackTraceResponseBody{
					StackFrames: []dap.StackFrame{{Id: 1, Name: "main", Line: 3, Column: 1}},
					TotalFrames: 1,
				},
			}, nil
		})
	require.NoError(t, err)

	c := h.dial()
	c.Initialize()
	c.Attach(dapwire.AttachArguments{Token: testToken, StopOnEntry: true, ForwardOutput: true, SourceReferences: true})

	seq := c.Send(&dap.StackTraceRequest{
		Request:   dapwire.RequestHeader("stackTrace"),
		Arguments: dap.StackTraceArguments{ThreadId: 1, Levels: 20},
	})
	resp, ok := c.NextResponse().(*dap.StackTraceResponse)
	require.True(t, ok)
	require.Equal(t, seq, resp.RequestSeq)
	require.Equal(t, "stackTrace", resp.Command)
	require.True(t, resp.Success)
	require.Len(t, resp.Body.StackFrames, 1)
	require.Equal(t, "main", resp.Body.StackFrames[0].Name)

	require.Equal(t, seq, seen.seq)
	require.Equal(t, "stackTrace", seen.command)
	require.Equal(t, dapserver.SessionOptions{StopOnEntry: true, ForwardOutput: true, SourceReferences: true}, seen.opts)
	require.Equal(t, 1, seen.args.ThreadId)
	require.Equal(t, 20, seen.args.Levels)
	require.True(t, seen.client.LinesStartAt1)
	require.Equal(t, "daptest", seen.client.ClientID)
}

func TestRegisterRefusals(t *testing.T) {
	h := startServer(t)
	handler := func(rc *dapserver.RequestContext, req *dap.ThreadsRequest) (*dap.ThreadsResponse, error) {
		return &dap.ThreadsResponse{}, nil
	}
	require.NoError(t, dapserver.Register(h.srv, "threads", handler))

	err := dapserver.Register(h.srv, "threads", handler)
	require.Error(t, err, "a command has one handler")
	require.Contains(t, err.Error(), "already")

	for _, command := range []string{"initialize", "attach", "launch", "configurationDone", "disconnect", "terminate"} {
		err = dapserver.Register(h.srv, command, handler)
		require.Error(t, err, command)
		require.Contains(t, err.Error(), "handled by the server itself")
	}

	// bag3l/status is registered by the server, with the same call.
	require.Error(t, dapserver.Register(h.srv, dapwire.CmdStatus, handler))

	require.Error(t, dapserver.Register[*dap.ThreadsRequest, *dap.ThreadsResponse](h.srv, "x", nil))
	require.Error(t, dapserver.Register(h.srv, "", handler))
}

// A handler that could never be called, or that is written for the wrong request,
// is found when it is registered: a command that the codec cannot decode never
// reaches a handler (a typo, or a custom request whose message types nobody added to
// dapwire.NewCodec), and a handler for the wrong type fails on every request.
func TestRegisterChecksTheCommandAgainstTheCodec(t *testing.T) {
	h := startServer(t)
	handler := func(rc *dapserver.RequestContext, req *dap.ThreadsRequest) (*dap.ThreadsResponse, error) {
		return &dap.ThreadsResponse{}, nil
	}

	err := dapserver.Register(h.srv, "thread", handler) // A typo.
	require.Error(t, err)
	require.Contains(t, err.Error(), "does not know the command")

	err = dapserver.Register(h.srv, "bag3l/nope", handler) // A custom request that is not in the codec.
	require.Error(t, err)
	require.Contains(t, err.Error(), "dapwire.NewCodec")

	err = dapserver.Register(h.srv, "stackTrace", handler) // The wrong request type.
	require.Error(t, err)
	require.Contains(t, err.Error(), "written for *dap.ThreadsRequest")
	require.Contains(t, err.Error(), "*dap.StackTraceRequest")

	raw := func(rc *dapserver.RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error) {
		return &dap.ThreadsResponse{}, nil
	}
	require.Error(t, h.srv.Handle("nope", raw), "a raw handler needs a command that the codec knows too")
	require.NoError(t, h.srv.Handle("threads", raw), "a raw handler can handle any request")

	// A failed registration left nothing behind: the right one works.
	require.NoError(t, dapserver.Register(h.srv, "stackTrace",
		func(rc *dapserver.RequestContext, req *dap.StackTraceRequest) (*dap.StackTraceResponse, error) {
			return &dap.StackTraceResponse{Body: dap.StackTraceResponseBody{StackFrames: []dap.StackFrame{}}}, nil
		}))
}

// A raw handler gets the request as it was decoded, and its response is dressed like
// any other.
func TestRawHandler(t *testing.T) {
	h := startServer(t)
	err := h.srv.Handle("threads", func(rc *dapserver.RequestContext, req dap.RequestMessage) (dap.ResponseMessage, error) {
		return &dap.ThreadsResponse{Body: dap.ThreadsResponseBody{Threads: []dap.Thread{{Id: rc.Seq(), Name: rc.Command()}}}}, nil
	})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	seq := c.Send(daptest.Request("threads"))
	resp, ok := c.NextResponse().(*dap.ThreadsResponse)
	require.True(t, ok)
	require.Equal(t, seq, resp.RequestSeq)
	require.Equal(t, []dap.Thread{{Id: seq, Name: "threads"}}, resp.Body.Threads)
}

// What a handler returns as an error becomes the error response in one place.
func TestHandlerErrorMapping(t *testing.T) {
	long := strings.Repeat("é", 80) + "\nsecond line"
	tests := []struct {
		name     string
		err      error
		message  string
		id       int
		format   string
		showUser bool
	}{
		{"not stopped", debugger.ErrNotStopped, "notStopped", dapwire.ErrIDNotStopped, "the program is not stopped", false},
		{"not stopped, wrapped", fmt.Errorf("variables: %w", debugger.ErrNotStopped), "notStopped", dapwire.ErrIDNotStopped, "the program is not stopped", false},
		{"not started", debugger.ErrNotStarted, "notStarted", dapwire.ErrIDNotStarted, "the program has not started: it waits for the client to finish configuring", false},
		{"exited", debugger.ErrExited, "exited", dapwire.ErrIDExited, "the program has exited", true},
		{"terminating", debugger.ErrTerminating, "terminating", dapwire.ErrIDExited, "the program is being terminated", false},
		{"cancelled", context.Canceled, "cancelled", dapwire.ErrIDCancelled, "the request was cancelled", false},
		{"cancelled, wrapped", fmt.Errorf("evaluating: %w", context.Canceled), "cancelled", dapwire.ErrIDCancelled, "the request was cancelled", false},
		{
			"a request error", &dapserver.RequestError{Message: "no such frame", ID: dapwire.ErrIDInvalidRequest, Format: "frame 7 does not exist", ShowUser: true},
			"no such frame", dapwire.ErrIDInvalidRequest, "frame 7 does not exist", true,
		},
		{
			"a request error that is wrapped", fmt.Errorf("x: %w", &dapserver.RequestError{Message: "short"}),
			"short", dapwire.ErrIDGeneric, "short", false,
		},
		{"any other error", errors.New("boom"), "boom", dapwire.ErrIDGeneric, "boom", true},
		{"a long error", errors.New(long), strings.Repeat("é", 50), dapwire.ErrIDGeneric, long, true},
	}

	h := startServer(t)
	var mu sync.Mutex
	var next error
	err := dapserver.Register(h.srv, "evaluate",
		func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
			mu.Lock()
			defer mu.Unlock()
			return nil, next
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mu.Lock()
			next = tt.err
			mu.Unlock()
			seq := c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
			errResp, ok := c.NextResponse().(*dap.ErrorResponse)
			require.True(t, ok)
			require.Equal(t, seq, errResp.RequestSeq)
			require.Equal(t, "evaluate", errResp.Command)
			require.False(t, errResp.Success)
			require.Equal(t, tt.message, errResp.Message)
			require.Equal(t, tt.id, errResp.Body.Error.Id)
			require.Equal(t, tt.format, errResp.Body.Error.Format)
			require.Equal(t, tt.showUser, errResp.Body.Error.ShowUser)
		})
	}
}

// A handler that panics is answered with an error response, the panic and its stack
// are logged, and the connection survives.
func TestHandlerPanicIsRecovered(t *testing.T) {
	h := startServer(t, expectingLogs())
	panicking := true
	err := dapserver.Register(h.srv, "evaluate",
		func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
			if panicking {
				panic("kaboom")
			}
			return &dap.EvaluateResponse{Body: dap.EvaluateResponseBody{Result: "ok"}}, nil
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	seq := c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
	errResp, ok := c.NextResponse().(*dap.ErrorResponse)
	require.True(t, ok)
	require.Equal(t, seq, errResp.RequestSeq)
	require.Equal(t, "internal error", errResp.Message)
	require.Equal(t, dapwire.ErrIDInternal, errResp.Body.Error.Id)
	require.Contains(t, errResp.Body.Error.Format, "kaboom")

	logged := h.logs.Messages()
	require.Len(t, logged, 1)
	require.Contains(t, logged[0], "evaluate")
	require.Contains(t, logged[0], "kaboom")
	require.Contains(t, logged[0], "goroutine", "the stack is logged")

	// The connection survives, and so does the handler.
	panicking = false
	resp := daptest.CallAs[*dap.EvaluateResponse](c, &dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
	require.Equal(t, "ok", resp.Body.Result)
}

// A handler that returns no response is a bug of the handler, answered as an
// error.
func TestHandlerReturningNothingIsAnError(t *testing.T) {
	h := startServer(t)
	err := dapserver.Register(h.srv, "evaluate",
		func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
			return nil, nil
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})
	errResp, ok := c.Call(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")}).(*dap.ErrorResponse)
	require.True(t, ok)
	require.Contains(t, errResp.Body.Error.Format, "returned no response")
}

// A response that is too big for the client is replaced by an error response, and
// the connection goes on.
func TestOversizedResponseBecomesAnError(t *testing.T) {
	h := startServer(t)
	err := dapserver.Register(h.srv, "evaluate",
		func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
			return &dap.EvaluateResponse{Body: dap.EvaluateResponseBody{Result: strings.Repeat("r", dapwire.MaxBody+1)}}, nil
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	seq := c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
	errResp, ok := c.NextResponse().(*dap.ErrorResponse)
	require.True(t, ok)
	require.Equal(t, seq, errResp.RequestSeq)
	require.Equal(t, "response too large", errResp.Message)
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
}

// Requests are handled one at a time, in the order they arrive, and their responses
// are written in that order, however many are sent without waiting.
func TestRequestsAreAnsweredInOrder(t *testing.T) {
	h := startServer(t)
	var mu sync.Mutex
	var handled []int
	err := dapserver.Register(h.srv, "evaluate",
		func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
			mu.Lock()
			handled = append(handled, rc.Seq())
			mu.Unlock()
			return &dap.EvaluateResponse{Body: dap.EvaluateResponseBody{Result: req.Arguments.Expression}}, nil
		})
	require.NoError(t, err)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	const n = 200
	sent := make(chan []int, 1)
	go func() {
		var seqs []int
		for i := range n {
			var req dap.RequestMessage
			if i%7 == 3 {
				req = daptest.Request("nonsense") // An error response, in its turn.
			} else {
				req = &dap.EvaluateRequest{
					Request:   dapwire.RequestHeader("evaluate"),
					Arguments: dap.EvaluateArguments{Expression: fmt.Sprint(i)},
				}
			}
			seq, err := c.Conn().Send(req)
			if err != nil {
				t.Errorf("Send: %v", err)
				break
			}
			seqs = append(seqs, seq)
		}
		sent <- seqs
	}()
	seqs := <-sent
	require.Len(t, seqs, n)

	for i, seq := range seqs {
		resp := c.NextResponse()
		require.Equal(t, seq, resp.GetResponse().RequestSeq, "response %d", i)
		if i%7 == 3 {
			require.IsType(t, &dap.ErrorResponse{}, resp)
		} else {
			require.Equal(t, fmt.Sprint(i), resp.(*dap.EvaluateResponse).Body.Result)
		}
	}
}

// A slow handler does not keep the server from reading: a request registered
// Immediate, and disconnect, are handled while it runs, and their responses
// overtake the one that is waiting. This is what lets a pause reach the engine while
// an evaluation runs.
func TestSlowHandlerDoesNotBlockImmediateRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		release := make(chan struct{})
		started := make(chan struct{})
		err := dapserver.Register(h.srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				close(started)
				select {
				case <-release:
					return &dap.EvaluateResponse{Body: dap.EvaluateResponseBody{Result: "done"}}, nil
				case <-rc.Context().Done():
					return nil, rc.Context().Err()
				}
			})
		require.NoError(t, err)
		var pauseDuringEvaluation bool
		err = dapserver.Register(h.srv, "pause",
			func(rc *dapserver.RequestContext, req *dap.PauseRequest) (*dap.PauseResponse, error) {
				select {
				case <-started:
					pauseDuringEvaluation = true
				default:
				}
				return &dap.PauseResponse{}, nil
			}, dapserver.Immediate())
		require.NoError(t, err)
		// A normal request, queued behind the slow one.
		err = dapserver.Register(h.srv, "threads",
			func(rc *dapserver.RequestContext, req *dap.ThreadsRequest) (*dap.ThreadsResponse, error) {
				return &dap.ThreadsResponse{Body: dap.ThreadsResponseBody{Threads: []dap.Thread{}}}, nil
			})
		require.NoError(t, err)

		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})

		evalSeq := c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
		<-started
		threadsSeq := c.Send(daptest.Request("threads"))
		pauseSeq := c.Send(&dap.PauseRequest{Request: dapwire.RequestHeader("pause")})

		// The pause is answered while the evaluation runs, and before the threads
		// request that was sent earlier and waits for the evaluation.
		resp := c.NextResponse()
		require.IsType(t, &dap.PauseResponse{}, resp)
		require.Equal(t, pauseSeq, resp.GetResponse().RequestSeq)
		require.True(t, pauseDuringEvaluation)

		// The slow handler finishes, and the others follow, in the order they came.
		close(release)
		resp = c.NextResponse()
		require.Equal(t, evalSeq, resp.GetResponse().RequestSeq)
		resp = c.NextResponse()
		require.Equal(t, threadsSeq, resp.GetResponse().RequestSeq)
	})
}

// disconnect is handled at once even if a handler is blocked, its response is sent,
// the connection is closed and the handler is told to stop.
func TestDisconnectWhileAHandlerIsBlocked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		started := make(chan struct{})
		cancelled := make(chan struct{})
		err := dapserver.Register(h.srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				close(started)
				<-rc.Context().Done()
				close(cancelled)
				return nil, rc.Context().Err()
			})
		require.NoError(t, err)

		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
		<-started

		resp := c.Disconnect(false)
		require.IsType(t, &dap.DisconnectResponse{}, resp)
		require.Error(t, c.ExpectClosed())
		<-cancelled
	})
}

// The connection's worker has a queue of its own, and a client that sends more than
// 1024 requests while a handler is blocked has its connection closed.
func TestTooManyPendingRequestsCloseTheConnection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t, expectingLogs())
		release := make(chan struct{})
		started := make(chan struct{})
		err := dapserver.Register(h.srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				close(started)
				select {
				case <-release:
				case <-rc.Context().Done():
				}
				return &dap.EvaluateResponse{}, nil
			})
		require.NoError(t, err)
		c := h.dial()
		c.Connect(dapwire.AttachArguments{Token: testToken})
		c.Send(&dap.EvaluateRequest{Request: dapwire.RequestHeader("evaluate")})
		<-started

		var wg sync.WaitGroup
		wg.Go(func() {
			for range 3000 {
				_, err := c.Conn().Send(daptest.Request("threads"))
				if err != nil {
					return
				}
			}
		})
		// The server closes the connection once the queue is full; the client's
		// writes then fail, and its reads end.
		var err2 error
		for err2 == nil {
			_, err2 = c.ReadMessage()
		}
		c.Close()
		wg.Wait()
		require.NotEmpty(t, h.logs.Messages())
		require.Contains(t, h.logs.Messages()[0], "too many pending requests")
	})
}
