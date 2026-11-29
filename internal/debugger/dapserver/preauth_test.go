package dapserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// goldenCapabilities is the body of the response to initialize: spec 13.2, pinned
// whole. A change to it is a change of the protocol the debuggee speaks, and is
// made here on purpose.
const goldenCapabilities = `{"supportsConfigurationDoneRequest":true,"supportsFunctionBreakpoints":true,` +
	`"supportsEvaluateForHovers":true,"exceptionBreakpointFilters":[` +
	`{"filter":"runtime","label":"Runtime errors","default":true},` +
	`{"filter":"uncaught","label":"Uncaught throws","default":true},` +
	`{"filter":"throw","label":"All throws"}],` +
	`"supportsSetVariable":true,"supportsCompletionsRequest":true,` +
	`"supportedChecksumAlgorithms":["SHA256"],"supportsValueFormattingOptions":true,` +
	`"supportsExceptionInfoRequest":true,"supportTerminateDebuggee":true,` +
	`"supportsDelayedStackTraceLoading":true,"supportsLoadedSourcesRequest":true,` +
	`"supportsSetExpression":true,"supportsTerminateRequest":true,"supportsDataBreakpoints":true,` +
	`"supportsDisassembleRequest":true,"supportsBreakpointLocationsRequest":true,` +
	`"supportsClipboardContext":true,"supportsSteppingGranularity":true,"supportsInstructionBreakpoints":true}`

func TestInitializeCapabilitiesGolden(t *testing.T) {
	h := startServer(t)
	c := h.dial()
	c.Initialize()

	frames := h.tr.ServerFrames()
	require.Len(t, frames, 1)
	var resp struct {
		Seq        int             `json:"seq"`
		Type       string          `json:"type"`
		RequestSeq int             `json:"request_seq"`
		Success    bool            `json:"success"`
		Command    string          `json:"command"`
		Body       json.RawMessage `json:"body"`
	}
	require.NoError(t, json.Unmarshal([]byte(frames[0]), &resp))
	require.Equal(t, "response", resp.Type)
	require.Equal(t, 1, resp.Seq)
	require.Equal(t, 1, resp.RequestSeq)
	require.True(t, resp.Success)
	require.Equal(t, "initialize", resp.Command)
	require.Equal(t, goldenCapabilities, string(resp.Body))
}

// The capabilities are the ones spec 13.2 lists, checked against the list itself,
// and none of the ones it says are not supported.
func TestInitializeCapabilitiesMatchSpec(t *testing.T) {
	h := startServer(t)
	c := h.dial()
	c.Initialize()

	var resp struct {
		Body map[string]any `json:"body"`
	}
	require.NoError(t, json.Unmarshal([]byte(h.tr.ServerFrames()[0]), &resp))

	supported := []string{
		"supportsConfigurationDoneRequest", "supportsFunctionBreakpoints", "supportsInstructionBreakpoints",
		"supportsDataBreakpoints", "supportsBreakpointLocationsRequest", "supportsSetVariable",
		"supportsSetExpression", "supportsEvaluateForHovers", "supportsCompletionsRequest",
		"supportsDisassembleRequest", "supportsSteppingGranularity", "supportsExceptionInfoRequest",
		"supportsLoadedSourcesRequest", "supportsDelayedStackTraceLoading", "supportsTerminateRequest",
		"supportTerminateDebuggee", "supportsValueFormattingOptions",
	}
	for _, flag := range supported {
		require.Equal(t, true, resp.Body[flag], flag)
	}

	notSupported := []string{
		"supportsConditionalBreakpoints", "supportsHitConditionalBreakpoints", "supportsLogPoints",
		"supportsStepBack", "supportsRestartFrame", "supportsGotoTargetsRequest",
		"supportsRestartRequest", "supportsModulesRequest", "supportsReadMemoryRequest",
		"supportsWriteMemoryRequest", "supportsSingleThreadExecutionRequests", "supportsStepInTargetsRequest",
	}
	for _, flag := range notSupported {
		require.NotContains(t, resp.Body, flag)
	}

	require.Equal(t, []any{"SHA256"}, resp.Body["supportedChecksumAlgorithms"])
	filters, ok := resp.Body["exceptionBreakpointFilters"].([]any)
	require.True(t, ok)
	require.Len(t, filters, 3)
	defaults := map[string]bool{}
	for _, f := range filters {
		filter := f.(map[string]any)
		defaults[filter["filter"].(string)], _ = filter["default"].(bool)
	}
	require.Equal(t, map[string]bool{"runtime": true, "uncaught": true, "throw": false}, defaults)
}

