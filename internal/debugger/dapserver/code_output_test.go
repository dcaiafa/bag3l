package dapserver_test

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// startForwarding runs src under an engine, behind a server with an output
// forwarder around the writers of the VM, put there before the VM runs, as the
// command does it. The program waits at the start gate unless nowait. It returns
// what the program wrote to its stderr, which the engine's session does not keep.
func startForwarding(t *testing.T, src string, nowait bool, opts ...dbgtest.Option) (*engineHarness, *syncBuffer) {
	t.Helper()
	stderr := &syncBuffer{}
	return startForwardingTo(t, src, stderr, nowait, opts...), stderr
}

// startForwardingTo is startForwarding with stderr as the stderr of the program.
func startForwardingTo(
	t *testing.T,
	src string,
	stderr io.Writer,
	nowait bool,
	opts ...dbgtest.Option,
) *engineHarness {
	t.Helper()
	sink := dapserver.NewEventSink()
	handler, waitFirst := sinkHandler(sink)
	opts = append([]dbgtest.Option{dbgtest.WithEventHandler(handler), dbgtest.NoRun()}, opts...)
	if !nowait {
		opts = append(opts, dbgtest.WaitForStart())
	}
	s := dbgtest.New(t, src, opts...)
	eh := &engineHarness{harness: startServer(t, withEngine(s.Engine()), withSink(sink)), s: s}

	m := s.VM()
	libio.SetStderr(m, stderr)
	fwd := dapserver.NewOutputForwarder(eh.srv)
	libio.SetStdout(m, fwd.WrapStdout(libio.Stdout(m)))
	libio.SetStderr(m, fwd.WrapStderr(libio.Stderr(m)))
	s.Run()
	waitFirst()
	return eh
}

var ownWriterType = vm.NewType("own")

func init() {
	ownWriterType.SetTraits(vm.Traits{
		Call: func(m *vm.VM, v vm.Value, args []vm.Value, _ int) ([]vm.Value, error) {
			return vm.CallWriter(m, v.(*ownWriter), args)
		},
	})
}

// ownWriter is a writer of a type of its own, whose call takes no other value
// than an ownWriter.
type ownWriter struct {
	written syncBuffer
}

func (w *ownWriter) String() string              { return "<own>" }
func (w *ownWriter) Type() *vm.Type              { return ownWriterType }
func (w *ownWriter) Write(p []byte) (int, error) { return w.written.Write(p) }

// What the program writes on its stdout and its stderr goes to the client that
// asked for it as output events, in order, and still to where it went.
func TestCodeOutputIsForwardedAndStillWritten(t *testing.T) {
	eh, stderr := startForwarding(t, `
import "io"

func main() {
	print("héllo")
	log("careful")
	io.err()("called\n")
	print("end")
}
`, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken, ForwardOutput: true})
	c.ConfigurationDone()

	type written struct{ category, text string }
	var got []written
	for range 4 {
		ev := daptest.ExpectEvent[*dap.OutputEvent](c)
		got = append(got, written{ev.Body.Category, ev.Body.Output})
	}
	require.Equal(t, []written{{"stdout", "héllo\n"}, {"stderr", "careful\n"}, {"stderr", "called\n"}, {"stdout", "end\n"}}, got)

	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "héllo\nend\n", eh.s.Output())
	require.Equal(t, "careful\ncalled\n", stderr.String())
}

// The writer that wraps a stderr of a type of its own does not have that type, so
// a call of it does not run the call of the type with a value that is not of it.
// What the call writes is forwarded.
func TestCodeCallOfAWrappedWriterOfItsOwnTypeIsForwarded(t *testing.T) {
	stderr := &ownWriter{}
	eh := startForwardingTo(t, `
import "io"

func main() {
	io.err()("called\n")
}
`, stderr, false)
	c := eh.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken, ForwardOutput: true})
	c.ConfigurationDone()

	ev := daptest.ExpectEvent[*dap.OutputEvent](c)
	require.Equal(t, "stderr", ev.Body.Category)
	require.Equal(t, "called\n", ev.Body.Output)

	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "called\n", stderr.written.String())
}

// A character that a writer writes in two pieces is sent whole, and the real
// destination gets every byte as it was written. The stderr writer is the writer it
// wraps for what a process that is handed it does: it still gets the file.
func TestCodeForwardedOutputKeepsCharactersWhole(t *testing.T) {
	h := startServer(t)
	fwd := dapserver.NewOutputForwarder(h.srv)
	real := &syncBuffer{}
	stdout := fwd.WrapStdout(real)
	c := h.dial()
	c.Connect(dapwire.AttachArguments{Token: testToken, ForwardOutput: true})
	c.ConfigurationDone()

	pieces := []string{"caf\xc3", "\xa9 \xf0\x9f", "\x98\x80\n"}
	for _, piece := range pieces {
		_, err := io.WriteString(stdout, piece)
		require.NoError(t, err)
	}
	var got []string
	for range pieces {
		got = append(got, daptest.ExpectEvent[*dap.OutputEvent](c).Body.Output)
	}
	require.Equal(t, []string{"caf", "é ", "😀\n"}, got)
	require.Equal(t, "caf\xc3\xa9 \xf0\x9f\x98\x80\n", real.String())

	native, ok := fwd.WrapStderr(libio.DefaultErr).(interface{ GetNativeWriter() io.Writer })
	require.True(t, ok)
	require.Same(t, os.Stderr, native.GetNativeWriter())
}

// Output that is written while no client is attached, or while one is that did not
// ask for it, is sent to no one and is not lost: it is written where it went. A
// client that asks later is sent what the program writes from then on, and not what
// it wrote before.
func TestCodeOutputIsForwardedOnlyToAClientThatAskedForIt(t *testing.T) {
	gate := make(chan struct{})
	arrived := make(chan struct{}, 2)
	wait := func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		m.Block(func(ctx context.Context) {
			arrived <- struct{}{}
			select {
			case <-gate:
			case <-ctx.Done():
			}
		})
		return nil, nil
	}
	eh, _ := startForwarding(t, `
import "dbg"

func main() {
	print("one")
	dbg.wait()
	print("two")
	dbg.wait()
	print("three")
}
`, true, dbgtest.WithNative("wait", wait))
	<-arrived // "one" is written, and nobody is attached.

	a := eh.dial()
	a.Connect(dapwire.AttachArguments{Token: testToken})
	a.ConfigurationDone()
	gate <- struct{}{}
	<-arrived // "two" is written, and a client that did not ask is attached.

	// Whatever was sent to the client is queued before this is: it is the next event.
	eh.srv.SendEvent(&dap.OutputEvent{
		Event: dapwire.EventHeader("output"),
		Body:  dap.OutputEventBody{Category: "console", Output: "marker"},
	})
	require.Equal(t, "marker", daptest.ExpectEvent[*dap.OutputEvent](a).Body.Output)
	require.IsType(t, &dap.DisconnectResponse{}, a.Disconnect(false))

	b := eh.dial()
	b.Connect(dapwire.AttachArguments{Token: testToken, ForwardOutput: true})
	b.ConfigurationDone()
	gate <- struct{}{}
	third := daptest.ExpectEvent[*dap.OutputEvent](b)
	require.Equal(t, "stdout", third.Body.Category)
	require.Equal(t, "three\n", third.Body.Output)

	require.NoError(t, eh.s.WaitExit())
	require.Equal(t, "one\ntwo\nthree\n", eh.s.Output())
}
