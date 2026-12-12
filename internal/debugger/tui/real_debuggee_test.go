package tui_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// These tests run the application in a real Bubble Tea program (tuitest.NewProgram) on a real session,
// over a real server, in front of a real engine that runs a program, all in this process, with every
// pane of the real thing: what the other tests of the package do with fakes, and what bag3l --debug and
// bag3l --debug-attach put together. They wait for what the program draws and never sleep.

const realToken = "0123456789abcdef0123456789abcdef"

// realProgram is what the tests debug. main starts at line 7 and calls add, whose first line is line 2.
const realProgram = `func add(a, b) {
	var sum = a + b
	return sum
}

func main() {
	var base = 10
	var n = add(base, 2)
	print(n)
}
`

// realDebuggee is a real engine running realProgram, with a real server in front of it that waits for a
// client, as a debuggee does by default, over an in-memory listener.
type realDebuggee struct {
	t    *testing.T
	sess *dbgtest.Session
	ln   *daptest.Listener
}

// startRealDebuggee runs realProgram under an engine that waits at the start gate, and puts a server in
// front of it, with the code and execution requests registered, as the command does. Everything is closed
// when the test ends.
func startRealDebuggee(t *testing.T) *realDebuggee {
	t.Helper()
	daptest.CheckLeaks(t) // First: its check runs last, after everything is closed.

	sink := dapserver.NewEventSink()
	first := make(chan struct{})
	var once sync.Once
	sess := dbgtest.NewFiles(t, map[string]string{dbgtest.MainFile: realProgram},
		dbgtest.WaitForStart(), dbgtest.NoRun(), dbgtest.RetainSources(),
		dbgtest.WithEventHandler(func(ev debugger.Event) {
			sink.Handle(ev)
			once.Do(func() { close(first) })
		}))

	tokenFile := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(realToken+"\n"), 0o600))

	d := &realDebuggee{t: t, sess: sess, ln: daptest.NewListener()}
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
	sess.Run()
	<-first // The start of the main coroutine, so that no test races with it.
	require.NoError(t, srv.Start())
	return d
}

// config returns the configuration that connects to the debuggee, which stops it at its entry. A
// debuggee that has not noticed that its client is gone refuses another as busy, so that is tried again.
func (d *realDebuggee) config() client.Config {
	return client.Config{
		Token:       realToken,
		StopOnEntry: true,
		BusyRetries: 1000,
		BusyDelay:   time.Millisecond,
		Dial:        func(context.Context) (net.Conn, error) { return d.ln.Dial(), nil },
	}
}

// session attaches a session to the debuggee, which is closed when the test ends, with the program not
// started.
func (d *realDebuggee) session(cfg client.Config) *client.Session {
	d.t.Helper()
	conn, err := client.Connect(d.t.Context(), cfg)
	require.NoError(d.t, err)
	s, err := client.NewSession(d.t.Context(), client.SessionConfig{Conn: conn})
	require.NoError(d.t, err)
	d.t.Cleanup(func() { _ = s.Close() })
	return s
}

// reattachLaunch is the Launch of a test: it restarts the program the way that a launcher does, with the
// debuggee that is next in place of a new process. The session is attached to it, which sends it the
// breakpoints, and the program is started.
type reattachLaunch struct {
	sess *client.Session
	next *realDebuggee
}

func (l *reattachLaunch) Restart(ctx context.Context) error {
	conn, err := client.Connect(ctx, l.next.config())
	if err != nil {
		return err
	}
	err = l.sess.Reattach(ctx, conn)
	if err != nil {
		return err
	}
	return l.sess.Start(ctx)
}

func (l *reattachLaunch) Signal(context.Context, string) error { return nil }
func (l *reattachLaunch) Stdin(context.Context, string) error  { return nil }

