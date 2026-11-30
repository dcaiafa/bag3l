package cmds_test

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
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// The tests run a real engine behind a real server, as those of the client do, and
// drive the executor through its public API only, with the commands as a user writes
// them.

const testToken = "0123456789abcdef0123456789abcdef"

// waitTimeout is how long a test waits for what it expects: a safety net that turns a
// hang into a failure that says what was awaited.
const waitTimeout = 30 * time.Second

// program is what most tests debug. main starts a coroutine that blocks, so that the
// program has two, has a line of two statements, and calls twice, which calls add: a
// stack of the frames add, twice and main, and a call that returns a value.
const program = `import "co"
import "dbg"

func add(a, b) {
	var sum = a + b
	return sum
}

func twice(x) {
	var y = add(x, x)
	return y
}

func worker() {
	dbg.block()
}

func main() {
	var base = 10
	co.start(worker)
	var p = 1; var q = 2
	var n = twice(base)
	print(n, p, q)
}
`

// blocking is a program that runs, blocked in a native function, until the test lets it
// go: what a test pauses, or cancels the wait for.
const blocking = `import "dbg"

func main() {
	dbg.block()
	print("done")
}
`

// debuggee is a real engine running a program, with a real server in front of it that
// waits for a client, as a debuggee does by default, over an in-memory listener.
type debuggee struct {
	t    *testing.T
	sess *dbgtest.Session
	srv  *dapserver.Server
	ln   *daptest.Listener
}

// startDebuggee runs src under an engine that waits at the start gate, and puts a
// server in front of it, with the code and execution requests registered, as the
// command does. Everything is closed when the test ends.
func startDebuggee(t *testing.T, src string) *debuggee {
	t.Helper()
	return startDebuggeeFiles(t, map[string]string{dbgtest.MainFile: src})
}

// startDebuggeeFiles is startDebuggee for a program of several files, which maps paths
// to sources, with dbgtest.MainFile as the program.
func startDebuggeeFiles(t *testing.T, files map[string]string) *debuggee {
	t.Helper()
	daptest.CheckLeaks(t) // First: its check runs last, after everything is closed.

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

	d := &debuggee{t: t, sess: sess, ln: daptest.NewListener()}
	srv, err := dapserver.New(dapserver.Config{
		Engine:    sess.Engine(),
		Events:    sink,
		TokenFile: tokenFile,
		Program:   dapserver.ProgramInfo{Path: dbgtest.MainFile},
		Listener:  d.ln,
		Logf: func(format string, args ...any) {
			t.Errorf("the server logged an internal error: "+format, args...)
		},
	})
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
	sess.Run()
	<-first // The start of the main coroutine, so that no test races with it.
	require.NoError(t, srv.Start())
	return d
}

// connect attaches a new connection to the debuggee.
func (d *debuggee) connect(ctx context.Context, stopOnEntry bool) *client.Conn {
	d.t.Helper()
	conn, err := client.Connect(ctx, client.Config{
		Token:       testToken,
		StopOnEntry: stopOnEntry,
		Dial:        func(context.Context) (net.Conn, error) { return d.ln.Dial(), nil },
	})
	require.NoError(d.t, err)
	d.t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// session attaches a session, which is closed when the test ends. The program has not
// been started.
func (d *debuggee) session(ctx context.Context, stopOnEntry bool) *client.Session {
	d.t.Helper()
	s, err := client.NewSession(ctx, client.SessionConfig{Conn: d.connect(ctx, stopOnEntry)})
	require.NoError(d.t, err)
	d.t.Cleanup(func() { _ = s.Close() })
	return s
}

// executor makes an executor for a session on the debuggee that has not started the
// program, and stops at its entry.
func (d *debuggee) executor(ctx context.Context, launch cmds.Launch) (*cmds.Executor, *client.Session) {
	d.t.Helper()
	s := d.session(ctx, true)
	ex, err := cmds.New(cmds.Config{Session: s, Launch: launch})
	require.NoError(d.t, err)
	return ex, s
}

// stoppedAtEntry returns an executor for a program that has started and stopped at its
// entry, at the first statement of main.
func (d *debuggee) stoppedAtEntry(ctx context.Context) (*cmds.Executor, *client.Session) {
	d.t.Helper()
	return d.stoppedAtEntryWith(ctx, nil)
}

// stoppedAtEntryWith is stoppedAtEntry for an executor that has a Launch.
func (d *debuggee) stoppedAtEntryWith(ctx context.Context, launch cmds.Launch) (*cmds.Executor, *client.Session) {
	d.t.Helper()
	ex, s := d.executor(ctx, launch)
	sub := s.Subscribe()
	defer sub.Unsubscribe()
	require.NoError(d.t, s.Start(ctx))
	for {
		select {
		case n := <-sub.C():
			_, ok := n.(client.Stopped)
			if ok {
				return ex, s
			}
		case <-time.After(waitTimeout):
			d.t.Fatal("the program did not stop at its entry")
		}
	}
}

// running returns an executor for a program that runs, which is the one that blocks.
func (d *debuggee) running(ctx context.Context) (*cmds.Executor, *client.Session) {
	d.t.Helper()
	s := d.session(ctx, false)
	ex, err := cmds.New(cmds.Config{Session: s})
	require.NoError(d.t, err)
	require.NoError(d.t, s.Start(ctx))
	d.sess.WaitBlocked(1)
	require.Equal(d.t, client.StateRunning, s.State().Kind)
	return ex, s
}

// parse parses a command line.
func parse(t *testing.T, line string) *cmdlang.Command {
	t.Helper()
	cmd, err := cmdlang.ParseLine(line)
	require.NoError(t, err, line)
	require.NotNil(t, cmd, line)
	return cmd
}

// run executes a command and requires it to succeed with a result of type T.
func run[T cmds.Result](t *testing.T, ex *cmds.Executor, line string) T {
	t.Helper()
	res, err := ex.Execute(t.Context(), parse(t, line))
	require.NoError(t, err, line)
	got, ok := res.(T)
	var want T
	require.True(t, ok, "%q answered %T, not %T: %+v", line, res, want, res)
	return got
}

// fail executes a command and requires it to fail, with an *cmds.Error, which it
// returns.
func fail(t *testing.T, ex *cmds.Executor, line string) *cmds.Error {
	t.Helper()
	res, err := ex.Execute(t.Context(), parse(t, line))
	require.Error(t, err, "%q answered %+v", line, res)
	require.Nil(t, res, line)
	var failure *cmds.Error
	require.ErrorAs(t, err, &failure, line)
	return failure
}

// lineOf returns the line (from 1) of the first line of src that has needle.
func lineOf(t *testing.T, src, needle string) int {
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
func receive[T any](t *testing.T, ch <-chan T) T {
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
