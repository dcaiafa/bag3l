package cmds_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/stretchr/testify/require"
)

// completeProgram has locals of a kind that completion reads: a number, and a map with a
// map in it. It stops where the test makes it, at dbg.tick.
const completeProgram = `import "dbg"

func zoo() {
	return 1
}

func main() {
	var zebra = 10
	var cfg = {name: "x", net: {host: "h", port: 80}}
	dbg.tick()
}
`

// completeAt completes the line, which has its cursor at |, as a front end does, and
// returns the candidates and where the first of them starts, which is where what they
// replace starts.
func completeAt(t *testing.T, c *cmds.Completer, marked string) (found []string, from int) {
	t.Helper()
	cursor := strings.Index(marked, "|")
	require.GreaterOrEqual(t, cursor, 0, marked)
	line := marked[:cursor] + marked[cursor+1:]
	found, from, _ = cmdlang.Complete(line, cursor, c)
	return found, from
}

// stoppedInCompleteProgram returns a completer for the program stopped at dbg.tick, where
// the locals of main are defined.
func stoppedInCompleteProgram(t *testing.T) *cmds.Completer {
	t.Helper()
	d := startDebuggee(t, completeProgram)
	ex, _ := d.stoppedAtEntry(t.Context())
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, completeProgram, "dbg.tick()")))
	run[cmds.Stop](t, ex, "continue")
	return cmds.NewCompleter(ex, 0)
}

// An expression is completed by the debuggee in the selected frame: the names that the
// frame can use, the symbols of a package, and the members of a map after a dot.
func TestCompleterExpressions(t *testing.T) {
	c := stoppedInCompleteProgram(t)

	for _, tc := range []struct {
		line string
		want []string
		from int
	}{
		{"print zeb|", []string{"zebra"}, 6},
		{"print 1 + zeb|", []string{"zebra"}, 10},
		{"print zeb|ra", []string{"zebra"}, 6},
		{"whatis cf|", []string{"cfg"}, 7},
		{"set cfg.n|", []string{"name", "net"}, 8},
		{"print cfg.net.p|", []string{"port"}, 14},
		{`print "é😀" + zeb|`, []string{"zebra"}, 17}, // A byte offset: é is two and the emoji four.
		{"print dbg.ti|", []string{"tick"}, 10},
		{"print zzz|", nil, 6},
		{"print 12|", nil, 6},
	} {
		got, from := completeAt(t, c, tc.line)
		require.Equal(t, tc.want, got, tc.line)
		if tc.want != nil {
			require.Equal(t, tc.from, from, tc.line)
		}
	}

	// Without a word, every name that the frame has: the locals first, which the front end
	// sorts.
	all, _ := completeAt(t, c, "print |")
	require.Subset(t, all, []string{"zebra", "cfg", "zoo", "main", "dbg", "print"})
}

// While the program runs there is nothing to complete an expression with, and nothing is
// asked of the debuggee; the files and the functions, which need no stop, are still offered.
func TestCompleterExpressionsNeedAStop(t *testing.T) {
	d := startDebuggee(t, blocking)
	ex, _ := d.running(t.Context())
	c := cmds.NewCompleter(ex, 0)

	got, _ := completeAt(t, c, "print ma|")
	require.Empty(t, got)
	got, _ = completeAt(t, c, "set ma|")
	require.Empty(t, got)

	got, _ = completeAt(t, c, "break ma|")
	require.Equal(t, []string{"main", "main.b3:"}, got)
}

// A location is a function, or a file that has the line after a colon. The names that the
// compiler makes up are not offered, and nothing is where no name can be.
func TestCompleterLocations(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	c := cmds.NewCompleter(ex, 0)

	for _, tc := range []struct {
		line string
		want []string
	}{
		{"break tw|", []string{"twice"}},
		{"disassemble ma|", []string{"main", "main.b3:"}},
		{"break main.b|", []string{"main.b3:"}},
		{"break |", []string{"add", "main", "main.b3:", "twice", "worker"}},

		// What a location can be, and is not a function or the file of a line.
		{"break $|", nil},
		{"break main.b3:|", nil},
		{"break 12|", nil},
		{"break +|", nil},
		{"break *tw|", nil},
		{"break zzz|", nil},
	} {
		got, _ := completeAt(t, c, tc.line)
		require.Equal(t, tc.want, got, tc.line)
	}
}

// A function of another package is named by the end of the name of its package, or by all
// of it, as the debuggee takes it, and a file by the end of its path that tells it from
// the others.
func TestCompleterLocationsOfPackages(t *testing.T) {
	d := startDebuggeeFiles(t, map[string]string{
		dbgtest.MainFile: `import "//a"
import "//b"

func main() {
	print(a.f(), b.f())
}
`,
		"a/x.b3": "func f() { return 1 }\nfunc shared() { return 3 }\n",
		"b/x.b3": "func f() { return 2 }\nfunc nested() {\n\tfunc inner() { return 4 }\n\treturn inner()\n}\n",
	})
	ex, _ := d.stoppedAtEntry(t.Context())
	c := cmds.NewCompleter(ex, 0)

	for _, tc := range []struct {
		line string
		want []string
	}{
		{"break |", []string{"a.f", "a.shared", "a/x.b3:", "b.f", "b.nested", "b/x.b3:", "main", "main.b3:"}},
		{"break a.|", []string{"a.f", "a.shared"}},
		{"break a.s|", []string{"a.shared"}},
		{"break main/a.|", []string{"main/a.f", "main/a.shared"}},
		{"break main/b.n|", []string{"main/b.nested"}},
		{"break b.i|", nil}, // A function inside a function of another package has no name.
		{"break a/|", []string{"a/x.b3:"}},
		{"break x|", []string{"x.b3:"}}, // Two files end like that: it is the end that was typed.
		{"break main.|", []string{"main.b3:"}},
	} {
		got, _ := completeAt(t, c, tc.line)
		require.Equal(t, tc.want, got, tc.line)
	}
}

