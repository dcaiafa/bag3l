package dapserver_test

import (
	"strconv"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// A suspended generator is a variable with children, which variables lists, and its local
// is assigned with setVariable, whose expression is evaluated in the scope of the
// generator (the main below has an n of its own): the generator yields what the new value
// makes. Nothing in the server knows of generators (spec 12.2).
func TestInspectAGenerator(t *testing.T) {
	src := `
func gen() {
	var n = 1
	while n < 1000 {
		yield n
		n = n * 2
	}
}

func main() {
	var n = 1000
	var g = gen()
	var first, ok = next(g)
	var second, ok2 = next(g)
	print("first", first, "second", second)
}
`
	eh := startExec(t, src)
	c := eh.connect()
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: lineOf(t, src, "var second")})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.StoppedEvent](c)

	main := callStackTrace(t, c, 1, 0, 1).StackFrames[0]
	locals := callScopes(t, c, main.Id)[0]
	g := variablesNamed(callVariables(t, c, locals.VariablesReference))["g"]
	suspended := "suspended at main.b3:" + strconv.Itoa(lineOf(t, src, "yield n"))
	require.Equal(t, "iterator ("+suspended+")", g.Value)
	require.Equal(t, "iterator", g.Type)
	require.Positive(t, g.VariablesReference)
	require.Equal(t, 4, g.NamedVariables)

	kids := callVariables(t, c, g.VariablesReference)
	require.Len(t, kids, 4)
	byName := variablesNamed(kids)
	require.Equal(t, suspended, byName["state"].Value)
	require.Equal(t, "func gen (main.b3:"+strconv.Itoa(lineOf(t, src, "func gen"))+")", byName["function"].Value)
	require.Equal(t, "1", byName["n"].Value)
	require.Equal(t, "0", byName["defers"].Value)
	for _, name := range []string{"state", "function", "defers"} {
		require.Equal(t, []string{"readOnly"}, byName[name].PresentationHint.Attributes, name)
	}
	require.Nil(t, byName["n"].PresentationHint, "a local of the generator can be set")

	resp := callSetVariable(t, c, g.VariablesReference, "n", "n + 9")
	require.Equal(t, "10", resp.(*dap.SetVariableResponse).Body.Value)
	require.Equal(t, "10", variablesNamed(callVariables(t, c, g.VariablesReference))["n"].Value)
	refused := callError(t, c, &dap.SetVariableRequest{
		Request:   dapwire.RequestHeader("setVariable"),
		Arguments: dap.SetVariableArguments{VariablesReference: g.VariablesReference, Name: "state", Value: "1"},
	})
	require.Equal(t, "the variable is read-only: state", refused.Message)

	callContinue(t, c)
	daptest.ExpectEvent[*dap.ContinuedEvent](c)
	daptest.ExpectEvent[*dap.ThreadEvent](c)
	daptest.ExpectEvent[*dap.ExitedEvent](c)
	daptest.ExpectEvent[*dap.TerminatedEvent](c)
	require.Equal(t, "first 1 second 20\n", eh.s.Output())
}
