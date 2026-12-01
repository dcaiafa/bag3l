package dapserver_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the requests that evaluate (evaluate, setExpression, setVariable with an
// expression, completions) are sessions over the real engine, as the other tests of the
// execution group are: the program stops at a breakpoint, and the client asks.

// evalProgram is the program that most of them debug, stopped at dbg.tick(). main has a
// variable of each kind that matters: an int, a list, a map that has a map in it and a key
// that is not a name, and a closure. The package has a global, and functions: one that
// changes it, one that takes time and one that throws an error whose data is a list that
// has itself in it.
const evalProgram = `
import "dbg"
import "error"

var g = 100

func helper(n) { return n * 2 }

func bump() {
	g = g + 1
	return g
}

func slow(n) {
	sleep(n)
	return n
}

func cyc() {
	var l = [1]
	l[0] = l
	throw error.Error("cyclic", l)
}

func main() {
	var x = 41
	var xs = [10, 20, 30]
	var cfg = {name: "bag3l", net: {host: "h", port: 80}}
	cfg["not ident"] = 1
	var f = func() { return x }
	dbg.tick()
	print(x, xs, cfg, f)
}
`

// evalStop is a program stopped at a line, with a client attached.
type evalStop struct {
	*execHarness
	c     *daptest.Client
	frame int // The id of the innermost frame, which is main.
}

// startEval runs src until the breakpoint that is set at the line that has at, and
// returns the program stopped there.
func startEval(t *testing.T, src, at string) *evalStop {
	t.Helper()
	eh := startExec(t, src)
	return stopEval(t, eh, eh.connect(), src, at)
}

// stopEval is startEval for a client that is connected already.
func stopEval(t *testing.T, eh *execHarness, c *daptest.Client, src, at string) *evalStop {
	t.Helper()
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: lineOf(t, src, at)})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.StoppedEvent](c)
	top := callStackTrace(t, c, 1, 0, 1).StackFrames[0]
	return &evalStop{execHarness: eh, c: c, frame: top.Id}
}

func evaluateRequest(frame int, expression, context string, format *dap.ValueFormat) *dap.EvaluateRequest {
	return &dap.EvaluateRequest{
		Request:   dapwire.RequestHeader("evaluate"),
		Arguments: dap.EvaluateArguments{Expression: expression, FrameId: frame, Context: context, Format: format},
	}
}

// evaluate evaluates in the innermost frame, in the context repl, and expects a value.
func (s *evalStop) evaluate(t testing.TB, expression string) dap.EvaluateResponseBody {
	t.Helper()
	return daptest.CallAs[*dap.EvaluateResponse](s.c, evaluateRequest(s.frame, expression, "repl", nil)).Body
}

// evaluateFails evaluates in the innermost frame, in the context repl, and expects the
// error response.
func (s *evalStop) evaluateFails(t testing.TB, expression string) *dap.ErrorResponse {
	t.Helper()
	return callError(t, s.c, evaluateRequest(s.frame, expression, "repl", nil))
}

// requireEvalError requires an error response whose short message and id are these, and
// returns its text for the user.
func requireEvalError(t testing.TB, resp *dap.ErrorResponse, message string, id int) string {
	t.Helper()
	require.Equal(t, message, resp.Message)
	require.NotNil(t, resp.Body.Error)
	require.Equal(t, id, resp.Body.Error.Id)
	return resp.Body.Error.Format
}

// readResponses reads what the server sends until n responses have come, which can be in
// any order when requests that do not wait are among them, and returns the responses by
// the number of their request and the events that came meanwhile.
func readResponses(t testing.TB, c *daptest.Client, n int) (map[int]dap.ResponseMessage, []dap.Message) {
	t.Helper()
	responses := make(map[int]dap.ResponseMessage)
	var events []dap.Message
	for len(responses) < n {
		msg := c.Next()
		resp, ok := msg.(dap.ResponseMessage)
		if !ok {
			events = append(events, msg)
			continue
		}
		responses[resp.GetResponse().RequestSeq] = resp
	}
	return responses, events
}

