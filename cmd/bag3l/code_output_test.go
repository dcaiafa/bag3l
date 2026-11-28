package main_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// A client that asked for the output is sent what the program writes on its stdout
// and its stderr, and the report of the error that ends it, as output events, and
// the process writes all of it where it always did. The text of -c is not a file
// the client can read: it is a source that the debuggee gives it, with a
// sourceReference, without being asked.
func TestDebugForwardsOutput(t *testing.T) {
	t.Parallel()

	const program = `print("héllo"); log("warn"); throw "boom"`
	p := start(t, "--debug-listen=0", "-c", program)
	addr, token := p.startup(t)
	c := dial(t, addr)
	c.Connect(dapwire.AttachArguments{Token: token, ForwardOutput: true})

	loaded := daptest.CallAs[*dap.LoadedSourcesResponse](c, &dap.LoadedSourcesRequest{
		Request: dapwire.RequestHeader("loadedSources"),
	})
	require.Len(t, loaded.Body.Sources, 1)
	inline := loaded.Body.Sources[0]
	require.Equal(t, "<inline>", inline.Path)
	require.Positive(t, inline.SourceReference)
	text := daptest.CallAs[*dap.SourceResponse](c, &dap.SourceRequest{
		Request:   dapwire.RequestHeader("source"),
		Arguments: dap.SourceArguments{Source: &inline},
	})
	require.Equal(t, program, text.Body.Content)

	c.ConfigurationDone()
	output := make(map[string][]string) // The text of the output events, by category.
	exitCode := -1
	for ended := false; !ended; {
		switch ev := c.Next().(type) {
		case *dap.OutputEvent:
			output[ev.Body.Category] = append(output[ev.Body.Category], ev.Body.Output)
		case *dap.ThreadEvent:
		case *dap.ExitedEvent:
			exitCode = ev.Body.ExitCode
		case *dap.TerminatedEvent:
			ended = true
		default:
			t.Fatalf("unexpected message while waiting for the end of the program: %+v", ev)
		}
	}
	require.Equal(t, 1, exitCode)
	require.Equal(t, []string{"héllo\n"}, output["stdout"])
	require.Len(t, output["stderr"], 2, "the log, and the error that ended the program")
	report := output["stderr"][1]
	require.Equal(t, "warn\n", output["stderr"][0])
	require.True(t, strings.HasPrefix(report, "boom\n"), "%q", report)
	// The debugger's own notice of the error, which a client that does not have
	// the output forwarded gets too.
	require.Len(t, output["console"], 1, "%v", output["console"])
	require.Contains(t, output["console"][0], "boom")
	require.Len(t, output, 3, "no other category: %v", output)

	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
	require.Equal(t, 1, p.wait(t))
	require.Equal(t, "héllo\n", p.stdout.String())
	require.Contains(t, p.stderr.String(), "warn\n"+report)
}