// The functions of a script with no func main are closures of the main that the compiler
// makes, and a location names them all the same.
func TestCompleterLocationsOfAScript(t *testing.T) {
	const script = `func first() { return 1 }
func second() { return first() }
print(second())
`
	d := startDebuggee(t, script)
	ex, _ := d.stoppedAtEntry(t.Context())
	c := cmds.NewCompleter(ex, 0)

	got, _ := completeAt(t, c, "break |")
	require.Equal(t, []string{"first", "main", "main.b3:", "second"}, got)
}

// A file that starts source is one of the debugger's own file system: its directories end
// with the separator, and a name that starts with a dot is for a word that does.
func TestCompleterFiles(t *testing.T) {
	d := startDebuggee(t, program)
	ex, _ := d.stoppedAtEntry(t.Context())
	c := cmds.NewCompleter(ex, 0)

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "setup.cmds"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sess ion.cmds"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".hidden"), nil, 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o755))
	sep := string(filepath.Separator)

	got, _ := completeAt(t, c, "source "+dir+sep+"|")
	require.Equal(t, []string{dir + sep + "sess ion.cmds", dir + sep + "setup.cmds", dir + sep + "sub" + sep}, got)

	got, from := completeAt(t, c, "source "+dir+sep+"se|")
	require.Equal(t, []string{dir + sep + "sess ion.cmds", dir + sep + "setup.cmds"}, got)
	require.Equal(t, len("source "), from)

	// The path is all of the rest of the line, so that it may have blanks.
	got, _ = completeAt(t, c, "source "+dir+sep+"sess |")
	require.Equal(t, []string{dir + sep + "sess ion.cmds"}, got)
	got, _ = completeAt(t, c, "source "+dir+sep+"sess x|")
	require.Empty(t, got)

	got, _ = completeAt(t, c, "source "+dir+sep+".h|")
	require.Equal(t, []string{dir + sep + ".hidden"}, got)
	got, _ = completeAt(t, c, "source "+dir+sep+"zzz|")
	require.Empty(t, got)
	got, _ = completeAt(t, c, "source "+dir+sep+"nodir"+sep+"x|")
	require.Empty(t, got)
}

// CompleteArg answers only what its contract says: candidates that continue the prefix,
// for the kinds that it completes.
func TestCompleterContract(t *testing.T) {
	c := stoppedInCompleteProgram(t)

	got := c.CompleteArg(cmdlang.ArgRequest{Command: "print", Kind: cmdlang.ArgExpr, Text: "cfg.n", Prefix: "n"})
	require.Equal(t, []string{"name", "net"}, got)
	got = c.CompleteArg(cmdlang.ArgRequest{Command: "break", Kind: cmdlang.ArgLocation, Text: "zo", Prefix: "zo"})
	require.Equal(t, []string{"zoo"}, got)

	for _, kind := range []cmdlang.ArgKind{
		cmdlang.ArgBreakpointID, cmdlang.ArgCoroutineID, cmdlang.ArgDisplayID, cmdlang.ArgPackage,
		cmdlang.ArgLayout, cmdlang.ArgPane, cmdlang.ArgNone, cmdlang.ArgKeyword,
	} {
		require.Empty(t, c.CompleteArg(cmdlang.ArgRequest{Command: "x", Kind: kind}), kind.String())
	}
}

// A debuggee that does not answer does not hold the prompt: the lookup ends at its deadline,
// with no candidates, also when the request is stuck being written, and the completer is
// as good as before when the debuggee answers again.
func TestCompleterGivesUpAtItsDeadline(t *testing.T) {
	ctx := t.Context()
	d := startDebuggee(t, completeProgram)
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
	run[cmds.BreakpointAdded](t, ex, fmt.Sprintf("break %d", lineOf(t, completeProgram, "dbg.tick()")))
	run[cmds.Stop](t, ex, "continue")

	const timeout = 50 * time.Millisecond
	c := cmds.NewCompleter(ex, timeout)
	hold.armed.Store(true)
	for _, line := range []string{"print zeb|", "break zo|"} {
		started := time.Now()
		got, _ := completeAt(t, c, line)
		require.Empty(t, got, line)
		require.Less(t, time.Since(started), waitTimeout, line)
	}
	receive(t, hold.reached)

	close(hold.release)
	hold.armed.Store(false)
	slow := cmds.NewCompleter(ex, 0)
	require.Eventually(t, func() bool {
		got, _ := completeAt(t, slow, "print zeb|")
		return len(got) == 1
	}, waitTimeout, 10*time.Millisecond)
}
