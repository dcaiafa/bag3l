package dapserver_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// registerFuzzHandlers registers handlers that exercise the paths of the dispatcher:
// a success, an error, a panic, and an Immediate one.
func registerFuzzHandlers(t *testing.T, srv *dapserver.Server) {
	t.Helper()
	handlers := []error{
		dapserver.Register(srv, "threads",
			func(rc *dapserver.RequestContext, req *dap.ThreadsRequest) (*dap.ThreadsResponse, error) {
				return &dap.ThreadsResponse{Body: dap.ThreadsResponseBody{Threads: []dap.Thread{{Id: 1, Name: "main"}}}}, nil
			}),
		dapserver.Register(srv, "evaluate",
			func(rc *dapserver.RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
				return nil, errors.New(req.Arguments.Expression)
			}),
		dapserver.Register(srv, "next",
			func(rc *dapserver.RequestContext, req *dap.NextRequest) (*dap.NextResponse, error) {
				panic("fuzz panic")
			}),
		dapserver.Register(srv, "pause",
			func(rc *dapserver.RequestContext, req *dap.PauseRequest) (*dap.PauseResponse, error) {
				return &dap.PauseResponse{}, nil
			}, dapserver.Immediate()),
	}
	for _, err := range handlers {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// attackAttached attaches a client to a fresh server, writes data to it as raw
// bytes, closes the client, and reads what the server sends until the end. The
// server must not panic, hang, send a frame that breaks the rules of the protocol
// (the transcript checks every one) or leave a goroutine behind (the harness
// checks); the engine, a fake, must not be asked to do what the fuzzer cannot
// legitimately ask for.
func attackAttached(t *testing.T, data []byte) {
	engine := newFakeEngine(debugger.StateRunning)
	h := startServer(t, withEngine(engine), noSleep, expectingLogs())
	registerFuzzHandlers(t, h.srv)

	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken})

	var wg sync.WaitGroup
	wg.Go(func() {
		_ = c.SendRaw(data)
		c.Close()
	})
	for {
		_, err := c.ReadMessage()
		if err != nil {
			break
		}
	}
	c.Close()
	wg.Wait()

	for _, call := range engine.Calls() {
		switch call {
		case "Start", "Continue", "Terminate":
		default:
			t.Fatalf("unexpected engine call %q", call)
		}
	}
}

func fuzzSeeds() [][]byte {
	frames := func(parts ...string) []byte { return []byte(strings.Join(parts, "")) }
	return [][]byte{
		frames(requestFrame(10, "bag3l/status", "")),
		frames(requestFrame(10, "configurationDone", ""), requestFrame(11, "bag3l/status", "")),
		frames(requestFrame(10, "disconnect", "")),
		frames(requestFrame(10, "disconnect", `{"terminateDebuggee":true}`)),
		frames(requestFrame(10, "terminate", `{"restart":false}`)),
		frames(requestFrame(10, "threads", "")),
		frames(requestFrame(10, "evaluate", `{"expression":"1+1","frameId":3}`)),
		frames(requestFrame(10, "next", `{"threadId":1}`)),
		frames(requestFrame(10, "pause", `{"threadId":1}`)),
		frames(requestFrame(10, "initialize", initializeArguments)),
		frames(attachFrame(10, testToken)),
		frames(requestFrame(10, "launch", `{"token":"x"}`)),
		frames(requestFrame(10, "nonsense", ""), requestFrame(11, "readMemory", `{"memoryReference":"0x0","count":1}`)),
		frames(requestFrame(10, "continue", `{"threadId":"x"}`)),
		frames(requestFrame(10, "threads", `5`)),
		frames(frameOf(`{"seq":1,"type":"event","event":"stopped"}`)),
		frames(frameOf(`{"seq":1,"type":"response","request_seq":1,"success":true,"command":"x"}`)),
		frames(frameOf(`{"seq":`)),
		frames(frameOf(``)),
		frames(frameOf(`[]`)),
		frames(frameOf(`{"seq":2,"type":"request"}`)),
		[]byte("Content-Length: 99999999\r\n\r\n"),
		[]byte("Content-Length: 10\r\n\r\n{}"),
		[]byte("GET / HTTP/1.1\r\n\r\n"),
		[]byte(strings.Repeat("A", 700)),
		{},
	}
}

// FuzzAttachedReadLoop throws random bytes at the read loop of an attached
// connection: any framing, any JSON, any commands, in any order.
func FuzzAttachedReadLoop(f *testing.F) {
	for _, seed := range fuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(attackAttached)
}

// FuzzAttachedMessages is the same with every line of the input framed properly as
// one message, so that the fuzzer gets past the framing and into what is in the
// messages: the decoder, the dispatcher, the handlers and the lifecycle requests.
func FuzzAttachedMessages(f *testing.F) {
	for _, seed := range fuzzSeeds() {
		var lines []string
		rest := seed
		for len(rest) > 0 {
			_, body, found := bytes.Cut(rest, []byte("\r\n\r\n"))
			if !found {
				break
			}
			var n int
			_, err := fmt.Sscanf(string(rest), "Content-Length: %d", &n)
			if err != nil || n > len(body) {
				break
			}
			lines = append(lines, string(body[:n]))
			rest = body[n:]
		}
		f.Add(strings.Join(lines, "\n"))
	}
	f.Add(`{"seq":3,"type":"request","command":"disconnect","arguments":{"terminateDebuggee":true}}`)
	f.Fuzz(func(t *testing.T, input string) {
		var buf bytes.Buffer
		for _, line := range strings.Split(input, "\n") {
			buf.Write(dapwire.AppendFrame(nil, []byte(line)))
		}
		attackAttached(t, buf.Bytes())
	})
}

// FuzzPreAuth throws random bytes at a connection that has not authenticated, the
// surface that anybody who can reach the port has. Whatever it sends, the server
// must not call the engine, and must not crash: only the right token gets any
// further.
func FuzzPreAuth(f *testing.F) {
	for _, seed := range fuzzSeeds() {
		f.Add(seed)
	}
	f.Add([]byte(initializeFrame(1) + attachFrame(2, "wrong")))
	f.Add([]byte(initializeFrame(1) + requestFrame(2, "attach", `{"token":5}`)))
	f.Fuzz(func(t *testing.T, data []byte) {
		engine := newFakeEngine(debugger.StateWaiting)
		h := startServer(t, withEngine(engine), noSleep)

		c := h.dial()
		var wg sync.WaitGroup
		wg.Go(func() {
			_ = c.SendRaw(data)
			c.Close()
		})
		for {
			_, err := c.ReadMessage()
			if err != nil {
				break
			}
		}
		c.Close()
		wg.Wait()

		// The right token is in none of the seeds, and the chance that the fuzzer finds
		// it is none: the engine must not have been called.
		if bytes.Contains(data, []byte(testToken)) {
			return
		}
		calls := engine.Calls()
		if len(calls) != 0 {
			t.Fatalf("a peer that did not authenticate made the server call the engine: %v", calls)
		}
	})
}