// An expression is evaluated in the scope of the frame: its result is described as a
// variable is, with the reference to its children, which variables reads, and whatever
// the context, a value is a value. frameId 0 is the scope of the program.
func TestEvaluate(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	// A value that has no children.
	require.Equal(t, dap.EvaluateResponseBody{Result: "42", Type: "Int"}, s.evaluate(t, "x + 1"))
	require.Equal(t, dap.EvaluateResponseBody{Result: `"bag3l!"`, Type: "str"}, s.evaluate(t, `cfg.name + "!"`))
	require.Equal(t, dap.EvaluateResponseBody{Result: "nil", Type: "nil"}, s.evaluate(t, "nil"))

	// A value that has: a list is indexed and a map is named, and the reference reads them.
	xs := s.evaluate(t, "xs")
	require.Equal(t, "list(3) [10, 20, 30]", xs.Result)
	require.Equal(t, "list", xs.Type)
	require.Positive(t, xs.VariablesReference)
	require.Equal(t, 3, xs.IndexedVariables)
	require.Zero(t, xs.NamedVariables)
	elems := callVariables(t, s.c, xs.VariablesReference)
	require.Equal(t, []string{"[0]", "[1]", "[2]"}, []string{elems[0].Name, elems[1].Name, elems[2].Name})
	require.Equal(t, "20", elems[1].Value)

	cfg := s.evaluate(t, "cfg")
	require.Equal(t, 3, cfg.NamedVariables)
	entries := variablesNamed(callVariables(t, s.c, cfg.VariablesReference))
	require.Contains(t, entries, `["not ident"]`)
	require.Equal(t, `map(2) {host: "h", port: 80}`, entries["net"].Value)

	// A list that the expression makes has a reference of its own, and a closure its
	// captures.
	made := s.evaluate(t, "[x, x + 1]")
	require.Equal(t, 2, made.IndexedVariables)
	require.Equal(t, "42", callVariables(t, s.c, made.VariablesReference)[1].Value)
	f := s.evaluate(t, "f")
	require.Equal(t, "Func", f.Type)
	require.Equal(t, "41", callVariables(t, s.c, f.VariablesReference)[0].Value)

	// Every context gives the value, and so does one that is not a context, or none.
	for _, context := range []string{"repl", "watch", "hover", "clipboard", "variables", "bogus", ""} {
		resp := daptest.CallAs[*dap.EvaluateResponse](s.c, evaluateRequest(s.frame, "x + 1", context, nil))
		require.Equal(t, "42", resp.Body.Result, "context %q", context)
	}

	// Without a frame the scope is the program's: its globals and functions, and not the
	// variables of a function.
	resp := daptest.CallAs[*dap.EvaluateResponse](s.c, evaluateRequest(0, "g + helper(2)", "repl", nil))
	require.Equal(t, "104", resp.Body.Result)
	noFrame := callError(t, s.c, evaluateRequest(0, "x", "repl", nil))
	require.Contains(t, requireEvalError(t, noFrame, "compile error", dapwire.ErrIDEvalCompile), `"x" not found`)

	// An evaluation has real effects, and the program sees them.
	require.Equal(t, "101", s.evaluate(t, "bump()").Result)
	require.Equal(t, "102", s.evaluate(t, "bump()").Result)
	require.Equal(t, "102", s.evaluate(t, "g").Result)

	// The references are good until the program runs again, and not after.
	step(t, s.execHarness, s.c, "next", "")
	stale := callError(t, s.c, &dap.VariablesRequest{
		Request:   dapwire.RequestHeader("variables"),
		Arguments: dap.VariablesArguments{VariablesReference: xs.VariablesReference},
	})
	require.Equal(t, "stale reference", stale.Message)
	staleFrame := callError(t, s.c, evaluateRequest(s.frame, "x", "repl", nil))
	require.Equal(t, "stale reference", staleFrame.Message)
	invalid := callError(t, s.c, evaluateRequest(99999, "x", "repl", nil))
	require.Equal(t, "invalid reference", invalid.Message)
}

