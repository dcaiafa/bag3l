package client_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// errorsProgram throws an error that a try block catches, and then divides by zero.
const errorsProgram = `func main() {
	try {
		throw "boom"
	} catch e {
		print("caught")
	}
	var zero = 0
	print(1 / zero)
}
`

// The error filters are the session's, as the breakpoint list is: the defaults of the
// built-in client are sent when the program starts, a stop at an error says which error it
// is and which filter stopped it, a change that is made while there is no connection is
// kept, and a Reattach sends the set to the debuggee that it attaches to, so that a restart
// keeps what the user set.
func TestErrorFiltersSurviveReattach(t *testing.T) {
	ctx := t.Context()
	files := withFiles(map[string]string{dbgtest.MainFile: errorsProgram})
	first, second := startDebuggee(t, files), startDebuggee(t, files)
	s, sub := first.session(ctx)

	// The defaults, which the debuggee does not have until the program starts.
	require.Equal(t, []client.ErrorFilter{client.FilterRuntime, client.FilterUncaught}, s.ErrorFilters())
	require.Empty(t, first.sess.Engine().ErrorFilters())
	require.NoError(t, s.Start(ctx))
	require.Equal(t,
		[]debugger.ErrorFilter{debugger.FilterRuntime, debugger.FilterUncaught},
		first.sess.Engine().ErrorFilters())

	// The throw that is caught is no stop: the throw filter is off. The division by zero
	// is, and the stop says which error it is, from the debuggee's exceptionInfo.
	stopped := awaitNote[client.Stopped](t, sub)
	require.NoError(t, stopped.Err)
	require.Equal(t, "exception", stopped.Stop.Reason)
	require.Equal(t, "runtime error", stopped.Stop.Description)
	require.Equal(t, "divide by zero", stopped.Stop.Text)
	want := &client.ExceptionInfo{Filter: client.FilterRuntime, Message: "divide by zero"}
	require.Equal(t, want, stopped.Stop.Exception)
	require.Equal(t, want, s.State().Stop.Exception)
	require.Equal(t, "main", s.Stack().Frames[0].Name, "the stack is the raise site's")

	// A change is sent at once, whatever the state of the program, and is told.
	require.NoError(t, s.SetErrorFilters(ctx, client.FilterThrow, client.FilterRuntime, client.FilterThrow))
	awaitNote[client.ErrorFiltersChanged](t, sub)
	require.Equal(t, []client.ErrorFilter{client.FilterRuntime, client.FilterThrow}, s.ErrorFilters(), "once, in order")
	require.Equal(t,
		[]debugger.ErrorFilter{debugger.FilterRuntime, debugger.FilterThrow},
		first.sess.Engine().ErrorFilters())
	require.ErrorIs(t, s.SetErrorFilters(ctx, "nosuch"), client.ErrNoSuchErrorFilter)
	require.Equal(t, []client.ErrorFilter{client.FilterRuntime, client.FilterThrow}, s.ErrorFilters(), "nothing changed")

	// While there is no connection the set is kept, and nobody is told.
	require.NoError(t, s.Conn().Close())
	require.NoError(t, s.SetErrorFilters(ctx, client.FilterThrow))
	require.Equal(t, []client.ErrorFilter{client.FilterThrow}, s.ErrorFilters())
	require.Len(t, first.sess.Engine().ErrorFilters(), 2, "the debuggee could not be told")

	// The next debuggee has them before the program starts, and the program stops at the
	// throw that the first run passed: caught, and for the throw filter.
	require.NoError(t, s.Reattach(ctx, second.connect(ctx)))
	require.Equal(t, []debugger.ErrorFilter{debugger.FilterThrow}, second.sess.Engine().ErrorFilters())
	require.Equal(t, client.StateNotStarted, s.State().Kind)
	require.NoError(t, s.Start(ctx))
	stopped = awaitNote[client.Stopped](t, sub)
	require.NoError(t, stopped.Err)
	require.Equal(t, "exception", stopped.Stop.Reason)
	require.Equal(t, "caught error", stopped.Stop.Description)
	require.Equal(t, &client.ExceptionInfo{
		Filter: client.FilterThrow, Message: "boom", Catchable: true, WillBeCaught: true,
	}, stopped.Stop.Exception)
}