// lineOfReal returns the line (from 1) of realProgram that has the text.
func lineOfReal(t *testing.T, text string) int {
	t.Helper()
	for i, line := range strings.Split(realProgram, "\n") {
		if strings.Contains(line, text) {
			return i + 1
		}
	}
	t.Fatalf("no line of the program has %q", text)
	return 0
}

// toggleBreakpointAt moves the cursor of the Source pane to the line, with the keys that a user types (the
// number, and G), and toggles the breakpoint there with b. The Source pane must have the focus.
//
// The text of the file comes from the debuggee after the stop, and the pane puts the cursor on the line of
// the stop when it arrives: a move made before that is lost, so the move waits for the file (whose cursor
// the status bar shows, as "Ln N/M"), and b waits for the move.
func toggleBreakpointAt(p *tuitest.Program, line int) {
	p.WaitFor("the Source pane to show a file", func(app *tui.App) bool {
		return strings.Contains(ansi.Strip(app.View().Content), "Ln ")
	})
	for _, digit := range strconv.Itoa(line) {
		p.Key(string(digit))
	}
	p.Key("G")
	p.WaitForText(fmt.Sprintf("Ln %d/", line))
	p.Key("b")
}

// A session from the stop at the entry to the quit, in a real program on a real session: the program
// stops at its entry and the Source pane shows it, a breakpoint is set with a key and is bound, the
// program runs to it, steps, and the debugger quits, which lets the program go on, as the debuggee that the
// debugger left.
func TestRealSession(t *testing.T) {
	d := startRealDebuggee(t)
	sess := d.session(d.config())
	ex, err := cmds.New(cmds.Config{Session: sess})
	require.NoError(t, err)
	p := tuitest.NewProgram(t, tui.Config{Session: sess, Executor: ex, Addr: "debuggee"}, 120, 40)
	require.NoError(t, sess.Start(t.Context()))

	p.WaitForText("STOPPED entry │ main │ main.b3:7 │ source │ debuggee")
	p.WaitForText("Ln 7/10") // The Source pane shows the file (the console shows the line too).

	// A breakpoint in add, set at the line that the cursor is moved to.
	toggleBreakpointAt(p, lineOfReal(t, "var sum = a + b"))
	p.WaitFor("the breakpoint to be bound", func(*tui.App) bool {
		list := sess.Breakpoints()
		return len(list) == 1 && list[0].Verified
	})
	require.Equal(t, 2, sess.Breakpoints()[0].Bound.Line)
	p.WaitForText("●")

	// The program runs to it, and the screen follows.
	p.Key("c")
	p.WaitForText("STOPPED breakpoint 1 │ main │ main.b3:2 │ source │ debuggee")
	p.WaitForText("sum")
	require.Contains(t, p.Frame(), "add")

	// A step over goes to the next line.
	p.Key("n")
	p.WaitForText("STOPPED step │ main │ main.b3:3 │ source │ debuggee")

	// Quit asks what it does to a program that was not launched, and lets it run on.
	p.Key("q")
	p.WaitForText("The program is stopped, and quitting lets it run. Quit anyway? (y/n)")
	p.Key("y")
	final := p.Finish()
	require.Equal(t, cmds.Quit{Detached: true}, final.QuitResult())
	require.NoError(t, d.sess.WaitExit())
	require.Equal(t, "12\n", d.sess.Output(), "the program went on when the debugger quit")
}

