package dapserver_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

func setVariableRequest(ref int, name, value string, format *dap.ValueFormat) *dap.SetVariableRequest {
	return &dap.SetVariableRequest{
		Request:   dapwire.RequestHeader("setVariable"),
		Arguments: dap.SetVariableArguments{VariablesReference: ref, Name: name, Value: value, Format: format},
	}
}

func setExpressionRequest(frame int, expression, value string, format *dap.ValueFormat) *dap.SetExpressionRequest {
	return &dap.SetExpressionRequest{
		Request:   dapwire.RequestHeader("setExpression"),
		Arguments: dap.SetExpressionArguments{Expression: expression, Value: value, FrameId: frame, Format: format},
	}
}

// The value of setVariable is an expression, evaluated in the scope of the frame that the
// variable is in: it sees the variables, calls functions, and makes values that have
// children. What cannot be assigned is refused, and what cannot be evaluated is told
// as evaluate tells it, and the user is asked to be told of both.
func TestSetVariableTakesAnExpression(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")
	scopes := callScopes(t, s.c, s.frame)
	locals, globals, registers := scopes[0], scopes[2], scopes[4]
	set := func(ref int, name, value string) dap.SetVariableResponseBody {
		return daptest.CallAs[*dap.SetVariableResponse](s.c, setVariableRequest(ref, name, value, nil)).Body
	}

	// A variable of the frame, in terms of the others, and a global through a call of a
	// function that changes it too: the expression runs, and then the assignment is made.
	require.Equal(t, dap.SetVariableResponseBody{Value: "85", Type: "Int"}, set(locals.VariablesReference, "x", "x * 2 + len(xs)"))
	require.Equal(t, "85", s.evaluate(t, "x").Result)
	require.Equal(t, "101", set(globals.VariablesReference, "g", "bump()").Value)
	require.Equal(t, "101", s.evaluate(t, "g").Result)

	// A value that has children comes with the reference for them.
	made := set(locals.VariablesReference, "xs", "[x, x + 1, 0]")
	require.Equal(t, "list(3) [85, 86, 0]", made.Value)
	require.Equal(t, 3, made.IndexedVariables)
	require.Equal(t, "86", callVariables(t, s.c, made.VariablesReference)[1].Value)

	// An element of a list and an entry of a map, through the reference of the collection.
	xs := variablesNamed(callVariables(t, s.c, locals.VariablesReference))["xs"]
	require.Equal(t, "7", set(xs.VariablesReference, "[2]", "helper(3) + 1").Value)
	cfg := variablesNamed(callVariables(t, s.c, locals.VariablesReference))["cfg"]
	require.Equal(t, `"bag3l!"`, set(cfg.VariablesReference, "name", `cfg.name + "!"`).Value)
	require.Equal(t, "list(3) [85, 86, 7]", s.evaluate(t, "xs").Result)

	// The format of the request is that of the response.
	hex := &dap.ValueFormat{Hex: true}
	resp := daptest.CallAs[*dap.SetVariableResponse](s.c, setVariableRequest(locals.VariablesReference, "x", "255", hex))
	require.Equal(t, "0xff", resp.Body.Value)
	require.Equal(t, "255", s.evaluate(t, "x").Result)

	// What does not compile, and what fails, is told, and nothing is assigned.
	for _, bad := range []struct {
		value, message string
		id             int
	}{
		{"1 +", "compile error", dapwire.ErrIDEvalCompile},
		{"nosuch", "compile error", dapwire.ErrIDEvalCompile},
		{"1 / 0", "runtime error", dapwire.ErrIDEvalRuntime},
		{"y = 1", "compile error", dapwire.ErrIDEvalCompile},
	} {
		failure := callError(t, s.c, setVariableRequest(locals.VariablesReference, "x", bad.value, nil))
		requireEvalError(t, failure, bad.message, bad.id)
		require.True(t, failure.Body.Error.ShowUser, bad.value)
	}
	require.Equal(t, "255", s.evaluate(t, "x").Result)

	// An assignment is not a value, when it is a text that compiles.
	failure := callError(t, s.c, setVariableRequest(locals.VariablesReference, "x", "g = 1", nil))
	requireEvalError(t, failure, "not an expression", dapwire.ErrIDInvalidRequest)
	require.True(t, failure.Body.Error.ShowUser)

	// What cannot be assigned is refused after the expression has run, as the engine says.
	failure = callError(t, s.c, setVariableRequest(registers.VariablesReference, "ip", "bump()", nil))
	require.Equal(t, "the variable is read-only: ip", failure.Message)
	require.Equal(t, "102", s.evaluate(t, "g").Result, "the expression ran")
}

