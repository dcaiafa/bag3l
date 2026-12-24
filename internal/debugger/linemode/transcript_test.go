package linemode_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/stretchr/testify/require"
)

// esc and bel are what a program that wants to take over the terminal writes.
const (
	esc = "\x1b"
	bel = "\x07"
)

// transcriptProgram is the program of the tests: two globals, a call that is three frames
// deep, a second coroutine that is blocked in a native function, and text of the debuggee
// that is not fit to be shown, in a comment of the source and in the output.
var transcriptProgram = strings.NewReplacer("<ESC>", esc, "<BEL>", bel).Replace(`import "co"
import "dbg"

var counter = 5
var names = ["x", "y"]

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
	var n = twice(base) // <ESC>]0;taken over<BEL><ESC>[31m
	print(n, "<ESC>[31mred<ESC>[0m")
}
`)

// script is a file of commands for source: the one that starts with - fails, and does not
// matter, and the one after it fails and ends the script.
const script = `# A script of the transcript test.
mode il; mode source
-frob
info sources
frame 9
mode il
`

// unblock is not a command: the test lets the second coroutine of the program go, so that
// the program can end.
const unblock = "<unblock>"

// transcript is what is typed in the transcript test: every command of line mode that the
// executor has, in the order that lets each have something to show.
var transcript = []string{
	"list",
	"info sources",
	"info functions",
	"info packages",
	"source <script>",
	"next",
	"next",
	"next",
	"next",
	"step",
	"step",
	"bt",
	"frame 1",
	"up",
	"down",
	"locals",
	"args",
	"globals",
	"captures",
	"stack",
	"regs",
	"coroutines",
	"coroutine 2",
	"bt",
	"coroutine 1",
	"disassemble",
	"break twice",
	"break 14",
	"breakpoints",
	"disable 2",
	"breakpoints",
	"enable 2",
	"mode il",
	"stepi",
	"nexti",
	"status",
	"mode source",
	"finish",
	"display y",
	"next",
	"undisplay",
	"delete 1",
	"delete",
	"break 25",
	"continue",
	"print n",
	"print names",
	"print -r \"\\x1b[31mred\\x07\"",
	"whatis names",
	"set n = n + 1",
	"frob",
	"frame 9",
	"help bt",
	unblock,
	"continue",
	"bt",
	"quit",
}

// The transcript of a session that uses every command: what line mode writes, as a
// terminal shows it, compared to a golden file. It is made with -update; read it when it
// changes. What differs from one run to another is replaced: the directory that the
// program is in, and the one that holds the script. So is the list of the builtin
// packages, which changes with the library.
func TestTranscript(t *testing.T) {
	dir := t.TempDir()
	scriptFile := filepath.Join(dir, "setup.cmds")
	require.NoError(t, os.WriteFile(scriptFile, []byte(script), 0o644))

	d := startDebuggee(t, transcriptProgram)
	c := startConsole(t, d, consoleOptions{stopOnEntry: true, forwardOutput: true})
	for _, line := range transcript {
		if line == unblock {
			d.sess.Unblock()
			continue
		}
		c.send(strings.ReplaceAll(line, "<script>", scriptFile))
	}
	require.Equal(t, linemode.EndQuit, c.finish().end)

	text := c.out.String()
	require.NotContains(t, text, esc, "the text of the debuggee is made fit to be shown")
	require.NotContains(t, text, bel)
	cwd, err := os.Getwd()
	require.NoError(t, err)
	text = strings.NewReplacer(cwd, "<cwd>", dir, "<tmp>").Replace(text)
	text = regexp.MustCompile(`(?m)^(Builtin packages: ).+$`).ReplaceAllString(text, "${1}<packages>")
	requireGolden(t, "transcript.golden", text)
}

// listed returns the numbers of the lines that a listing shows.
func listed(text string) []int {
	var numbers []int
	for _, m := range regexp.MustCompile(`(?m)^[ B][ >] +(\d+)\t`).FindAllStringSubmatch(text, -1) {
		n, _ := strconv.Atoi(m[1])
		numbers = append(numbers, n)
	}
	return numbers
}

// span is the numbers from first to last.
func span(first, last int) []int {
	var numbers []int
	for n := first; n <= last; n++ {
		numbers = append(numbers, n)
	}
	return numbers
}

