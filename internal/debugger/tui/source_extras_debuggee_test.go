package tui_test

import (
	"context"
	"net"
	"slices"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// sourceExtrasDebuggee is a debuggee that a test scripts, for the parts of the Source pane that ask the debuggee
// for something: it speaks DAP over an in-memory pipe, answers the handshake, and then scopes, variables and
// bag3l/functions from the data that the test gave it. conn is the connection that the client made to it, which
// the fake session gives to Query and returns from Conn.
type sourceExtrasDebuggee struct {
	wire *dapwire.Conn
	conn *client.Conn

	mu        sync.Mutex
	scopes    map[int][]dap.Scope    // By frame id.
	children  map[int][]dap.Variable // By variables reference.
	functions []dapwire.FunctionInfo
	asked     []string // The scopes, variables and functions requests that it had, in order, by command.
}

// sourceExtrasNewDebuggee connects a client to a new scripted debuggee, and closes the connection when the test ends.
func sourceExtrasNewDebuggee(t *testing.T) *sourceExtrasDebuggee {
	t.Helper()
	cs, ss := net.Pipe()
	d := &sourceExtrasDebuggee{
		wire:     dapwire.NewConn(dapwire.Config{Transport: ss}),
		scopes:   make(map[int][]dap.Scope),
		children: make(map[int][]dap.Variable),
	}
	go d.serve()
	conn, err := client.Connect(context.Background(), client.Config{
		Token: "0123456789abcdef0123456789abcdef",
		Dial:  func(context.Context) (net.Conn, error) { return cs, nil },
	})
	require.NoError(t, err)
	d.conn = conn
	t.Cleanup(func() { _ = conn.Close(); _ = ss.Close() })
	return d
}

func (d *sourceExtrasDebuggee) serve() {
	for {
		msg, _ := d.wire.Read(dapwire.MaxBody)
		if msg == nil {
			return
		}
		req, ok := msg.(dap.RequestMessage)
		if !ok {
			continue
		}
		for _, out := range d.answer(req) {
			_, err := d.wire.Send(out)
			if err != nil {
				return
			}
		}
	}
}

func (d *sourceExtrasDebuggee) answer(req dap.RequestMessage) []dap.Message {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch r := req.(type) {
	case *dap.InitializeRequest:
		return []dap.Message{&dap.InitializeResponse{Response: dapwire.ResponseTo(r)}}
	case *dap.AttachRequest:
		return []dap.Message{&dap.AttachResponse{Response: dapwire.ResponseTo(r)}, &dap.InitializedEvent{Event: dapwire.EventHeader("initialized")}}
	case *dapwire.StatusRequest:
		return []dap.Message{&dapwire.StatusResponse{Response: dapwire.ResponseTo(r), Body: dapwire.StatusBody{
			State: dapwire.StateStopped, Args: []string{}, ProtocolVersion: dapwire.ProtocolVersion,
		}}}
	case *dap.ScopesRequest:
		d.asked = append(d.asked, r.Command)
		return []dap.Message{&dap.ScopesResponse{Response: dapwire.ResponseTo(r), Body: dap.ScopesResponseBody{Scopes: d.scopes[r.Arguments.FrameId]}}}
	case *dap.VariablesRequest:
		d.asked = append(d.asked, r.Command)
		return []dap.Message{&dap.VariablesResponse{Response: dapwire.ResponseTo(r), Body: dap.VariablesResponseBody{Variables: slices.Clone(d.children[r.Arguments.VariablesReference])}}}
	case *dapwire.FunctionsRequest:
		d.asked = append(d.asked, r.Command)
		return []dap.Message{&dapwire.FunctionsResponse{Response: dapwire.ResponseTo(r), Body: dapwire.FunctionsBody{Functions: d.functions}}}
	}
	return []dap.Message{dapwire.ErrorTo(req.GetRequest().Seq, req.GetRequest().Command, dapwire.ErrorDetail{Message: dapwire.MessageUnsupported, ID: dapwire.ErrIDUnsupported})}
}

// frame gives the debuggee the scopes of a frame: Locals and Captures, with the variables of each.
func (d *sourceExtrasDebuggee) frame(id int, locals, captures []dap.Variable) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scopes[id] = []dap.Scope{
		{Name: "Locals", VariablesReference: 1000 + id, NamedVariables: len(locals)},
		{Name: "Captures", VariablesReference: 2000 + id, NamedVariables: len(captures)},
	}
	d.children[1000+id], d.children[2000+id] = locals, captures
}

// setFunctions gives the debuggee the functions that bag3l/functions lists.
func (d *sourceExtrasDebuggee) setFunctions(list ...dapwire.FunctionInfo) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.functions = list
}

// requests returns the commands of the scopes, variables and functions requests that the debuggee has had.
func (d *sourceExtrasDebuggee) requests() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.asked)
}
