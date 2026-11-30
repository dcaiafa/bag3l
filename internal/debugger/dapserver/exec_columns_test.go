package dapserver_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// A line that has a character that is not ASCII before a statement puts the statement
// at a column of the client that is not its column in bytes. The columns of a client
// are UTF-16 code units: é is two bytes and one unit, and the emoji is four bytes and two
// units. A breakpoint asked for at the client's column is bound to the statement that
// starts there, the response gives the column back as the client counted it, and so does
// the stack trace of the stop. It holds for a client that counts from 1 and for one that
// counts from 0.
func TestColumnsAreUTF16CodeUnits(t *testing.T) {
	// Line 2 has three statements, at the bytes 2, 25 and 36 of the line, which are the
	// units 2, 22 and 33 for a client that counts from 1: the second is after the
	// string, which is 8 bytes and 7 units longer in bytes than the same text in ASCII.
	src := "func main() {\n\tvar s = \"héllo \U0001F600\"; var y = 2; print(s, y)\n}\n"
	const (
		byteColY = 25
		unitColY = 22 // From 1.
		unitColP = 33
	)

	for _, base := range []int{1, 0} {
		t.Run(fmt.Sprintf("from %d", base), func(t *testing.T) {
			eh := startExec(t, src)
			c := eh.dial()
			if base == 1 {
				c.Initialize()
			} else {
				// A client that counts from 0 says so when it initializes, which the helper
				// of the client, that counts from 1, does not.
				daptest.CallAs[*dap.InitializeResponse](c, &dap.InitializeRequest{
					Request: dapwire.RequestHeader("initialize"),
					Arguments: dap.InitializeRequestArguments{
						AdapterID: "bag3l", LinesStartAt1: false, ColumnsStartAt1: false, PathFormat: "path",
					},
				})
			}
			c.Attach(dapwire.AttachArguments{Token: testToken})
			line := 2 - (1 - base)
			colY := unitColY - (1 - base)
			colP := unitColP - (1 - base)

			// The second is asked for a column inside the statement before it, where no
			// statement starts, so that it moves on to the one after: which one that is
			// depends on counting the columns in the right unit.
			bps := callSetBreakpoints(t, c, "main.b3",
				dap.SourceBreakpoint{Line: line, Column: colY},
				dap.SourceBreakpoint{Line: line, Column: colY + 1},
			).Body.Breakpoints
			require.Len(t, bps, 2)
			for i, want := range []int{colY, colP} {
				require.True(t, bps[i].Verified, "%+v", bps[i])
				require.Equal(t, line, bps[i].Line)
				require.Equal(t, want, bps[i].Column, "the response is in the client's units")
			}

			// The engine has the bytes of the position table.
			engine := eh.s.Engine().Breakpoints()
			require.Len(t, engine, 2)
			require.Equal(t, 2, engine[0].Line)
			require.Equal(t, byteColY, engine[0].Col)
			require.Equal(t, 36, engine[1].Col)

			c.ConfigurationDone()
			stopped := daptest.ExpectEvent[*dap.StoppedEvent](c)
			require.Equal(t, "breakpoint", stopped.Body.Reason)
			require.Equal(t, []int{bps[0].Id}, stopped.Body.HitBreakpointIds)
			top := callStackTrace(t, c, 1, 0, 1).StackFrames[0]
			require.Equal(t, line, top.Line)
			require.Equal(t, colY, top.Column, "the stack frame is in the client's units")

			callContinue(t, c)
			daptest.ExpectEvent[*dap.ContinuedEvent](c)
			stopped = daptest.ExpectEvent[*dap.StoppedEvent](c)
			require.Equal(t, []int{bps[1].Id}, stopped.Body.HitBreakpointIds)
			top = callStackTrace(t, c, 1, 0, 1).StackFrames[0]
			require.Equal(t, line, top.Line)
			require.Equal(t, colP, top.Column)
		})
	}
}
