package tui_test

import (
	"context"
	"net"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// variablesDebuggee is a debuggee that a test scripts: it speaks DAP over an in-memory pipe, answers the
// handshake, and then the requests that the Variables pane makes (scopes, variables, setVariable and
// dataBreakpointInfo) from the data that the test gave it, and records them. conn is the connection that
// the client made to it, which is what the fake session gives to Session.Query.
type variablesDebuggee struct {
	t    *testing.T
	wire *dapwire.Conn
	conn *client.Conn

	mu       sync.Mutex
	scopes   map[int][]dap.Scope    // By frame id.
	children map[int][]dap.Variable // By variables reference: all the children, in order.
	infos    map[string]dap.DataBreakpointInfoResponseBody
	failures map[int]string // By variables reference: the text of the error that the request for its children fails with.
	rejects  map[string]string
	vars     []dap.VariablesArguments
	sets     []dap.SetVariableArguments
	dataReqs []dap.DataBreakpointInfoArguments
}

// variablesNewDebuggee connects a client to a new scripted debuggee, whose capabilities are caps, and closes
// the connection when the test ends.
func variablesNewDebuggee(t *testing.T, caps dap.Capabilities) *variablesDebuggee {
	t.Helper()
	cs, ss := net.Pipe()
	d := &variablesDebuggee{
		t:        t,
		wire:     dapwire.NewConn(dapwire.Config{Transport: ss}),
		scopes:   make(map[int][]dap.Scope),
		children: make(map[int][]dap.Variable),
		infos:    make(map[string]dap.DataBreakpointInfoResponseBody),
		failures: make(map[int]string),
		rejects:  make(map[string]string),
	}
	go d.serve(caps)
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
func (d *variablesDebuggee) serve(caps dap.Capabilities) {
	for {
		msg, _ := d.wire.Read(dapwire.MaxBody)
		if msg == nil {
			return
		}
		req, ok := msg.(dap.RequestMessage)
		if !ok {
			continue
		}
		for _, out := range d.answer(req, caps) {
			_, err := d.wire.Send(out)
			if err != nil {
				return
			}
		}
	}
}

// answer returns the messages that answer a request, in the order that they are sent.
func (d *variablesDebuggee) answer(req dap.RequestMessage, caps dap.Capabilities) []dap.Message {
	d.mu.Lock()
	defer d.mu.Unlock()
	seq, command := req.GetRequest().Seq, req.GetRequest().Command
	fail := func(detail dapwire.ErrorDetail) []dap.Message {
		return []dap.Message{dapwire.ErrorTo(seq, command, detail)}
	}
	switch r := req.(type) {
	case *dap.InitializeRequest:
		return []dap.Message{&dap.InitializeResponse{Response: dapwire.ResponseTo(r), Body: caps}}
	case *dap.AttachRequest:
		return []dap.Message{&dap.AttachResponse{Response: dapwire.ResponseTo(r)}, &dap.InitializedEvent{Event: dapwire.EventHeader("initialized")}}
	case *dapwire.StatusRequest:
		return []dap.Message{&dapwire.StatusResponse{Response: dapwire.ResponseTo(r), Body: dapwire.StatusBody{
			State: dapwire.StateStopped, Args: []string{}, ProtocolVersion: dapwire.ProtocolVersion,
		}}}
	case *dap.ScopesRequest:
		return []dap.Message{&dap.ScopesResponse{Response: dapwire.ResponseTo(r), Body: dap.ScopesResponseBody{Scopes: d.scopes[r.Arguments.FrameId]}}}
	case *dap.VariablesRequest:
		args := r.Arguments
		d.vars = append(d.vars, args)
		text, failing := d.failures[args.VariablesReference]
		if failing {
			return fail(dapwire.ErrorDetail{Message: "the reference is stale", Format: text})
		}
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
		kids[i].Value = args.Value
		return []dap.Message{&dap.SetVariableResponse{Response: dapwire.ResponseTo(r), Body: dap.SetVariableResponseBody{Value: args.Value, Type: kids[i].Type}}}
	case *dap.DataBreakpointInfoRequest:
		d.dataReqs = append(d.dataReqs, r.Arguments)
		return []dap.Message{&dap.DataBreakpointInfoResponse{Response: dapwire.ResponseTo(r), Body: d.infos[r.Arguments.Name]}}
	}
	return fail(dapwire.ErrorDetail{Message: dapwire.MessageUnsupported, ID: dapwire.ErrIDUnsupported})
}

// failChildren makes the requests for the children of a container fail with text, until it is called with none.
func (d *variablesDebuggee) failChildren(ref int, text string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if text == "" {
		delete(d.failures, ref)
		return
	}
	d.failures[ref] = text
}

// rejectValue makes setVariable refuse the expression value, with the problem that a compile error has.
func (d *variablesDebuggee) rejectValue(value, problem string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rejects[value] = problem
}

// setInfo sets the answer of dataBreakpointInfo for a name.
func (d *variablesDebuggee) setInfo(name string, info dap.DataBreakpointInfoResponseBody) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.infos[name] = info
}

// setValue changes the value of the child of a container, which is what a program does between two stops.
func (d *variablesDebuggee) setValue(ref int, name, value string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	kids := d.children[ref]
	i := slices.IndexFunc(kids, func(v dap.Variable) bool { return v.Name == name })
	require.GreaterOrEqual(d.t, i, 0, "the container %d has no %q", ref, name)
	kids[i].Value = value
}

// setChild adds a child to a container, or replaces the one that has the name.
func (d *variablesDebuggee) setChild(ref int, v dap.Variable) {
	d.mu.Lock()
	defer d.mu.Unlock()
	kids := d.children[ref]
	i := slices.IndexFunc(kids, func(k dap.Variable) bool { return k.Name == v.Name })
	if i < 0 {
		d.children[ref] = append(kids, v)
		return
	}
	kids[i] = v
}

// variableRequests returns the arguments of the variables requests that the debuggee has had, for one container.
func (d *variablesDebuggee) variableRequests(ref int) []dap.VariablesArguments {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []dap.VariablesArguments
	for _, a := range d.vars {
		if a.VariablesReference == ref {
			out = append(out, a)
		}
	}
	return out
}

// setRequests returns the arguments of the setVariable requests that the debuggee has had.
func (d *variablesDebuggee) setRequests() []dap.SetVariableArguments {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.sets)
}