// attach, and launch, which is the same, answer with a success response and then
// send the initialized event, in that order on the wire, right behind each other.
func TestAttachAndLaunchAreTheSameOnTheWire(t *testing.T) {
	for _, command := range []string{"attach", "launch"} {
		t.Run(command, func(t *testing.T) {
			h := startServer(t)
			c := h.dial()
			c.Initialize()
			if command == "attach" {
				c.Attach(dapwire.AttachArguments{Token: testToken})
			} else {
				c.Launch(dapwire.AttachArguments{Token: testToken})
			}

			require.Equal(t, []string{"response:initialize", "response:" + command, "event:initialized"}, h.tr.Summary())

			// The three frames are consecutive: nothing came between them.
			var seqs []int
			for _, body := range h.tr.ServerFrames() {
				var m struct {
					Seq int `json:"seq"`
				}
				require.NoError(t, json.Unmarshal([]byte(body), &m))
				seqs = append(seqs, m.Seq)
			}
			require.Equal(t, []int{1, 2, 3}, seqs)

			// The session works whichever request opened it.
			require.Equal(t, dapwire.StateWaiting, c.Status().State)
		})
	}
}

// A session starts once.
func TestRepeatedInitializeAttachAndLaunchAreRefusedAfterAttach(t *testing.T) {
	h := startServer(t)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	for _, req := range []dap.RequestMessage{
		&dap.InitializeRequest{Request: dapwire.RequestHeader("initialize")},
		attachRequest(testToken, false),
		launchRequest(testToken),
	} {
		resp := c.Call(req)
		errResp, ok := resp.(*dap.ErrorResponse)
		require.True(t, ok, "%T", resp)
		require.Equal(t, req.GetRequest().Command, errResp.Command)
		require.Equal(t, "invalid request", errResp.Message)
		require.Contains(t, errResp.Body.Error.Format, "already sent")
	}
	// The session survives.
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
}

// hostile is what a peer sends before it has attached, and what the server does
// about it.
type hostile struct {
	name         string
	send         []string // Chunks, written in order.
	clientCloses bool     // The peer closes after writing, instead of waiting for the server.
	want         []string // The frames the server sends before it closes the connection.
	authFailure  bool     // A failed authentication: logged, and followed by a pause.
}

