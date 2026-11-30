package dapserver_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

func callSetVariable(t testing.TB, c *daptest.Client, ref int, name, value string) dap.ResponseMessage {
	t.Helper()
	return c.Call(&dap.SetVariableRequest{
		Request:   dapwire.RequestHeader("setVariable"),
		Arguments: dap.SetVariableArguments{VariablesReference: ref, Name: name, Value: value},
	})
}

// The program is stopped in a function called by main: stackTrace gives the frames,
// scopes the scopes of each, variables what is in them, with paging and the two filters,
// and setVariable changes them, with literals. What a client does with a reference
// after the program has run again, or while it runs, is told in errors of the kinds
// that spec 13.3 fixes.
func TestInspectAStoppedProgram(t *testing.T) {
	src := `
func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	var xs = [10, 20, 30]
	var m = {k: "v"}
	var s = "text"
	var n = add(1, 2)
	print(n)
}
`
	eh := startExec(t, src)
	c := eh.connect()
	sumLine := lineOf(t, src, "var sum = a + b")
	callLine := lineOf(t, src, "var n = add(1, 2)")
	printLine := lineOf(t, src, "print(n)")
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: sumLine}, dap.SourceBreakpoint{Line: printLine})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.StoppedEvent](c)

	// stackTrace: the innermost frame first, then the caller, at its call, and the
	// program's own function, which has no source.
	stack := callStackTrace(t, c, 1, 0, 0)
	require.Equal(t, 3, stack.TotalFrames)
	require.Len(t, stack.StackFrames, 3)
	add, main, program := stack.StackFrames[0], stack.StackFrames[1], stack.StackFrames[2]
	require.Equal(t, []string{"add", "main", "<program>"}, []string{add.Name, main.Name, program.Name})
	require.Equal(t, sumLine, add.Line)
	require.Equal(t, 2, add.Column)
	require.Equal(t, callLine, main.Line)
	require.Equal(t, 1, main.Column, "the call is in the middle of a statement: only its line is known")
	require.Nil(t, program.Source)
	require.Zero(t, program.Line)
	for _, f := range stack.StackFrames {
		require.Positive(t, f.Id)
		require.Regexp(t, `^0x[0-9a-f]{16}$`, f.InstructionPointerReference)
	}

	// A page of the stack: the total is still the whole of it.
	page := callStackTrace(t, c, 1, 1, 1)
	require.Equal(t, 3, page.TotalFrames)
	require.Len(t, page.StackFrames, 1)
	require.Equal(t, main.Id, page.StackFrames[0].Id, "the same frame has the same id in one stop")
	require.Empty(t, callStackTrace(t, c, 1, 3, 10).StackFrames, "a page past the end is empty")

	// scopes: all five of a frame of Bag3l, the IL stack and the registers as registers
	// that are expensive.
	scopes := callScopes(t, c, add.Id)
	require.Len(t, scopes, 5)
	names := make([]string, len(scopes))
	for i, s := range scopes {
		names[i] = s.Name
		require.Positive(t, s.VariablesReference)
	}
	require.Equal(t, []string{"Locals", "Captures", "Globals", "IL Stack", "Registers"}, names)
	locals, registers := scopes[0], scopes[4]
	require.Equal(t, "locals", locals.PresentationHint)
	require.False(t, locals.Expensive)
	require.Equal(t, 2, locals.NamedVariables)
	for _, s := range scopes[3:] {
		require.Equal(t, "registers", s.PresentationHint)
		require.True(t, s.Expensive)
	}

	// variables: the parameters, which say that they are; the local that is not
	// initialized yet is not there.
	vars := callVariables(t, c, locals.VariablesReference)
	require.Len(t, vars, 2)
	require.Equal(t, dap.Variable{
		Name: "a", Value: "1", Type: "Int", EvaluateName: "a",
		PresentationHint: &dap.VariablePresentationHint{Attributes: []string{dapwire.AttrParam}},
	}, vars[0])
	require.Equal(t, "b", vars[1].Name)

	// setVariable: the value of the expression replaces the value, and the response is
	// the variable. A literal is the simplest expression.
	resp := callSetVariable(t, c, locals.VariablesReference, "a", "5 * 2")
	require.Equal(t, dap.SetVariableResponseBody{Value: "10", Type: "Int"}, resp.(*dap.SetVariableResponse).Body)
	require.Equal(t, "10", variablesNamed(callVariables(t, c, locals.VariablesReference))["a"].Value)
	resp = callSetVariable(t, c, locals.VariablesReference, "b", `"x\ty\x41"`)
	require.Equal(t, `"x\tyA"`, resp.(*dap.SetVariableResponse).Body.Value)
	require.Equal(t, "str", resp.(*dap.SetVariableResponse).Body.Type)
	resp = callSetVariable(t, c, locals.VariablesReference, "b", "-2.5")
	require.Equal(t, "-2.5", resp.(*dap.SetVariableResponse).Body.Value)
	resp = callSetVariable(t, c, locals.VariablesReference, "b", "true")
	require.Equal(t, "Bool", resp.(*dap.SetVariableResponse).Body.Type)
	resp = callSetVariable(t, c, locals.VariablesReference, "b", "nil")
	require.Equal(t, "nil", resp.(*dap.SetVariableResponse).Body.Value)
	resp = callSetVariable(t, c, locals.VariablesReference, "b", "2")
	require.Equal(t, "2", resp.(*dap.SetVariableResponse).Body.Value)

	// What it cannot do is an error that the user is told of: an expression that does not
	// compile, a name that is not there, a register.
	for _, bad := range []struct {
		ref         int
		name, value string
		message     string
	}{
		{locals.VariablesReference, "a", "1 +", "compile error"},
		{locals.VariablesReference, "a", `"open`, "compile error"},
		{locals.VariablesReference, "nosuch", "1", `no such child: "nosuch" in the Locals scope`},
		{registers.VariablesReference, "ip", "1", "the variable is read-only: ip"},
	} {
		errResp := callError(t, c, &dap.SetVariableRequest{
			Request:   dapwire.RequestHeader("setVariable"),
			Arguments: dap.SetVariableArguments{VariablesReference: bad.ref, Name: bad.name, Value: bad.value},
		})
		require.True(t, errResp.Body.Error.ShowUser, "%+v", errResp)
		if bad.message != "" {
			require.Equal(t, bad.message, errResp.Message)
		}
	}
	ips := callVariables(t, c, registers.VariablesReference)
	require.Equal(t, "ip", ips[0].Name)
	require.Equal(t, []string{"readOnly"}, ips[0].PresentationHint.Attributes)

	// The caller's variables: the collections have references, with the counts that
	// paging needs, and each kind of children is of one filter.
	mainLocals := callScopes(t, c, main.Id)[0]
	mainVars := variablesNamed(callVariables(t, c, mainLocals.VariablesReference))
	require.Len(t, mainVars, 3, "n is not initialized yet")
	xs, m := mainVars["xs"], mainVars["m"]
	require.Equal(t, "list(3) [10, 20, 30]", xs.Value)
	require.Positive(t, xs.VariablesReference)
	require.Equal(t, 3, xs.IndexedVariables)
	require.Zero(t, xs.NamedVariables)
	require.Equal(t, `map(1) {k: "v"}`, m.Value)
	require.Equal(t, 1, m.NamedVariables)
	require.Equal(t, `"text"`, mainVars["s"].Value)
	require.Zero(t, mainVars["s"].VariablesReference, "a string that was not cut has no children")

	elems := callVariables(t, c, xs.VariablesReference)
	require.Equal(t, []string{"[0]", "[1]", "[2]"}, []string{elems[0].Name, elems[1].Name, elems[2].Name})
	require.Equal(t, "xs[1]", elems[1].EvaluateName)
	indexed := func(a *dap.VariablesArguments) { a.Filter, a.Start, a.Count = "indexed", 1, 1 }
	named := func(a *dap.VariablesArguments) { a.Filter = "named" }
	page1 := callVariables(t, c, xs.VariablesReference, indexed)
	require.Len(t, page1, 1)
	require.Equal(t, "20", page1[0].Value)
	require.Empty(t, callVariables(t, c, xs.VariablesReference, named), "a list has no named children")
	require.Empty(t, callVariables(t, c, m.VariablesReference, indexed), "a map has no indexed children")
	require.Len(t, callVariables(t, c, m.VariablesReference, named), 1)

	// An element of a list can be assigned too, through the reference of the list.
	resp = callSetVariable(t, c, xs.VariablesReference, "[0]", "99")
	require.Equal(t, "99", resp.(*dap.SetVariableResponse).Body.Value)
	require.Equal(t, "99", callVariables(t, c, xs.VariablesReference)[0].Value)

	// The program goes on: it stops again at the print. The references of the first
	// stop are stale, and a reference that was never given out is invalid.
	callContinue(t, c)
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	daptest.ExpectEvent[*dap.StoppedEvent](c)
	stale := callError(t, c, &dap.VariablesRequest{
		Request:   dapwire.RequestHeader("variables"),
		Arguments: dap.VariablesArguments{VariablesReference: locals.VariablesReference},
	})
	require.Equal(t, "stale reference", stale.Message)
	require.False(t, stale.Body.Error.ShowUser)
	stale = callError(t, c, &dap.ScopesRequest{
		Request:   dapwire.RequestHeader("scopes"),
		Arguments: dap.ScopesArguments{FrameId: add.Id},
	})
	require.Equal(t, "stale reference", stale.Message)
	invalid := callError(t, c, &dap.ScopesRequest{
		Request:   dapwire.RequestHeader("scopes"),
		Arguments: dap.ScopesArguments{FrameId: 99999},
	})
	require.Equal(t, "invalid reference", invalid.Message)

	// The value that was assigned was seen by the program: 10 + 2.
	top := callStackTrace(t, c, 1, 0, 1).StackFrames[0]
	require.Equal(t, "main", top.Name)
	require.Equal(t, printLine, top.Line)
	callContinue(t, c)
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	daptest.ExpectEvent[*dap.ThreadEvent](c)
	daptest.ExpectEvent[*dap.ExitedEvent](c)
	daptest.ExpectEvent[*dap.TerminatedEvent](c)
	require.Equal(t, "12\n", eh.s.Output())

	// With the program ended nothing can be looked into.
	gone := callError(t, c, &dap.StackTraceRequest{
		Request:   dapwire.RequestHeader("stackTrace"),
		Arguments: dap.StackTraceArguments{ThreadId: 1},
	})
	require.Equal(t, "notStopped", gone.Message)
}