// When the program that the debugger launched exits, the interface stays: it says so, with the code and
// how to start the program again, and the key does, with the breakpoints that the user had set, which
// the new program stops at.
func TestRestartAfterTheProgramExited(t *testing.T) {
	first, second := startRealDebuggee(t), startRealDebuggee(t)
	sess := first.session(first.config())
	ex, err := cmds.New(cmds.Config{Session: sess, Launch: &reattachLaunch{sess: sess, next: second}})
	require.NoError(t, err)
	p := tuitest.NewProgram(t, tui.Config{Session: sess, Executor: ex, Addr: "debuggee", Launched: true}, 120, 40)
	require.NoError(t, sess.Start(t.Context()))
	p.WaitForText("STOPPED entry │ main │ main.b3:7")
	p.WaitForText("Ln 7/10") // The Source pane shows the file (the console shows the line too).
	toggleBreakpointAt(p, lineOfReal(t, "var sum = a + b"))
	p.WaitFor("the breakpoint to be bound", func(*tui.App) bool {
		list := sess.Breakpoints()
		return len(list) == 1 && list[0].Verified
	})

	// To the breakpoint, and on to the end of the program.
	p.Key("c")
	p.WaitForText("STOPPED breakpoint 1 │ main │ main.b3:2")
	p.Key("c")
	p.WaitForText("EXITED 0 │ source │ debuggee")
	p.WaitForText("R restart")
	// The console writes a stop once it has looked up what the stop shows, so what it says of the exit
	// may come after the status bar does.
	p.WaitForText("Program exited with code 0")
	require.Contains(t, p.Frame(), "var base = 10", "the source that was shown stays")

	// The key starts it again: the program is the second debuggee's, with the breakpoint set in it.
	p.Key("R")
	p.WaitForText("STOPPED entry │ main │ main.b3:7")
	require.NotContains(t, p.Frame(), "R restart")
	require.Len(t, second.sess.Engine().Breakpoints(), 1, "the breakpoint is in the new program")
	require.Len(t, sess.Breakpoints(), 1)
	require.True(t, sess.Breakpoints()[0].Verified)
	p.WaitForText("●")
	p.Key("c")
	p.WaitForText("STOPPED breakpoint 1 │ main │ main.b3:2")

	// Quit ends the program that is alive.
	p.Key("q")
	p.WaitForText("Quit the debugger and end the program? (y/n)")
	p.Key("y")
	require.Equal(t, cmds.Quit{Killed: true}, p.Finish().QuitResult())
}

// A connection that is lost is on the status bar, with the key that connects again, and what the last stop
// showed stays on the screen; the key connects again, to the debuggee that kept its state, and the session
// works.
func TestLostConnectionAndReconnect(t *testing.T) {
	d := startRealDebuggee(t)
	cfg := d.config()
	var cut func() // Closes the transport, as a network that fails does.
	dial := cfg.Dial
	cfg.Dial = func(ctx context.Context) (net.Conn, error) {
		nc, err := dial(ctx)
		cut = func() { _ = nc.Close() }
		return nc, err
	}
	sess := d.session(cfg)
	ex, err := cmds.New(cmds.Config{Session: sess, Reconnect: func(ctx context.Context) error {
		return sess.Reconnect(ctx, d.config())
	}})
	require.NoError(t, err)
	p := tuitest.NewProgram(t, tui.Config{Session: sess, Executor: ex, Addr: "debuggee"}, 120, 40)
	require.NoError(t, sess.Start(t.Context()))
	p.WaitForText("STOPPED entry │ main │ main.b3:7")
	p.WaitForText("Ln 7/10") // The Source pane shows the file (the console shows the line too).

	cut()
	p.WaitForText("DISCONNECTED │ source │ connection lost")
	p.WaitForText("R reconnect")
	// The console writes behind the lookups of the stop it has, so what it says of the loss may come after
	// the status bar does.
	p.WaitForText("Lost the connection to the debuggee")
	frame := p.Frame()
	require.Contains(t, frame, "var base = 10", "the source stays")
	require.Contains(t, frame, "main.b3:7", "so does the stack")

	// The key connects again: the debuggee is as it was, stopped at its entry, and the program can step.
	p.Key("R")
	p.WaitForText("STOPPED entry │ main │ main.b3:7 │ source │ debuggee")
	require.NotContains(t, p.Frame(), "R reconnect")
	p.Key("n")
	p.WaitForText("STOPPED step │ main │ main.b3:8 │ source │ debuggee")
}
