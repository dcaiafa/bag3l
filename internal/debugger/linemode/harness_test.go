package linemode_test

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// The tests run a real engine behind a real server, as those of the client and of the
// executor do, and drive the front end through its public API only: what is typed is
// written to its input, and what it writes is what the test reads.

const testToken = "0123456789abcdef0123456789abcdef"

// waitTimeout is how long a test waits for what it expects: a safety net that turns a
// hang into a failure that says what was awaited.
const waitTimeout = 30 * time.Second

// prompt is the prompt of the front ends of the tests.
const prompt = "(b3db) "

var update = flag.Bool("update", false, "rewrite the golden files")

// requireGolden requires text to be the content of the golden file of the name, or
// writes it there with -update.
func requireGolden(t *testing.T, name, text string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "run the test with -update to make the golden file")
	require.Equal(t, string(want), text)
}

// debuggee is a real engine running a program, with a real server in front of it that
// waits for a client, as a debuggee does by default, over an in-memory listener.
type debuggee struct {
	t    *testing.T
	sess *dbgtest.Session
	ln   *daptest.Listener
}

// startDebuggee runs src under an engine that waits at the start gate, and puts a server
// in front of it, with the code and execution requests registered, as the command does.
// Everything is closed when the test ends.
func startDebuggee(t *testing.T, src string) *debuggee {
	t.Helper()
	daptest.CheckLeaks(t) // First: its check runs last, after everything is closed.

	sink := dapserver.NewEventSink()
	first := make(chan struct{})
	var once sync.Once
	sess := dbgtest.New(t, src,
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
	t.Cleanup(func() {
		err := srv.Close()
		if err != nil {
			t.Errorf("closing the server: %v", err)
		}
	})
	require.NoError(t, dapserver.RegisterCode(srv, sess.Engine()))
	require.NoError(t, dapserver.RegisterExecution(srv, sess.Engine()))

	// What the program writes is forwarded to a client that asks for it, as the command
	// does it (forwardOutput in cmd/bag3l).
	m := sess.VM()
	fwd := dapserver.NewOutputForwarder(srv)
	libio.SetStdout(m, fwd.WrapStdout(libio.Stdout(m)))
	libio.SetStderr(m, fwd.WrapStderr(libio.Stderr(m)))
	m.SetErrLogger(func(err error) { fmt.Fprintln(libio.Stderr(m), err) })
	sess.Run()
	<-first // The start of the main coroutine, so that no test races with it.
	require.NoError(t, srv.Start())
	return d
}

// recorder is what the front end writes to: it keeps the text, and lets a test wait for
// it to say something.
type recorder struct {
	mu      sync.Mutex
	text    string
	changed chan struct{} // Closed, and made again, by every write.
}

func newRecorder() *recorder { return &recorder{changed: make(chan struct{})} }

func (r *recorder) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.text += string(p)
	close(r.changed)
	r.changed = make(chan struct{})
	return len(p), nil
}

func (r *recorder) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.text
}

// await waits until what was written after the first from bytes ends with suffix: for the
// prompt, the front end has done what it was asked, and waits for the next command.
func (r *recorder) await(t *testing.T, from int, suffix string) {
	t.Helper()
	timeout := time.After(waitTimeout)
	for {
		r.mu.Lock()
		text, changed := r.text, r.changed
		r.mu.Unlock()
		if strings.HasSuffix(text[from:], suffix) {
			return
		}
		select {
		case <-changed:
		case <-timeout:
			t.Fatalf("no %q within %v; the front end wrote:\n%s\n(after %q)", suffix, waitTimeout, text, text[:from])
		}
	}
}

// consoleOptions are how a console is attached to the debuggee.
type consoleOptions struct {
	// stopOnEntry makes the program stop at its entry, which the console waits for.
	stopOnEntry bool

	// forwardOutput asks the debuggee for what the program writes.
	forwardOutput bool

	// terminalInput makes the front end take what is typed for a person's: it asks for
	// consent, where it takes it as given otherwise.
	terminalInput bool

	// gate, if there is one, can hold what the console writes to the debuggee: a request
	// of a command that the test sends is then on its way, and has not been heard.
	gate *writeGate
}

// writeGate holds the writes of a connection from the time the test arms it, which makes
// a request wait half way: the session has sent it, and the debuggee has not got it.
type writeGate struct {
	armed   atomic.Bool
	reached chan struct{}
	release chan struct{}
	once    sync.Once
}

func newWriteGate() *writeGate {
	return &writeGate{reached: make(chan struct{}), release: make(chan struct{})}
}

// Arm makes the gate hold the writes from now on.
func (g *writeGate) Arm() { g.armed.Store(true) }

// WaitReached waits until a write is held.
func (g *writeGate) WaitReached(t *testing.T) {
	t.Helper()
	select {
	case <-g.reached:
	case <-time.After(waitTimeout):
		t.Fatalf("no write was held within %v", waitTimeout)
	}
}

// Release lets the writes that are held, and the ones that follow, go.
func (g *writeGate) Release() { close(g.release) }

// gatedConn is a connection whose writes a gate can hold.
type gatedConn struct {
	net.Conn
	gate *writeGate
}

func (c *gatedConn) Write(b []byte) (int, error) {
	if c.gate.armed.Load() {
		c.gate.once.Do(func() { close(c.gate.reached) })
		<-c.gate.release
	}
	return c.Conn.Write(b)
}