// The format of the request asks for integers in hexadecimal, for the result and for its
// children when variables is asked with the format as well. Nothing else changes.
func TestEvaluateFormatHex(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")
	hex := &dap.ValueFormat{Hex: true}
	evalHex := func(expression string) dap.EvaluateResponseBody {
		return daptest.CallAs[*dap.EvaluateResponse](s.c, evaluateRequest(s.frame, expression, "repl", hex)).Body
	}

	require.Equal(t, "255", s.evaluate(t, "255").Result)
	require.Equal(t, "0xff", evalHex("255").Result)
	require.Equal(t, "-0xff", evalHex("-255").Result)
	require.Equal(t, "0x0", evalHex("0").Result)
	require.Equal(t, "2.5", evalHex("2.5").Result, "a float is not an int")
	require.Equal(t, `"255"`, evalHex(`"255"`).Result)

	xs := evalHex("xs")
	require.Equal(t, "list(3) [0xa, 0x14, 0x1e]", xs.Result)
	hexArg := func(a *dap.VariablesArguments) { a.Format = hex }
	require.Equal(t, "0x14", callVariables(t, s.c, xs.VariablesReference, hexArg)[1].Value)
	require.Equal(t, "20", callVariables(t, s.c, xs.VariablesReference)[1].Value)

	locals := callScopes(t, s.c, s.frame)[0]
	require.Equal(t, "0x29", variablesNamed(callVariables(t, s.c, locals.VariablesReference, hexArg))["x"].Value)
	require.Equal(t, "41", variablesNamed(callVariables(t, s.c, locals.VariablesReference))["x"].Value)
	require.Equal(t, `map(2) {host: "h", port: 0x50}`, evalHex("cfg.net").Result)
}

// Each way that an evaluation fails has its own message and id, with what the user is
// told in the text, and leaves the program as it was.
func TestEvaluateErrors(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	// The text does not compile: every problem, with its position, and the first in
	// variables, from 1 as this client counts, in UTF-16 code units.
	text := requireEvalError(t, s.evaluateFails(t, "x + nosuch"), "compile error", dapwire.ErrIDEvalCompile)
	require.Equal(t, `1:5: Symbol "nosuch" not found.`, text)
	resp := s.evaluateFails(t, "x +\n  nosuch + other")
	text = requireEvalError(t, resp, "compile error", dapwire.ErrIDEvalCompile)
	require.Equal(t, "2:3: Symbol \"nosuch\" not found.\n2:12: Symbol \"other\" not found.", text)
	require.Equal(t, map[string]string{dapwire.ErrVarLine: "2", dapwire.ErrVarColumn: "3"}, resp.Body.Error.Variables)
	require.False(t, resp.Body.Error.ShowUser, "an evaluation is shown where it was asked for")

	// The characters before the problem are counted as the client does: 😀 is two.
	resp = s.evaluateFails(t, `"é😀" + nosuch`)
	require.Equal(t, `1:9: Symbol "nosuch" not found.`, requireEvalError(t, resp, "compile error", dapwire.ErrIDEvalCompile))
	require.Equal(t, "9", resp.Body.Error.Variables[dapwire.ErrVarColumn])

	for _, bad := range []string{"x +", "", "x; x", "var y = 1", "str", "x = 1 +"} {
		requireEvalError(t, s.evaluateFails(t, bad), "compile error", dapwire.ErrIDEvalCompile)
	}
	text = requireEvalError(t, s.evaluateFails(t, strings.Repeat("a + ", 100)+"1"), "compile error", dapwire.ErrIDEvalCompile)
	require.Equal(t, maxDiagnosticsShown+1, len(strings.Split(text, "\n")), "the text of an error with many problems is cut")
	require.Contains(t, text, "... and 80 more")

	// An assignment is not an expression, and is not run.
	text = requireEvalError(t, s.evaluateFails(t, "x = 1"), "not an expression", dapwire.ErrIDInvalidRequest)
	require.Contains(t, text, "setExpression")
	require.Equal(t, "41", s.evaluate(t, "x").Result)

	// The expression raised an error: the language's message, and the stack that it was
	// raised in, which is the expression's and what it called.
	text = requireEvalError(t, s.evaluateFails(t, "1 / 0"), "runtime error", dapwire.ErrIDEvalRuntime)
	require.Equal(t, "divide by zero\n <eval>:1  $eval", text)
	text = requireEvalError(t, s.evaluateFails(t, "xs[10]"), "runtime error", dapwire.ErrIDEvalRuntime)
	require.Contains(t, text, "cannot index")

	// What it threw is shown as the debugger shows an error, by its message, and not by
	// asking its data for its text, which does not end for a list that has itself in it.
	text = requireEvalError(t, s.evaluateFails(t, "cyc()"), "runtime error", dapwire.ErrIDEvalRuntime)
	throwLine := lineOf(t, evalProgram, `throw error.Error("cyclic", l)`)
	require.Equal(t, fmt.Sprintf("cyclic\n main.b3:%d  cyc\n <eval>:1  $eval", throwLine), text)

	// A call to a function that returns nothing has no value, and is the language's error.
	text = requireEvalError(t, s.evaluateFails(t, "dbg.tick()"), "runtime error", dapwire.ErrIDEvalRuntime)
	require.Contains(t, text, "expected to return at least 1 values")

	// The program is as it was: stopped here, and evaluating.
	require.Equal(t, "42", s.evaluate(t, "x + 1").Result)
	require.Equal(t, "main", callStackTrace(t, s.c, 1, 0, 1).StackFrames[0].Name)
}