// setExpression assigns the value of an expression to what an expression names, in the
// scope of a frame: a variable, a path through maps, an element of a list, a global. The
// response is the new value as evaluate says it.
func TestSetExpression(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")
	set := func(expression, value string) dap.SetExpressionResponseBody {
		return daptest.CallAs[*dap.SetExpressionResponse](s.c, setExpressionRequest(s.frame, expression, value, nil)).Body
	}

	require.Equal(t, dap.SetExpressionResponseBody{Value: "42", Type: "Int"}, set("x", "x + 1"))
	require.Equal(t, "42", s.evaluate(t, "x").Result)
	require.Equal(t, "81", set("cfg.net.port", "cfg.net.port + 1").Value)
	require.Equal(t, "30", set("xs[1]", "xs[0] * 3").Value)
	require.Equal(t, "list(3) [10, 30, 30]", s.evaluate(t, "xs").Result)
	require.Equal(t, "200", set("g", "g * 2").Value)

	// A value with children has the reference to read them.
	made := set("cfg.net", `{host: "z"}`)
	require.Equal(t, `map(1) {host: "z"}`, made.Value)
	require.Equal(t, "map", made.Type)
	require.Equal(t, 1, made.NamedVariables)
	require.Equal(t, `"z"`, callVariables(t, s.c, made.VariablesReference)[0].Value)

	// The format.
	hex := &dap.ValueFormat{Hex: true}
	resp := daptest.CallAs[*dap.SetExpressionResponse](s.c, setExpressionRequest(s.frame, "x", "255", hex))
	require.Equal(t, "0xff", resp.Body.Value)
	require.Equal(t, "255", s.evaluate(t, "x").Result)

	// Without a frame, the scope is the program's.
	resp = daptest.CallAs[*dap.SetExpressionResponse](s.c, setExpressionRequest(0, "g", "1", nil))
	require.Equal(t, "1", resp.Body.Value)

	// What cannot be assigned, and what does not compile or fails, is an error that the
	// user is asked to be shown. The position of a problem is in the text that is compiled,
	// which is the expression, an equals sign and the value.
	for _, bad := range []struct {
		expression, value string
		message           string
		id                int
		text              string
	}{
		{"helper", "1", "compile error", dapwire.ErrIDEvalCompile, "1:1: helper is read-only and cannot be assigned to"},
		{"dbg", "1", "compile error", dapwire.ErrIDEvalCompile, "1:1: dbg is an import, and cannot be used as a value"},
		{"x + 1", "2", "compile error", dapwire.ErrIDEvalCompile, "1:7: unexpected ASSIGN"},
		{"x", "1 +", "compile error", dapwire.ErrIDEvalCompile, "1:8: unexpected EOF"},
		{"nosuch", "1", "compile error", dapwire.ErrIDEvalCompile, `1:1: Symbol "nosuch" not found.`},
		{"x", "1 / 0", "runtime error", dapwire.ErrIDEvalRuntime, "divide by zero\n <eval>:1  $eval"},
		{"xs[10]", "1", "runtime error", dapwire.ErrIDEvalRuntime, "cannot index list: index 10 is greater than list size 3\n <eval>:1  $eval"},
	} {
		failure := callError(t, s.c, setExpressionRequest(s.frame, bad.expression, bad.value, nil))
		require.Equal(t, bad.text, requireEvalError(t, failure, bad.message, bad.id), "%s = %s", bad.expression, bad.value)
		require.True(t, failure.Body.Error.ShowUser)
	}
	require.Equal(t, "255", s.evaluate(t, "x").Result, "nothing was assigned")
}