// An empty line repeats the last stepping command, and list, which goes on where it ended
// whatever it was about (spec 15).
func TestEmptyLineRepeats(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startConsole(t, d, consoleOptions{stopOnEntry: true})

	require.Contains(t, c.ask("next"), "Step, <init> () at main.b3:5")
	require.Contains(t, c.ask(""), "Step, main () at main.b3:22")
	require.Contains(t, c.ask(""), "Step, main () at main.b3:23")

	require.Equal(t, span(5, 14), listed(c.ask("list 10")))
	require.Equal(t, span(15, 24), listed(c.ask("")), "the page after, and not the same again")
	require.Equal(t, span(25, 26), listed(c.ask("")))
}

// blockingProgram runs until the test lets it go.
const blockingProgram = `import "dbg"

func main() {
	dbg.block()
	print("done")
}
`

// Ctrl-C while a command waits for the program ends the wait and pauses the program, which
// the front end shows as a stop, once (spec 14).
func TestInterruptPausesTheProgram(t *testing.T) {
	d := startDebuggee(t, blockingProgram)
	c := startConsole(t, d, consoleOptions{stopOnEntry: true, forwardOutput: true})

	c.send("continue")
	c.awaitRunning() // The program runs, and the command waits for it.
	c.interrupt()
	require.Equal(t, "Paused, main () at main.b3:4\n4\t    dbg.block()\n", c.reply())
	require.Equal(t, 1, strings.Count(c.out.String(), "Paused"))

	d.sess.Unblock()
	require.Equal(t, "out|done\nProgram exited with code 0\n", c.ask("continue"))
}

// Ctrl-C while a command waits for an expression ends the wait, and the evaluation is
// cancelled in the debuggee, which stays stopped: the next command is not refused for the
// one that was cut short.
func TestInterruptEndsAnEvaluation(t *testing.T) {
	d := startDebuggee(t, blockingProgram)
	c := startConsole(t, d, consoleOptions{stopOnEntry: true})

	c.send("print dbg.block()")
	d.sess.WaitBlocked(1) // The expression blocks, in the stopped program.
	c.interrupt()
	require.Equal(t, "Interrupted\n", c.reply())
	require.Equal(t, "2\n", c.ask("print 1 + 1"))
}

// Ctrl-C right after continue is not lost. The session says that the program is stopped
// until the debuggee has answered the request to continue, and here the request is held
// on its way when the Ctrl-C comes (the debuggee has not heard it): the command is not
// ended before the program runs, which would drop the resume or leave the program
// running with no pause, but waits for it, and ends then, which pauses the program.
func TestInterruptRightAfterContinuePausesTheProgram(t *testing.T) {
	d := startDebuggee(t, blockingProgram)
	gate := newWriteGate()
	c := startConsole(t, d, consoleOptions{stopOnEntry: true, forwardOutput: true, gate: gate})

	gate.Arm()
	c.send("continue")
	gate.WaitReached(t)
	c.interrupt()
	gate.Release()
	require.Equal(t, "Paused, main () at main.b3:4\n4\t    dbg.block()\n", c.reply())
	require.NotContains(t, c.out.String(), "Interrupted")
	require.Contains(t, c.ask("status"), "State: stopped (pause)")

	d.sess.Unblock()
	require.Equal(t, "out|done\nProgram exited with code 0\n", c.ask("continue"))
}

// On a terminal a command that needs consent asks, and does nothing unless the answer is
// yes. The end of the input is not a yes, and ends the front end, which has no more
// questions to ask.
func TestConfirmationIsAskedOnATerminal(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startConsole(t, d, consoleOptions{stopOnEntry: true, terminalInput: true})
	c.ask("break 5")
	c.ask("break 6")

	c.send("delete")
	require.Equal(t, "Not confirmed\n", c.answer("n"))
	require.Contains(t, c.ask("breakpoints"), "main.b3:5")

	c.send("delete")
	require.Equal(t, "Deleted breakpoints 1 and 2\n", c.answer("yes"))

	c.ask("break 5")
	c.send("delete")
	c.out.await(t, c.mark, "(y or n) ")
	c.endInput()
	require.Equal(t, linemode.EndInput, c.finish().end)
	require.True(t, strings.HasSuffix(c.out.String(), "Not confirmed\n\n"), "%q", c.out.String())
}