// maxDiagnosticsShown is how many problems of a compile error the text for the user has,
// as the server cuts it.
const maxDiagnosticsShown = 20

// Evaluation needs the world stopped: before the program has started, and while it runs,
// every request that evaluates fails with notStopped, and the program is not touched.
func TestEvaluationNeedsAStop(t *testing.T) {
	src := `
import "dbg"

func main() {
	var x = 1
	while true {
		dbg.tick()
	}
}
`
	eh := startExec(t, src)
	c := eh.connect()

	requests := []dap.RequestMessage{
		evaluateRequest(0, "1", "repl", nil),
		&dap.SetExpressionRequest{
			Request:   dapwire.RequestHeader("setExpression"),
			Arguments: dap.SetExpressionArguments{Expression: "x", Value: "1"},
		},
		&dap.CompletionsRequest{
			Request:   dapwire.RequestHeader("completions"),
			Arguments: dap.CompletionsArguments{Text: "x", Column: 2},
		},
	}
	for _, req := range requests {
		failure := callError(t, c, req)
		require.Equal(t, "notStopped", failure.Message, "before the start: %s", req.GetRequest().Command)
	}

	c.ConfigurationDone()
	eh.s.WaitTicks(100)
	for _, req := range requests {
		failure := callError(t, c, req)
		require.Equal(t, "notStopped", failure.Message, "while it runs: %s", req.GetRequest().Command)
		require.Equal(t, dapwire.ErrIDNotStopped, failure.Body.Error.Id)
	}
}

// An evaluation that has a time limit is aborted when it takes longer: the contexts but
// repl have a second, and repl has none, so what takes long is waited for. The program is
// stopped as it was, and the next evaluation works.
func TestEvaluateTimeLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := startEval(t, evalProgram, "dbg.tick()")

		require.Equal(t, "7", s.evaluate(t, "slow(7)").Result, "repl waits")
		for _, context := range []string{"hover", "watch", "clipboard", "variables"} {
			failure := callError(t, s.c, evaluateRequest(s.frame, "slow(3600)", context, nil))
			text := requireEvalError(t, failure, "timeout", dapwire.ErrIDEvalTimeout)
			require.Contains(t, text, "1s", context)
		}
		require.Equal(t, "4", s.evaluate(t, "slow(0) + 4").Result)
	})
}