func hostileTable() []hostile {
	initialize := initializeFrame(1)
	huge := strings.Repeat("A", 1<<20)
	return []hostile{
		// A failed authentication is answered, with the same error every time, and
		// the connection is closed.
		{name: "wrong token", send: []string{initialize, attachFrame(2, "wrong")},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "empty token", send: []string{initialize, attachFrame(2, "")},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "missing token", send: []string{initialize, requestFrame(2, "attach", `{"stopOnEntry":true}`)},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "no arguments", send: []string{initialize, requestFrame(2, "attach", "")},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "null arguments", send: []string{initialize, requestFrame(2, "attach", "null")},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "arguments that are not an object", send: []string{initialize, requestFrame(2, "attach", "[1]")},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "token of the wrong JSON type", send: []string{initialize, requestFrame(2, "attach", `{"token":5}`)},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "option of the wrong JSON type", send: []string{initialize, requestFrame(2, "attach", fmt.Sprintf(`{"token":%q,"stopOnEntry":"yes"}`, testToken))},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "launch with a wrong token", send: []string{initialize, requestFrame(2, "launch", `{"token":"wrong"}`)},
			want: []string{"response:initialize", "error:launch"}, authFailure: true},
		{name: "the token of the length of the right one", send: []string{initialize, attachFrame(2, strings.Repeat("x", len(testToken)))},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "a prefix of the token", send: []string{initialize, attachFrame(2, testToken[:len(testToken)-1])},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},
		{name: "the token and more", send: []string{initialize, attachFrame(2, testToken+"x")},
			want: []string{"response:initialize", "error:attach"}, authFailure: true},

		// Everything else closes the connection, and gets no answer but the one to
		// initialize.
		{name: "attach before initialize", send: []string{attachFrame(1, testToken)}, want: nil},
		{name: "launch before initialize", send: []string{requestFrame(1, "launch", fmt.Sprintf(`{"token":%q}`, testToken))}, want: nil},
		{name: "threads first", send: []string{requestFrame(1, "threads", "")}, want: nil},
		{name: "disconnect first", send: []string{requestFrame(1, "disconnect", "")}, want: nil},
		{name: "a custom request first", send: []string{requestFrame(1, "bag3l/status", "")}, want: nil},
		{name: "a custom request after initialize", send: []string{initialize, requestFrame(2, "bag3l/status", "")},
			want: []string{"response:initialize"}},
		{name: "an unknown command after initialize", send: []string{initialize, requestFrame(2, "bag3l/bogus", "")},
			want: []string{"response:initialize"}},
		{name: "a command that does not exist, first", send: []string{requestFrame(1, "bag3l/bogus", "")}, want: nil},
		{name: "configurationDone before attach", send: []string{initialize, requestFrame(2, "configurationDone", "")},
			want: []string{"response:initialize"}},
		{name: "disconnect before attach", send: []string{initialize, requestFrame(2, "disconnect", "")},
			want: []string{"response:initialize"}},
		{name: "terminate before attach", send: []string{initialize, requestFrame(2, "terminate", "")},
			want: []string{"response:initialize"}},
		{name: "restart carrying the right token", send: []string{initialize, requestFrame(2, "restart", fmt.Sprintf(`{"token":%q}`, testToken))},
			want: []string{"response:initialize"}},
		{name: "second initialize", send: []string{initialize, initializeFrame(2)}, want: []string{"response:initialize"}},

		// Messages that are not requests.
		{name: "a response", send: []string{frameOf(`{"seq":1,"type":"response","request_seq":1,"success":true,"command":"initialize"}`)}, want: nil},
		{name: "an event", send: []string{frameOf(`{"seq":1,"type":"event","event":"initialized"}`)}, want: nil},
		{name: "an unknown type", send: []string{frameOf(`{"seq":1,"type":"bogus"}`)}, want: nil},
		{name: "a request without a type", send: []string{frameOf(`{"seq":1,"command":"initialize"}`)}, want: nil},

		// Messages that cannot be decoded.
		{name: "malformed JSON", send: []string{frameOf(`{"seq":1,"type":`)}, want: nil},
		{name: "an empty body", send: []string{frameOf(``)}, want: nil},
		{name: "a top-level array", send: []string{frameOf(`[1,2,3]`)}, want: nil},
		{name: "a seq of the wrong type", send: []string{frameOf(`{"seq":"1","type":"request","command":"initialize"}`)}, want: nil},
		{name: "malformed JSON after initialize", send: []string{initialize, frameOf(`{`)}, want: []string{"response:initialize"}},

		// Framing the server cannot make sense of, or will not read.
		{name: "declares 70000 bytes and sends none", send: []string{"Content-Length: 70000\r\n\r\n"}, want: nil},
		{name: "declares 65537 bytes and sends none", send: []string{"Content-Length: 65537\r\n\r\n"}, want: nil},
		{name: "declares 16 MiB and sends none", send: []string{"Content-Length: 16777216\r\n\r\n"}, want: nil},
		{name: "declares a number that overflows", send: []string{"Content-Length: 99999999999999999999999\r\n\r\n"}, want: nil},
		{name: "declares 70000 bytes after initialize", send: []string{initialize, "Content-Length: 70000\r\n\r\n"},
			want: []string{"response:initialize"}},
		{name: "an HTTP request", send: []string{"GET / HTTP/1.1\r\nHost: localhost\r\n\r\n"}, want: nil},
		{name: "1 MiB with no newline", send: []string{huge}, want: nil},
		{name: "a header line over 512 bytes", send: []string{"X-Pad: " + strings.Repeat("a", 600) + "\r\nContent-Length: 2\r\n\r\n{}"}, want: nil},
		{name: "no Content-Length", send: []string{"Content-Type: x\r\n\r\n{}"}, want: nil},
		{name: "a duplicate Content-Length", send: []string{"Content-Length: 2\r\nContent-Length: 2\r\n\r\n{}"}, want: nil},
		{name: "a negative Content-Length", send: []string{"Content-Length: -2\r\n\r\n{}"}, want: nil},
		{name: "bare line feeds", send: []string{"Content-Length: 2\n\n{}"}, want: nil},
		{name: "the peer closes in a header", send: []string{"Content-Len"}, clientCloses: true, want: nil},
		{name: "the peer closes in a body", send: []string{"Content-Length: 50\r\n\r\n{\"seq\":"}, clientCloses: true, want: nil},
		{name: "the peer closes after initialize", send: []string{initialize}, clientCloses: true, want: []string{"response:initialize"}},
		{name: "the peer connects and closes", send: nil, clientCloses: true, want: nil},
	}
}

