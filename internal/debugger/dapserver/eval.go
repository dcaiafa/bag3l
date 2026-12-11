package dapserver

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is the requests that evaluate an expression (specs/debugger.md sections 10.3,
// 11 and 13.3): evaluate and setExpression. setVariable, whose value is an expression
// too, is with the other requests about variables (exec_stack.go), and completions has
// a file of its own (eval_complete.go). The failures are mapped in eval_errors.go.
//
// An evaluation runs the user's code in the stopped program, so what these handlers
// share is how they wait. They call the engine with the context of the request
// (RequestContext.Context), which ends the evaluation when the session does, and not
// through engineCall, whose goroutine would go on running an expression that nobody waits
// for. They are registered DoNotHoldEvents: an expression can run for as long as the
// user lets it, and nothing that it causes has to come after its response, so the
// events of the program go out while it runs. They are not Immediate: they wait their
// turn in the worker, and pause, terminate and disconnect, which are, reach the engine
// while one runs. pause cancels the evaluation and the stop stays; terminate and
// disconnect with terminateDebuggee end the program, whose Terminate cancels the
// evaluation and waits for it to end (Engine.Terminate); a disconnect that detaches ends
// the session, and with it the context of the request.

// maxExpressionBytes is the longest text of an expression that a request is answered
// for: the text of evaluate, setExpression (each of the two), setVariable (its value)
// and completions. The text comes from a client, and the compiler and the parser would
// read all of it; 64 KiB is more than anyone types.
const maxExpressionBytes = 64 << 10

// checkTextSize returns the error response for a text, which is called what in the
// message, that is longer than maxExpressionBytes, and nil for one that is not.
func checkTextSize(what, text string) error {
	if len(text) <= maxExpressionBytes {
		return nil
	}
	return &RequestError{
		Message: "invalid request",
		ID:      dapwire.ErrIDInvalidRequest,
		Format:  fmt.Sprintf("the %s is %d bytes long, and the longest that is accepted is %d", what, len(text), maxExpressionBytes),
	}
}

// evalContext returns the context of the engine that the context of an evaluate request
// names: repl, watch, hover, clipboard or variables. Any other, and none, is repl (spec
// 13.3), which is the one with no time limit: it is what a client that does not say
// is most likely doing, and the others are the ones that a client asks for by name.
func evalContext(context string) debugger.EvalContext {
	switch context {
	case "watch":
		return debugger.EvalWatch
	case "hover":
		return debugger.EvalHover
	case "clipboard":
		return debugger.EvalClipboard
	case "variables":
		return debugger.EvalVariables
	default:
		return debugger.EvalRepl
	}
}

// evaluate answers evaluate: the expression is evaluated in the scope of the frame, which
// frameId 0, and none, leaves out (the scope is then the program's: its globals and
// functions, and the builtins), and the response describes the value as variables does a
// variable: its summary as the result, its type, and the reference to read its children
// with, with the number of them, named or indexed. The format of the request, which can
// ask for integers in hexadecimal, is that of the result (viewOptions).
//
// What the failures say is in eval_errors.go. An evaluation that blocks (sleep, I/O)
// waits, in a context that has no time limit, and a pause ends it: the response is then
// the error "cancelled", and the program is stopped as it was.
func (g *execution) evaluate(rc *RequestContext, req *dap.EvaluateRequest) (*dap.EvaluateResponse, error) {
	args := req.Arguments
	err := checkTextSize("expression", args.Expression)
	if err != nil {
		return nil, err
	}

	v, err := g.eng.Evaluate(rc.Context(), debugger.FrameID(args.FrameId), args.Expression,
		evalContext(args.Context), viewOptions(args.Format)...)
	if err != nil {
		return nil, evalFailure(rc, err, args.Expression, false)
	}
	return &dap.EvaluateResponse{Body: dap.EvaluateResponseBody{
		Result:             v.Value,
		Type:               v.Type,
		VariablesReference: int(v.Handle),
		NamedVariables:     v.NamedCount,
		IndexedVariables:   v.IndexedCount,
	}}, nil
}

// setExpression answers setExpression: the value, an expression, is assigned to the
// expression, which has to be something that can be assigned (a variable, cfg.retries[0],
// xs[i]; spec 10.3), in the scope of the frame, and the response is the new value as
// evaluate gives a value.
//
// The engine assigns and gives back nothing, so the new value is read by evaluating the
// expression again. That evaluates the subexpressions of the lvalue twice: in
// `xs[next()] = 1` the call to next runs once to find the place and once more to read
// it, and the value that is shown is of the second place if next did not return the same
// each time. The assignment is made, whatever the reading says: if the reading fails,
// the response is a success whose value says that it is not available, and the reason.
//
// The text that the compiler sees is the expression, an equals sign, and the value, so
// that is what the position of a compile error is in.
func (g *execution) setExpression(rc *RequestContext, req *dap.SetExpressionRequest) (*dap.SetExpressionResponse, error) {
	args := req.Arguments
	err := checkTextSize("expression", args.Expression)
	if err != nil {
		return nil, err
	}
	err = checkTextSize("value", args.Value)
	if err != nil {
		return nil, err
	}

	frame := debugger.FrameID(args.FrameId)
	err = g.eng.Assign(rc.Context(), frame, args.Expression, args.Value)
	if err != nil {
		return nil, evalFailure(rc, err, args.Expression+" = "+args.Value, true)
	}

	// Reading the value back evaluates the subexpressions of the lvalue a second time.
	v, err := g.eng.Evaluate(rc.Context(), frame, args.Expression, debugger.EvalRepl, viewOptions(args.Format)...)
	if err != nil {
		cause := rc.Context().Err()
		if cause != nil {
			return nil, cause
		}
		failure := evalFailure(rc, err, args.Expression, false)
		return &dap.SetExpressionResponse{Body: dap.SetExpressionResponseBody{
			Value: "<unavailable: " + shortMessage(failure.Error()) + ">",
		}}, nil
	}
	return &dap.SetExpressionResponse{Body: dap.SetExpressionResponseBody{
		Value:              v.Value,
		Type:               v.Type,
		VariablesReference: int(v.Handle),
		NamedVariables:     v.NamedCount,
		IndexedVariables:   v.IndexedCount,
	}}, nil
}
