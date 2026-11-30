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

// watchDebuggee is a debuggee that a test scripts: it speaks DAP over an in-memory pipe, answers the handshake, and then
// the requests that the Watch and IL Stack panes make (evaluate, scopes, variables and setVariable) from the data that
// the test gave it, and records them. conn is the connection that the client made to it, which is what the fake session
// gives to Session.Query.
type watchDebuggee struct {
	t    *testing.T
	wire *dapwire.Conn
	conn *client.Conn

	mu       sync.Mutex
	results  map[string]dap.EvaluateResponseBody // By expression: what evaluate answers.
	failures map[string]dapwire.ErrorDetail      // By expression: the error that evaluate answers instead.
	scopes   map[int][]dap.Scope                 // By frame id.
	children map[int][]dap.Variable              // By variables reference: all the children, in order.
	rejects  map[string]string                   // By value: the problem that setVariable refuses it with.
	evals    []dap.EvaluateArguments
	pages    []dap.VariablesArguments
	sets     []dap.SetVariableArguments
}

// watchNewDebuggee connects a client to a new scripted debuggee, and closes the connection when the test ends.
func watchNewDebuggee(t *testing.T) *watchDebuggee {
	t.Helper()
	cs, ss := net.Pipe()
	d := &watchDebuggee{
		t:        t,
		wire:     dapwire.NewConn(dapwire.Config{Transport: ss}),
		results:  make(map[string]dap.EvaluateResponseBody),
		failures: make(map[string]dapwire.ErrorDetail),
		scopes:   make(map[int][]dap.Scope),
		children: make(map[int][]dap.Variable),
		rejects:  make(map[string]string),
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

// serve answers the requests until the connection ends.
func (d *watchDebuggee) serve() {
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

// answer returns the messages that answer a request, in the order that they are sent.
func (d *watchDebuggee) answer(req dap.RequestMessage) []dap.Message {
	d.mu.Lock()
	defer d.mu.Unlock()
	seq, command := req.GetRequest().Seq, req.GetRequest().Command
	fail := func(detail dapwire.ErrorDetail) []dap.Message {
		return []dap.Message{dapwire.ErrorTo(seq, command, detail)}
	}
	switch r := req.(type) {
	case *dap.InitializeRequest:
		return []dap.Message{&dap.InitializeResponse{Response: dapwire.ResponseTo(r)}}
	case *dap.AttachRequest:
		return []dap.Message{&dap.AttachResponse{Response: dapwire.ResponseTo(r)}, &dap.InitializedEvent{Event: dapwire.EventHeader("initialized")}}
	case *dapwire.StatusRequest:
		return []dap.Message{&dapwire.StatusResponse{Response: dapwire.ResponseTo(r), Body: dapwire.StatusBody{
			State: dapwire.StateStopped, Args: []string{}, ProtocolVersion: dapwire.ProtocolVersion,
		}}}
	case *dap.EvaluateRequest:
		args := r.Arguments
		d.evals = append(d.evals, args)
		detail, failing := d.failures[args.Expression]
		if failing {
			return fail(detail)
		}
		body, known := d.results[args.Expression]
		if !known {
			return fail(dapwire.ErrorDetail{Message: dapwire.MessageEvalCompile, ID: dapwire.ErrIDEvalCompile, Format: "1:1: undefined: " + args.Expression})
		}
		return []dap.Message{&dap.EvaluateResponse{Response: dapwire.ResponseTo(r), Body: body}}
	case *dap.ScopesRequest:
		return []dap.Message{&dap.ScopesResponse{Response: dapwire.ResponseTo(r), Body: dap.ScopesResponseBody{Scopes: d.scopes[r.Arguments.FrameId]}}}
	case *dap.VariablesRequest:
		args := r.Arguments
		d.pages = append(d.pages, args)
		all := d.children[args.VariablesReference]
		lo := min(max(args.Start, 0), len(all))
		hi := len(all)
		if args.Count > 0 {
			hi = min(lo+args.Count, len(all))
		}
		return []dap.Message{&dap.VariablesResponse{Response: dapwire.ResponseTo(r), Body: dap.VariablesResponseBody{Variables: slices.Clone(all[lo:hi])}}}
	case *dap.SetVariableRequest:
		args := r.Arguments
		d.sets = append(d.sets, args)
		problem, rejected := d.rejects[args.Value]
		if rejected {
			return fail(dapwire.ErrorDetail{Message: dapwire.MessageEvalCompile, ID: dapwire.ErrIDEvalCompile, Format: problem + "\nand a second line"})
		}
		kids := d.children[args.VariablesReference]
		i := slices.IndexFunc(kids, func(v dap.Variable) bool { return v.Name == args.Name })
		if i < 0 {
			return fail(dapwire.ErrorDetail{Message: "no such child", Format: "no such variable: " + args.Name})
		}
		hint := kids[i].PresentationHint
		if hint != nil && slices.Contains(hint.Attributes, "readOnly") {
			return fail(dapwire.ErrorDetail{Message: "read-only", Format: args.Name + " is read-only"})
		}
		kids[i].Value = args.Value
		return []dap.Message{&dap.SetVariableResponse{Response: dapwire.ResponseTo(r), Body: dap.SetVariableResponseBody{Value: args.Value, Type: kids[i].Type}}}
	}
	return fail(dapwire.ErrorDetail{Message: dapwire.MessageUnsupported, ID: dapwire.ErrIDUnsupported})
}

// setResult makes the value of an expression, which is what a program changes between two stops.
func (d *watchDebuggee) setResult(expr string, body dap.EvaluateResponseBody) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.failures, expr)
	d.results[expr] = body
}

// setFailure makes the expression fail, with the error that the debuggee answers.
func (d *watchDebuggee) setFailure(expr string, detail dapwire.ErrorDetail) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.failures[expr] = detail
}

// rejectValue makes setVariable refuse the expression value, with the problem that a compile error has.
func (d *watchDebuggee) rejectValue(value, problem string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rejects[value] = problem
}

// setScopes gives the scopes of a frame.
func (d *watchDebuggee) setScopes(frame int, scopes ...dap.Scope) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scopes[frame] = scopes
}

// setChildren gives the children of a container, all of them in order.
func (d *watchDebuggee) setChildren(ref int, vars ...dap.Variable) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.children[ref] = vars
}

// evaluated returns the arguments of the evaluate requests that the debuggee has had.
func (d *watchDebuggee) evaluated() []dap.EvaluateArguments {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.evals)
}

// expressions returns the expressions of the evaluate requests, in order.
func (d *watchDebuggee) expressions() []string {
	var out []string
	for _, a := range d.evaluated() {
		out = append(out, a.Expression)
	}
	return out
}

// pagesOf returns the (start, count) of the requests for the children of a container.
func (d *watchDebuggee) pagesOf(ref int) [][2]int {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out [][2]int
	for _, a := range d.pages {
		if a.VariablesReference == ref {
			out = append(out, [2]int{a.Start, a.Count})
		}
	}
	return out
}

// assigned returns the arguments of the setVariable requests that the debuggee has had.
func (d *watchDebuggee) assigned() []dap.SetVariableArguments {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.sets)
}