// converse writes the chunks to a new connection, from a goroutine of its own (a
// write over a pipe completes only when the server reads it, so a server that
// stops reading must not hang the test), and reads what the server sends until it
// ends the connection.
func converse(t *testing.T, h *harness, chunks []string, clientCloses bool) error {
	t.Helper()
	c := h.dial()
	var wg sync.WaitGroup
	wg.Go(func() {
		for _, chunk := range chunks {
			err := c.SendRaw([]byte(chunk))
			if err != nil {
				return
			}
		}
		if clientCloses {
			c.Close()
		}
	})
	var closedBy error
	for {
		_, err := c.ReadMessage()
		if err != nil {
			closedBy = err
			break
		}
	}
	c.Close() // Frees the writer if the server stopped reading.
	wg.Wait()
	return closedBy
}

// Whatever a peer does before it has attached, the server answers what it should,
// closes the connection, touches nothing, and goes on accepting.
func TestHostilePeers(t *testing.T) {
	for _, tt := range hostileTable() {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				engine := newFakeEngine(debugger.StateWaiting)
				h := startServer(t, withEngine(engine))

				converse(t, h, tt.send, tt.clientCloses)
				synctest.Wait() // The server is done with the connection.
				require.Equal(t, tt.want, h.tr.Summary(), "the frames the server sent")
				require.Empty(t, engine.Calls(), "the engine was called by a peer that did not authenticate")

				// The log: one line for a failed authentication, naming the peer, and
				// nothing else (after the startup line).
				lines := h.stderr.Lines()
				require.NotEmpty(t, lines)
				lines = lines[1:]
				if tt.authFailure {
					require.Equal(t, []string{"bag3l: debugger: authentication failed from client-1"}, lines)
				} else {
					require.Empty(t, lines)
				}
				for _, line := range h.stderr.Lines() {
					require.NotContains(t, line, testToken)
				}

				// The listener goes on: a client with the token attaches, after the
				// pause if there was a failed attempt.
				good := h.dial()
				good.Connect(dapwire.AttachArguments{Token: testToken})
				require.Equal(t, dapwire.StateWaiting, good.Status().State)
			})
		})
	}
}

// A failed authentication is answered with the same error, whatever was wrong: the
// short message and the structured error say nothing that tells a wrong token from
// a missing one.
func TestAuthenticationFailureIsAlwaysTheSameError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		attempts := []string{
			`{"token":"wrong"}`, `{"token":""}`, `{}`, `null`, `[]`, `{"token":5}`, `"x"`, `{"token":"` + testToken[:5] + `"}`,
		}
		var bodies []string
		for _, args := range attempts {
			c := h.dial()
			c.Initialize()
			raw := json.RawMessage(args)
			resp := c.Call(&dap.AttachRequest{Request: dapwire.RequestHeader("attach"), Arguments: raw})
			errResp, ok := resp.(*dap.ErrorResponse)
			require.True(t, ok, "%T for %s", resp, args)
			require.Equal(t, "attach", errResp.Command)
			require.False(t, errResp.Success)
			require.Equal(t, "authentication failed", errResp.Message)
			require.Equal(t, dapwire.ErrIDAuthFailed, errResp.Body.Error.Id)
			require.True(t, errResp.Body.Error.ShowUser)
			body, err := json.Marshal(errResp.Body)
			require.NoError(t, err)
			bodies = append(bodies, string(body))
			require.Error(t, c.ExpectClosed())
		}
		for _, body := range bodies {
			require.Equal(t, bodies[0], body)
		}
	})
}