// The references of the program that the tests debug: a frame of count, with the scopes that spec 10.1 lists.
const (
	variablesRefLocals    = 100
	variablesRefCaptures  = 101
	variablesRefGlobals   = 102
	variablesRefILStack   = 103
	variablesRefRegisters = 104
	variablesRefWords     = 110 // A list of 5,000 elements: the elements are paged.
	variablesRefCfg       = 120 // A map.
	variablesRefOuter     = 200 // The locals of the caller.
)

// variablesFrames are the frames of the program: count, which is the frame of the stop, and its caller.
func variablesFrames() []dap.StackFrame {
	wc := &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: 12, Source: wc},
		{Id: 2, Name: "main", Line: 21, Source: wc},
	}
}

// variablesScript gives the debuggee the data of the program: the scopes of the two frames, the variables of
// count, a list of 5,000 elements, a map, and the locals of main.
func variablesScript(d *variablesDebuggee) {
	d.mu.Lock()
	defer d.mu.Unlock()
	scope := func(name string, ref, named int) dap.Scope {
		return dap.Scope{Name: name, VariablesReference: ref, NamedVariables: named, Expensive: name == "Registers" || name == "IL Stack"}
	}
	d.scopes[1] = []dap.Scope{
		scope("Locals", variablesRefLocals, 5), scope("Captures", variablesRefCaptures, 0), scope("Globals", variablesRefGlobals, 1),
		scope("IL Stack", variablesRefILStack, 3), scope("Registers", variablesRefRegisters, 2),
	}
	d.scopes[2] = []dap.Scope{scope("Locals", variablesRefOuter, 1), scope("Captures", variablesRefCaptures, 0)}

	param := &dap.VariablePresentationHint{Attributes: []string{dapwire.AttrParam}}
	readOnly := &dap.VariablePresentationHint{Attributes: []string{"readOnly"}}
	d.children[variablesRefLocals] = []dap.Variable{
		{Name: "path", Value: `"notes.txt"`, Type: "str", EvaluateName: "path", PresentationHint: param},
		{Name: "n", Value: "0", Type: "Int", EvaluateName: "n"},
		{Name: "words", Value: "list(5000) [0, 1, 4, 9, 16]", Type: "list", EvaluateName: "words", VariablesReference: variablesRefWords, IndexedVariables: 5000},
		{Name: "cfg", Value: `map(2) {limit: 10, mode: "fast"}`, Type: "map", EvaluateName: "cfg", VariablesReference: variablesRefCfg, NamedVariables: 2},
		{Name: "re", Value: "a+b", Type: "Regex", EvaluateName: "re"},
	}
	d.children[variablesRefGlobals] = []dap.Variable{{Name: "limit", Value: "10", Type: "Int", EvaluateName: "limit"}}
	d.children[variablesRefRegisters] = []dap.Variable{
		{Name: "ip", Value: "12", Type: "Int", PresentationHint: readOnly},
		{Name: "sp", Value: "4", Type: "Int", PresentationHint: readOnly},
	}
	words := make([]dap.Variable, 5000)
	for i := range words {
		words[i] = dap.Variable{Name: "[" + strconv.Itoa(i) + "]", Value: strconv.Itoa(i * i), Type: "Int", EvaluateName: "words[" + strconv.Itoa(i) + "]"}
	}
	d.children[variablesRefWords] = words
	d.children[variablesRefCfg] = []dap.Variable{
		{Name: "limit", Value: "10", Type: "Int", EvaluateName: `cfg.limit`},
		{Name: "mode", Value: `"fast"`, Type: "str", EvaluateName: `cfg.mode`},
	}
	d.children[variablesRefOuter] = []dap.Variable{{Name: "n", Value: "99", Type: "Int", EvaluateName: "n"}}
}
