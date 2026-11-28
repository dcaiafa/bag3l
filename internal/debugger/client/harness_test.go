package client_test

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

const testToken = "0123456789abcdef0123456789abcdef"

// program is what the tests debug.
const program = `
func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	var base = 10
	var n = add(base, 2)
	print(n)
}
`

// waitTimeout is how long a test waits for what it expects: a safety net that turns
// a hang into a failure that says what was awaited. Inside a testing/synctest bubble
// it is fake time.
const waitTimeout = 30 * time.Second

// debuggee is a real engine running program, with a real server in front of it
// that waits for a client, as a debuggee does by default. It listens on an address,
// or, if it was not given one, on an in-memory listener, which is what lets a
// test run in a testing/synctest bubble.
type debuggee struct {
	t    *testing.T
	sess *dbgtest.Session
	srv  *dapserver.Server
	ln   *daptest.Listener // Nil if the server listens on an address.
}

type debuggeeConfig struct {
	addr     string
	handlers func(*dapserver.Server)
	files    map[string]string
}

type debuggeeOption func(*debuggeeConfig)

// withFiles makes the debuggee run the program in files, which maps paths to sources
// (dbgtest.MainFile is the main one), and not program.
func withFiles(files map[string]string) debuggeeOption {
	return func(c *debuggeeConfig) { c.files = files }
}

// listenOn makes the server listen on addr (as --debug-listen takes it).
func listenOn(addr string) debuggeeOption {
	return func(c *debuggeeConfig) { c.addr = addr }
}

// withHandlers lets the test register handlers of its own on the server, before it
// starts.
func withHandlers(f func(*dapserver.Server)) debuggeeOption {
	return func(c *debuggeeConfig) { c.handlers = f }
}

// startDebuggee runs program under an engine that waits at the start gate, and puts
// a server in front of it, with the code and execution requests registered, as the
// command does. Everything is closed when the test ends, and the test fails if it
// leaves a goroutine of the DAP stack behind or if the server logs an internal
// error. It works in a testing/synctest bubble, if it is called in it.
func startDebuggee(t *testing.T, opts ...debuggeeOption) *debuggee {
	t.Helper()
	var cfg debuggeeConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	daptest.CheckLeaks(t) // First: its check runs last, after everything is closed.

	files := cfg.files
	if files == nil {
		files = map[string]string{dbgtest.MainFile: program}
	}

	sink := dapserver.NewEventSink()
	first := make(chan struct{})
	var once sync.Once
	sess := dbgtest.NewFiles(t, files,
		dbgtest.WaitForStart(), dbgtest.NoRun(), dbgtest.RetainSources(),
		dbgtest.WithEventHandler(func(ev debugger.Event) {
			sink.Handle(ev)
			once.Do(func() { close(first) })
		}))

	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(testToken+"\n"), 0o600))

	d := &debuggee{t: t, sess: sess}
	scfg := dapserver.Config{
		Engine:    sess.Engine(),
		Events:    sink,
		TokenFile: tokenFile,
		Program:   dapserver.ProgramInfo{Path: dbgtest.MainFile},
		Logf: func(format string, args ...any) {
			t.Errorf("the server logged an internal error: "+format, args...)
		},
	}
	if cfg.addr != "" {
		scfg.Addr = cfg.addr
	} else {
		d.ln = daptest.NewListener()
		scfg.Listener = d.ln
	}
	srv, err := dapserver.New(scfg)
	require.NoError(t, err)
	d.srv = srv
	t.Cleanup(func() {
		err := srv.Close()
		if err != nil {
			t.Errorf("closing the server: %v", err)
		}
	})

	require.NoError(t, dapserver.RegisterCode(srv, sess.Engine()))
	require.NoError(t, dapserver.RegisterExecution(srv, sess.Engine()))
	if cfg.handlers != nil {
		cfg.handlers(srv)
	}
	sess.Run()
	<-first // The start of the main coroutine, so that no test races with it.
	require.NoError(t, srv.Start())
	return d
}

// config returns the configuration that connects to the debuggee, with the right
// token.
func (d *debuggee) config() client.Config {
	cfg := client.Config{Token: testToken}
	if d.ln != nil {
		cfg.Dial = func(context.Context) (net.Conn, error) { return d.ln.Dial(), nil }
		return cfg
	}
	addr := d.srv.Addr()
	cfg.Addr = addr.String()
	if addr.Network() == "unix" {
		cfg.Addr = "unix:" + cfg.Addr
	}
	return cfg
}

// connect connects to the debuggee, after tweak has changed the configuration, and
// closes the connection when the test ends.
func (d *debuggee) connect(ctx context.Context, tweak ...func(*client.Config)) *client.Conn {
	d.t.Helper()
	cfg := d.config()
	for _, f := range tweak {
		f(&cfg)
	}
	c, err := client.Connect(ctx, cfg)
	require.NoError(d.t, err)
	d.t.Cleanup(func() { _ = c.Close() })
	return c
}

// nextEvent returns the next event of the connection, which must be a T.
func nextEvent[T dap.EventMessage](t testing.TB, c *client.Conn) T {
	t.Helper()
	var want T
	select {
	case ev, ok := <-c.Events():
		require.True(t, ok, "the events ended, and %T was expected", want)
		got, isT := ev.(T)
		require.True(t, isT, "expected %T, got %T: %+v", want, ev, ev)
		return got
	case <-time.After(waitTimeout):
		t.Fatalf("no event within %v, and %T was expected", waitTimeout, want)
	}
	return want
}

// awaitEvent returns the next event of type T that the connection delivers, and
// leaves out the ones that come before it.
func awaitEvent[T dap.EventMessage](t testing.TB, c *client.Conn) T {
	t.Helper()
	var want T
	timeout := time.After(waitTimeout)
	for {
		select {
		case ev, ok := <-c.Events():
			require.True(t, ok, "the events ended, and %T was expected", want)
			got, isT := ev.(T)
			if isT {
				return got
			}
		case <-timeout:
			t.Fatalf("no %T within %v", want, waitTimeout)
		}
	}
}

// lineOf returns the line (from 1) of the first line of src that has needle.
func lineOf(t testing.TB, src, needle string) int {
	t.Helper()
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, needle) {
			return i + 1
		}
	}
	t.Fatalf("no line of the program has %q", needle)
	return 0
}

// receive returns what the channel delivers, and fails the test if it delivers
// nothing within waitTimeout.
func receive[T any](t testing.TB, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(waitTimeout):
		t.Fatalf("nothing within %v", waitTimeout)
	}
	var zero T
	return zero
}

// drainEvents returns the events of the connection until the channel is closed, and
// fails the test if it is not within waitTimeout.
func drainEvents(t testing.TB, c *client.Conn) []dap.EventMessage {
	t.Helper()
	var events []dap.EventMessage
	timeout := time.After(waitTimeout)
	for {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-timeout:
			t.Fatalf("the events were not closed within %v", waitTimeout)
		}
	}
}