// console is a front end that a test types to: the commands are lines of its input, and
// what it writes is recorded, with what was typed after each prompt, as a terminal shows
// it (the front end does not echo).
type console struct {
	t          *testing.T
	d          *debuggee
	sess       *client.Session
	out        *recorder
	in         *io.PipeWriter
	interrupts chan os.Signal
	ended      chan ended    // What Run returned.
	runDone    chan struct{} // Closed when Run has returned.
	mark       int           // How much of what the front end wrote had been read when the last line was typed.
}

type ended struct {
	end linemode.End
	err error
}

// startConsole attaches a front end to the debuggee, starts the program, and runs the
// front end, which has shown the stop at the entry, if there is one, when it returns.
func startConsole(t *testing.T, d *debuggee, opts consoleOptions) *console {
	t.Helper()
	ctx := t.Context()

	conn, err := client.Connect(ctx, client.Config{
		Token:         testToken,
		StopOnEntry:   opts.stopOnEntry,
		ForwardOutput: opts.forwardOutput,
		Dial: func(context.Context) (net.Conn, error) {
			nc := d.ln.Dial()
			if opts.gate != nil {
				return &gatedConn{Conn: nc, gate: opts.gate}, nil
			}
			return nc, nil
		},
	})
	require.NoError(t, err)
	sess, err := client.NewSession(ctx, client.SessionConfig{Conn: conn})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })
	ex, err := cmds.New(cmds.Config{Session: sess})
	require.NoError(t, err)

	in, typed := io.Pipe()
	c := &console{
		t: t, d: d, sess: sess, out: newRecorder(), in: typed,
		interrupts: make(chan os.Signal, 1), ended: make(chan ended, 1), runDone: make(chan struct{}),
	}
	fe, err := linemode.New(linemode.Config{
		Session: sess, Executor: ex, In: in, Out: c.out, Prompt: prompt, Interrupts: c.interrupts,
		InputIsTerminal: opts.terminalInput,
	})
	require.NoError(t, err)
	t.Cleanup(fe.Close)

	require.NoError(t, sess.Start(ctx))
	if opts.stopOnEntry {
		require.NoError(t, fe.AwaitStop(ctx))
	}
	go func() {
		defer close(c.runDone)
		end, err := fe.Run(ctx)
		c.ended <- ended{end, err}
	}()
	t.Cleanup(func() {
		_ = typed.Close() // The end of the input ends Run, if it has not ended.
		select {
		case <-c.runDone:
		case <-time.After(waitTimeout):
			t.Errorf("the front end did not end within %v of the end of its input", waitTimeout)
		}
	})
	return c
}

// send types a line, when the front end has shown its prompt.
func (c *console) send(line string) {
	c.t.Helper()
	c.out.await(c.t, c.mark, prompt)
	c.typeLine(line)
}

// answer types the answer to a question that the front end asks, and returns the reply.
func (c *console) answer(text string) string {
	c.t.Helper()
	c.out.await(c.t, c.mark, "(y or n) ")
	c.typeLine(text)
	return c.reply()
}

// typeLine types a line.
func (c *console) typeLine(line string) {
	c.t.Helper()
	_, err := io.WriteString(c.out, line+"\n") // What the terminal shows of what is typed.
	require.NoError(c.t, err)
	c.mark = len(c.out.String())
	_, err = io.WriteString(c.in, line+"\n")
	require.NoError(c.t, err)
}

// reply waits for the front end to show its prompt again, and returns what it wrote since
// the last line was typed, without the prompt.
func (c *console) reply() string {
	c.t.Helper()
	c.out.await(c.t, c.mark, prompt)
	return strings.TrimSuffix(c.out.String()[c.mark:], prompt)
}

// ask types a line, and returns the reply to it.
func (c *console) ask(line string) string {
	c.t.Helper()
	c.send(line)
	return c.reply()
}

// awaitRunning waits until the program runs, and blocks in a native function, which the
// front end knows when the session says so: the program may block before the answer to
// continue has been read.
func (c *console) awaitRunning() {
	c.t.Helper()
	c.d.sess.WaitBlocked(1)
	require.Eventually(c.t, func() bool { return c.sess.State().Kind == client.StateRunning }, waitTimeout, time.Millisecond)
}

// endInput closes the input of the front end, as the end of the file that a terminal gives.
func (c *console) endInput() { require.NoError(c.t, c.in.Close()) }

// interrupt types Ctrl-C.
func (c *console) interrupt() { c.interrupts <- os.Interrupt }

// awaitInterruptTaken waits until the front end has taken the Ctrl-C that was typed.
func (c *console) awaitInterruptTaken() {
	c.t.Helper()
	require.Eventually(c.t, func() bool { return len(c.interrupts) == 0 }, waitTimeout, time.Millisecond)
}

// finish waits for the front end to end, which it does after a quit, or the end of the
// input if the test closes it.
func (c *console) finish() ended {
	c.t.Helper()
	select {
	case e := <-c.ended:
		return e
	case <-time.After(waitTimeout):
		c.t.Fatalf("the front end did not end within %v; it wrote %q", waitTimeout, c.out.String()[c.mark:])
	}
	return ended{}
}