// After a failed attempt the server logs the peer, and does not accept for a
// second: a connection that arrives meanwhile is served when the second is over.
func TestFailedAttemptLogsAndPausesAccepting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)

		a := h.dial()
		a.Initialize()
		resp := a.Call(attachRequest("wrong", false))
		require.IsType(t, &dap.ErrorResponse{}, resp)
		require.Error(t, a.ExpectClosed())
		lines := h.stderr.Lines()
		require.Len(t, lines, 2)
		require.Equal(t, "bag3l: debugger: authentication failed from client-1", lines[1])

		// A peer that arrives now is not served for a second. Over a pipe, a write
		// completes when the server reads it, so the pause is a request that is not
		// read.
		start := time.Now()
		b := h.dial()
		sent := sendAsync(t, b, daptest.Request("initialize"))
		time.Sleep(900 * time.Millisecond)
		select {
		case <-sent:
			t.Fatal("the server read a request during the pause")
		default:
		}

		// When the second is over, it is served.
		<-sent
		require.Equal(t, time.Second, time.Since(start))
		require.IsType(t, &dap.InitializeResponse{}, b.NextResponse())
		require.Equal(t, time.Second, time.Since(start))

		// One failed attempt, one pause: the next request is served at once.
		b.Attach(dapwire.AttachArguments{Token: testToken})
		require.Equal(t, time.Second, time.Since(start))
	})
}

// sendAsync sends a request from a goroutine of its own, and returns a channel that
// is closed when the request has been written.
func sendAsync(t *testing.T, c *daptest.Client, req dap.RequestMessage) <-chan struct{} {
	t.Helper()
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		_, err := c.Conn().Send(req)
		if err != nil {
			t.Errorf("sending %s: %v", req.GetRequest().Command, err)
		}
	}()
	return sent
}

// Failed attempts are rate limited: each one costs a second, however the peer
// opens its connections.
func TestFailedAttemptsAreRateLimited(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		start := time.Now()
		const attempts = 5
		for range attempts {
			c := h.dial()
			c.Initialize()
			resp := c.Call(attachRequest("wrong", false))
			require.IsType(t, &dap.ErrorResponse{}, resp)
			require.Error(t, c.ExpectClosed())
		}
		// The first needs no wait; each of the others waits for the pause that the
		// one before started.
		require.Equal(t, (attempts-1)*time.Second, time.Since(start))
	})
}

// With a Sleep that the test controls, over a real clock: the pause is one second,
// it is asked for after a failed attempt and not after anything else, and a
// connection that arrives during it waits for it.
func TestFailedAttemptPauseIsOneSecond(t *testing.T) {
	synctest.Test(t, testFailedAttemptPauseIsOneSecond)
}

func testFailedAttemptPauseIsOneSecond(t *testing.T) {
	sleeps := make(chan time.Duration, 4)
	release := make(chan struct{})
	h := startServer(t, withSleep(func(ctx context.Context, d time.Duration) {
		sleeps <- d
		select {
		case <-release:
		case <-ctx.Done():
		}
	}))

	// Garbage is not a failed attempt: no pause.
	require.Error(t, converse(t, h, []string{"GET / HTTP/1.1\r\n\r\n"}, false))
	select {
	case d := <-sleeps:
		t.Fatalf("the server paused for %v after garbage", d)
	default:
	}

	a := h.dial()
	a.Initialize()
	a.Call(attachRequest("wrong", false))
	require.Equal(t, time.Second, <-sleeps)
	require.Error(t, a.ExpectClosed())

	// A peer that connects during the pause is not read until it ends.
	b := h.dial()
	sent := sendAsync(t, b, daptest.Request("initialize"))
	synctest.Wait() // Everything is blocked: the server is in its pause.
	select {
	case <-sent:
		t.Fatal("the server read a request during the pause")
	default:
	}

	close(release)
	<-sent
	require.IsType(t, &dap.InitializeResponse{}, b.NextResponse())
}