// A pause cancels the evaluation that is running and does not end the stop: the request
// fails as cancelled, no event says that the program ran, and the program is stopped, with
// what it showed, as it was.
func TestPauseCancelsAnEvaluation(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")
	mark := len(s.tr.Summary())

	eval := s.c.Send(evaluateRequest(s.frame, "dbg.block()", "repl", nil))
	s.s.WaitBlocked(1)
	pause := s.c.Send(&dap.PauseRequest{Request: dapwire.RequestHeader("pause"), Arguments: dap.PauseArguments{ThreadId: 1}})

	responses, events := readResponses(t, s.c, 2)
	require.Empty(t, events)
	require.IsType(t, &dap.PauseResponse{}, responses[pause])
	failure, ok := responses[eval].(*dap.ErrorResponse)
	require.True(t, ok, "%+v", responses[eval])
	text := requireEvalError(t, failure, "cancelled", dapwire.ErrIDCancelled)
	require.Contains(t, text, "cancelled")
	require.ElementsMatch(t, []string{"response:pause", "error:evaluate"}, s.since(mark))

	require.Equal(t, debugger.StateStopped, s.s.Engine().State())
	require.Equal(t, "42", s.evaluate(t, "x + 1").Result)
	require.Equal(t, "main", callStackTrace(t, s.c, 1, 0, 1).StackFrames[0].Name)
}

// Only one evaluation runs at a time: one that is asked for while another runs fails at
// once with its own message, and the one that runs is not disturbed.
func TestEvaluationInProgress(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	done := make(chan error, 1)
	go func() {
		_, err := s.s.Engine().Evaluate(context.Background(), debugger.FrameID(s.frame), "dbg.block()", debugger.EvalRepl)
		done <- err
	}()
	s.s.WaitBlocked(1)

	for _, req := range []dap.RequestMessage{
		evaluateRequest(s.frame, "1", "repl", nil),
		&dap.SetExpressionRequest{
			Request:   dapwire.RequestHeader("setExpression"),
			Arguments: dap.SetExpressionArguments{Expression: "x", Value: "1", FrameId: s.frame},
		},
	} {
		failure := callError(t, s.c, req)
		text := requireEvalError(t, failure, "evaluation in progress", dapwire.ErrIDEvalInProgress)
		require.Contains(t, text, "another evaluation")
	}

	s.s.Unblock()
	require.Error(t, <-done, "it returned nothing")
	require.Equal(t, "42", s.evaluate(t, "x + 1").Result)
}

// terminate and disconnect with terminateDebuggee do not wait behind an evaluation that
// has no end: the engine cancels it, and the program ends, with the events that it does.
// A plain disconnect ends the evaluation too, with the end of the session, and the program
// goes on to its end.
func TestTerminateDuringAnEvaluation(t *testing.T) {
	for _, how := range []string{"terminate", "disconnect"} {
		t.Run(how, func(t *testing.T) {
			s := startEval(t, evalProgram, "dbg.tick()")

			eval := s.c.Send(evaluateRequest(s.frame, "dbg.block()", "repl", nil))
			s.s.WaitBlocked(1)
			var end int
			if how == "terminate" {
				end = s.c.Send(&dap.TerminateRequest{Request: dapwire.RequestHeader("terminate")})
			} else {
				end = s.c.Send(&dap.DisconnectRequest{
					Request:   dapwire.RequestHeader("disconnect"),
					Arguments: &dap.DisconnectArguments{TerminateDebuggee: true},
				})
			}

			// Everything that the server says, until it closes the connection.
			responses := make(map[int]dap.ResponseMessage)
			var names []string
			for {
				msg, err := s.c.ReadMessage()
				if err != nil {
					break
				}
				switch m := msg.(type) {
				case dap.ResponseMessage:
					responses[m.GetResponse().RequestSeq] = m
				case dap.EventMessage:
					names = append(names, m.GetEvent().Event)
				}
			}
			require.True(t, responses[end].GetResponse().Success, "%+v", responses[end])
			require.Subset(t, names, []string{"exited", "terminated"})

			// The evaluation was ended, which is what made the program able to end, and its
			// response, if the client was still there to get it, says why.
			failure, answered := responses[eval].(*dap.ErrorResponse)
			if answered {
				require.Equal(t, "terminating", failure.Message)
			}
			require.Error(t, s.s.WaitExit())
		})
	}
}

