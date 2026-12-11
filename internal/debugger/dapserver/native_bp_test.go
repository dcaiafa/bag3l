package dapserver_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// A function breakpoint on a native function (specs/debugger.md, section 9.2), over DAP:
// it is verified and has no place to point at, neither a source nor an instruction; the
// program stops in the call, with the reason of a function breakpoint; the native
// function is the top frame, shown as subtle and with no source; and its one scope is
// the Arguments, which are arg0 to argN.
func TestNativeFunctionBreakpointOverDAP(t *testing.T) {
	src := `
func main() {
	var parts = str.split("a,b", ",")
	print(len(parts))
}
`
	eh := startExec(t, src)
	c := eh.connect()

	bps := callSetFunctionBreakpoints(t, c, "str.split").Body.Breakpoints
	require.Len(t, bps, 1)
	require.True(t, bps[0].Verified, bps[0].Message)
	require.Positive(t, bps[0].Id)
	require.Nil(t, bps[0].Source)
	require.Zero(t, bps[0].Line)
	require.Empty(t, bps[0].InstructionReference, "there is no instruction")

	c.ConfigurationDone()
	stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
	require.Equal(t, "function breakpoint", stopped.Body.Reason)
	require.Equal(t, 1, stopped.Body.ThreadId)
	require.Equal(t, []int{bps[0].Id}, stopped.Body.HitBreakpointIds)

	frames := callStackTrace(t, c, 1, 0, 0).StackFrames
	require.Len(t, frames, 3)
	require.Equal(t, "str.split", frames[0].Name)
	require.Equal(t, "subtle", frames[0].PresentationHint)
	require.Nil(t, frames[0].Source)
	require.Empty(t, frames[0].InstructionPointerReference)
	require.Equal(t, "main", frames[1].Name)
	require.Equal(t, lineOf(t, src, `str.split("a,b", ",")`), frames[1].Line)

	scopes := callScopes(t, c, frames[0].Id)
	require.Len(t, scopes, 1)
	require.Equal(t, "Arguments", scopes[0].Name)
	require.Equal(t, "arguments", scopes[0].PresentationHint)
	vars := callVariables(t, c, scopes[0].VariablesReference)
	require.Len(t, vars, 2)
	require.Equal(t, "arg0", vars[0].Name)
	require.Equal(t, `"a,b"`, vars[0].Value)
	require.Equal(t, "arg1", vars[1].Name)
	require.Equal(t, `","`, vars[1].Value)
}