// A peer that sends nothing, or that sends a byte a second, is closed when the 10
// seconds are over, the deadline of the whole phase: neither is ever idle for long,
// but neither completes.
func TestPreAuthDeadline(t *testing.T) {
	t.Run("a peer that says nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			c := h.dial()
			c.SetTimeout(time.Minute)
			start := time.Now()
			require.Error(t, c.ExpectClosed())
			require.Equal(t, 10*time.Second, time.Since(start))
			require.Empty(t, h.tr.Summary())
		})
	})

	t.Run("a peer that sends a byte a second", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			c := h.dial()
			c.SetTimeout(time.Minute)

			var wg sync.WaitGroup
			wg.Go(func() {
				for _, b := range []byte(strings.Repeat("C", 100)) {
					err := c.SendRaw([]byte{b})
					if err != nil {
						return
					}
					time.Sleep(time.Second)
				}
			})
			start := time.Now()
			require.Error(t, c.ExpectClosed())
			require.Equal(t, 10*time.Second, time.Since(start))
			c.Close()
			wg.Wait()
		})
	})

	t.Run("the deadline is for initialize and attach together", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			c := h.dial()
			c.SetTimeout(time.Minute)
			start := time.Now()
			c.Initialize()
			time.Sleep(9 * time.Second) // Initialize does not start a new 10 seconds.
			require.Error(t, c.ExpectClosed())
			require.Equal(t, 10*time.Second, time.Since(start))
			require.Equal(t, []string{"response:initialize"}, h.tr.Summary())
		})
	})

	t.Run("a peer that is in time attaches, and then has no deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startServer(t)
			c := h.dial()
			c.Initialize()
			time.Sleep(9 * time.Second)
			c.Attach(dapwire.AttachArguments{Token: testToken})
			time.Sleep(time.Hour) // An attached client may be idle for as long as it likes.
			require.Equal(t, dapwire.StateWaiting, c.Status().State)
		})
	})
}

// A peer that does not read cannot hold the server in its own reply: the writes of
// the phase have the same deadline as the reads.
func TestPreAuthWriteDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		c := h.dial()
		c.SetTimeout(time.Minute)
		start := time.Now()
		// The request is sent, and the response, which the peer never reads, blocks.
		c.Send(daptest.Request("initialize"))
		time.Sleep(11 * time.Second)
		require.Error(t, c.ExpectClosed())
		require.Equal(t, 11*time.Second, time.Since(start))
		require.Empty(t, h.tr.Summary()[1:], "nothing but the response that did not get through")
	})
}

// The token is never written to the log, in any form of failure.
func TestTheTokenIsNeverLogged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const presented = "PRESENTED-WRONG-TOKEN"
		h := startServer(t)
		c := h.dial()
		c.Initialize()
		c.Call(attachRequest(presented, false))
		require.Error(t, c.ExpectClosed())

		good := h.dial()
		good.Connect(dapwire.AttachArguments{Token: testToken})

		for _, line := range h.stderr.Lines() {
			require.NotContains(t, line, presented)
			require.NotContains(t, line, testToken)
		}
		for _, msg := range h.logs.Messages() {
			require.NotContains(t, msg, presented)
			require.NotContains(t, msg, testToken)
		}
	})
}

var failureLine = regexp.MustCompile(`^bag3l: debugger: authentication failed from \S+$`)

func TestFailureLineIsOneLineWithThePeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startServer(t)
		c := h.dial()
		c.Initialize()
		c.Call(attachRequest("wrong", false))
		require.Error(t, c.ExpectClosed())
		lines := h.stderr.Lines()
		require.Len(t, lines, 2)
		require.Regexp(t, failureLine, lines[1])
	})
}