func TestDetachDuringAnEvaluation(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	s.c.Send(evaluateRequest(s.frame, "dbg.block()", "repl", nil))
	s.s.WaitBlocked(1)

	// The response to the disconnect is the last thing that the client is sent, and the
	// request that was running is not answered.
	mark := len(s.tr.Summary())
	require.IsType(t, &dap.DisconnectResponse{}, s.c.Disconnect(false))
	require.Equal(t, []string{"response:disconnect"}, s.since(mark))

	require.NoError(t, s.s.WaitExit(), "the program went on, and ended as it does")
	require.NotEmpty(t, s.s.Output())
}

// A value of an expression that is as big as the program can make it is described in a
// bounded number of characters, and its children are read in pages that the server caps,
// whatever the request asks for.
func TestEvaluateResultsAreBounded(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	long := s.evaluate(t, `str.repeat("ab", 500000)`)
	require.Less(t, len(long.Result), 300)
	require.Contains(t, long.Result, "(1000000 chars)")
	full := callVariables(t, s.c, long.VariablesReference)
	require.Equal(t, "full", full[0].Name)

	big := s.evaluate(t, "list.into(range(20000))")
	require.Less(t, len(big.Result), 100)
	require.Equal(t, 20000, big.IndexedVariables)
	all := callVariables(t, s.c, big.VariablesReference, func(a *dap.VariablesArguments) { a.Count = 1 << 30 })
	require.Len(t, all, debugger.MaxChildren)
	require.Equal(t, "[9999]", all[len(all)-1].Name)
}

// A text that a client sends is refused when it is longer than the server reads: the
// expression of evaluate and of setExpression, the value of setExpression and of
// setVariable, and the text of completions. One as long as it can be is answered.
func TestOverlongTextsAreRefused(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")
	locals := callScopes(t, s.c, s.frame)[0]
	limit := 64 << 10
	over := strings.Repeat("1", limit+1)

	for name, req := range map[string]dap.RequestMessage{
		"evaluate": evaluateRequest(s.frame, over, "repl", nil),
		"setExpression, the expression": &dap.SetExpressionRequest{
			Request:   dapwire.RequestHeader("setExpression"),
			Arguments: dap.SetExpressionArguments{Expression: over, Value: "1", FrameId: s.frame},
		},
		"setExpression, the value": &dap.SetExpressionRequest{
			Request:   dapwire.RequestHeader("setExpression"),
			Arguments: dap.SetExpressionArguments{Expression: "x", Value: over, FrameId: s.frame},
		},
		"setVariable": &dap.SetVariableRequest{
			Request:   dapwire.RequestHeader("setVariable"),
			Arguments: dap.SetVariableArguments{VariablesReference: locals.VariablesReference, Name: "x", Value: over},
		},
		"completions": &dap.CompletionsRequest{
			Request:   dapwire.RequestHeader("completions"),
			Arguments: dap.CompletionsArguments{Text: over, Column: 1, FrameId: s.frame},
		},
	} {
		failure := callError(t, s.c, req)
		text := requireEvalError(t, failure, "invalid request", dapwire.ErrIDInvalidRequest)
		require.Contains(t, text, "65537 bytes long", name)
	}
	require.Equal(t, "41", s.evaluate(t, "x").Result, "nothing ran")

	// As long as it can be: a string of 65536 bytes, quotes included.
	fits := `"` + strings.Repeat("a", limit-2) + `"`
	require.Len(t, fits, limit)
	require.Contains(t, s.evaluate(t, fits).Result, "(65534 chars)")
}
