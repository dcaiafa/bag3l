package cmds_test

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/stretchr/testify/require"
)

// bigProgram has a list that has more elements than print reads of a value, and two
// of them in a list.
var bigProgram = fmt.Sprintf(`import "dbg"

func main() {
	var big = [range(%d)...]
	var pair = [big, big]
	dbg.tick()
}
`, cmds.PrintChildLimit+5)

// print reads at most PrintChildLimit parts of a value, at every level of the tree, and
// the value says how many it has, so that the front end can say that the tree is cut.
func TestPrintReadsALimitedNumberOfParts(t *testing.T) {
	d := startDebuggee(t, bigProgram)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, bigProgram, "dbg.tick()")))
	run[cmds.Stop](t, ex, "continue")
	total := cmds.PrintChildLimit + 5

	big := run[cmds.Printed](t, ex, "print big").Value
	require.Equal(t, total, big.Total)
	require.Len(t, big.Children, cmds.PrintChildLimit)
	require.Equal(t, "[0]", big.Children[0].Name)
	require.Equal(t, fmt.Sprintf("[%d]", cmds.PrintChildLimit-1), big.Children[cmds.PrintChildLimit-1].Name)

	pair := run[cmds.Printed](t, ex, "print -d 2 pair").Value
	require.Equal(t, 2, pair.Total)
	require.Len(t, pair.Children, 2)
	for _, half := range pair.Children {
		require.Equal(t, total, half.Total)
		require.Len(t, half.Children, cmds.PrintChildLimit)
	}

	// At the depth where the reading stops a value says that it has parts, and has none.
	shallow := run[cmds.Printed](t, ex, "print pair").Value
	require.Len(t, shallow.Children, 2)
	require.Equal(t, total, shallow.Children[0].Total)
	require.Empty(t, shallow.Children[0].Children)
}

// print -r gives the whole text of a string as far as the debuggee does, which is 1,048,576
// characters at most: the answer says that the text is cut, and how long the string is.
func TestPrintRawStringIsCutWhereTheDebuggeeCutsIt(t *testing.T) {
	const length = 1<<20 + 24
	src := fmt.Sprintf(`import "dbg"

func main() {
	var huge = str.repeat("a", %d)
	dbg.tick()
}
`, length)
	d := startDebuggee(t, src)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, src, "dbg.tick()")))
	run[cmds.Stop](t, ex, "continue")

	got := run[cmds.Printed](t, ex, "print -r huge").Value
	require.True(t, got.Raw)
	require.Len(t, got.Value, 1<<20)
	require.Equal(t, fmt.Sprintf("… (%d chars)", length), got.Note)
}

// holdConn is a connection whose writes a test can hold from the moment it arms it: a
// request of a command is then on its way, and the debuggee has not heard it.
type holdConn struct {
	net.Conn
	armed   atomic.Bool
	reached chan struct{}
	release chan struct{}
	once    sync.Once
}

func (c *holdConn) Write(b []byte) (int, error) {
	if c.armed.Load() {
		c.once.Do(func() { close(c.reached) })
		<-c.release
	}
	return c.Conn.Write(b)
}

// An evaluation of a stop that the program has left is not an answer: the program ran
// before the debuggee got the request, and what the command makes of it is
// client.ErrStale, whatever it makes of a failure of the expression, and not a value or
// the text of an error. It is so for the display expressions of a stop as for print.
func TestEvaluationAfterTheProgramRanIsStale(t *testing.T) {
	for _, command := range []string{"print", "displays"} {
		t.Run(command, func(t *testing.T) {
			ctx := t.Context()
			d := startDebuggee(t, blocking)
			hold := &holdConn{reached: make(chan struct{}), release: make(chan struct{})}
			conn, err := client.Connect(ctx, client.Config{
				Token: testToken, StopOnEntry: true,
				Dial: func(context.Context) (net.Conn, error) { hold.Conn = d.ln.Dial(); return hold, nil },
			})
			require.NoError(t, err)
			s, err := client.NewSession(ctx, client.SessionConfig{Conn: conn})
			require.NoError(t, err)
			t.Cleanup(func() { _ = s.Close() })
			ex, err := cmds.New(cmds.Config{Session: s})
			require.NoError(t, err)
			sub := s.Subscribe()
			defer sub.Unsubscribe()
			require.NoError(t, s.Start(ctx))
			for n := range sub.C() {
				_, stopped := n.(client.Stopped)
				if stopped {
					break
				}
			}
			s.AddWatch("1")

			hold.armed.Store(true)
			failed := make(chan error, 1)
			go func() {
				var err error
				if command == "print" {
					_, err = ex.Execute(ctx, parse(t, "print 1"))
				} else {
					_, err = ex.Displays(ctx)
				}
				failed <- err
			}()
			receive(t, hold.reached)

			// The program runs, and the session knows it, before the request is sent.
			require.NoError(t, d.sess.Engine().Continue())
			require.Eventually(t, func() bool { return s.State().Kind == client.StateRunning }, waitTimeout, time.Millisecond)
			close(hold.release)

			require.ErrorIs(t, receive(t, failed), client.ErrStale)
		})
	}
}

// Ctrl-C ends a command that waits for an expression, and the evaluation is cancelled in
// the debuggee as well: the next command is not refused because the last one still runs.
func TestEvaluationEndsWithItsContext(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, s := d.stoppedAtEntry(t.Context())

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cmd := parse(t, "print dbg.block()")
	waiting := make(chan error, 1)
	go func() {
		_, err := ex.Execute(ctx, cmd)
		waiting <- err
	}()
	d.sess.WaitBlocked(1) // The expression blocks, in the stopped program.
	cancel()

	require.ErrorIs(t, receive(t, waiting), context.Canceled)
	require.Equal(t, client.StateStopped, s.State().Kind, "the stop stays")

	// An evaluation that is still running would hold this one up.
	next, stop := context.WithTimeout(t.Context(), waitTimeout)
	defer stop()
	res, err := ex.Execute(next, parse(t, "print 1 + 1"))
	require.NoError(t, err)
	require.Equal(t, "2", res.(cmds.Printed).Value.Value)
}
