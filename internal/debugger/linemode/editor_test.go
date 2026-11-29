package linemode_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/stretchr/testify/require"
)

// These tests drive the line editor of the front end (the input and the output are
// terminals) with the keys of a terminal in raw mode, and read what it writes to the
// terminal: the escape sequences that move the cursor are in it, so what a test looks for
// is the text of the line, and of what the front end shows, in the stream of them.

// keyPipe is the keys that a test types. Typing does not wait for the editor to read them,
// as a terminal has room for the keys that are typed while a command runs.
type keyPipe struct {
	mu     sync.Mutex
	cond   *sync.Cond
	data   []byte
	closed bool
}

func newKeyPipe() *keyPipe {
	p := &keyPipe{}
	p.cond = sync.NewCond(&p.mu)
	return p
}

func (p *keyPipe) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.data = append(p.data, b...)
	p.cond.Broadcast()
	return len(b), nil
}

func (p *keyPipe) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.data) == 0 && !p.closed {
		p.cond.Wait()
	}
	if len(p.data) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.data)
	p.data = p.data[n:]
	return n, nil
}

func (p *keyPipe) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	p.cond.Broadcast()
	return nil
}

// fakeTTY is a terminal whose mode a test can look at.
type fakeTTY struct {
	mu       sync.Mutex
	raw      bool
	entered  int
	restored int
}

func (f *fakeTTY) MakeRaw() (func() error, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.raw = true
	f.entered++
	return func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.raw = false
		f.restored++
		return nil
	}, nil
}

func (f *fakeTTY) Size() (int, int, error) { return 60, 24, nil }

func (f *fakeTTY) isRaw() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.raw
}

func (f *fakeTTY) counts() (entered, restored int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.entered, f.restored
}

// editOptions are how a console with the editor is attached.
type editOptions struct {
	// stopOnEntry makes the program stop at its entry. A program that does not runs, and
	// the prompt is shown while it does.
	stopOnEntry bool

	// forwardOutput asks the debuggee for what the program writes.
	forwardOutput bool

	// completer is the completer of the editor; nil is the one that asks the session.
	completer cmdlang.ArgCompleter

	// tty is the terminal whose mode the editor changes, if a test looks at it.
	tty linemode.TTY
}

// editConsole is a front end with the editor that a test types to.
type editConsole struct {
	t          *testing.T
	d          *debuggee
	sess       *client.Session
	out        *recorder
	in         *keyPipe
	interrupts chan os.Signal
	cancel     context.CancelFunc
	ended      chan ended
	mark       int // What was written before it has been looked at.
}

// startEditConsole attaches a front end that reads with the editor to the debuggee, and
// runs it. The prompt is shown when the program has stopped at its entry, if it does.
func startEditConsole(t *testing.T, d *debuggee, opts editOptions) *editConsole {
	t.Helper()
	ctx := t.Context()

	conn, err := client.Connect(ctx, client.Config{
		Token:         testToken,
		StopOnEntry:   opts.stopOnEntry,
		ForwardOutput: opts.forwardOutput,
		Dial:          func(context.Context) (net.Conn, error) { return d.ln.Dial(), nil },
	})
	require.NoError(t, err)
	sess, err := client.NewSession(ctx, client.SessionConfig{Conn: conn})
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })
	ex, err := cmds.New(cmds.Config{Session: sess})
	require.NoError(t, err)

	c := &editConsole{
		t: t, d: d, sess: sess, out: newRecorder(), in: newKeyPipe(),
		interrupts: make(chan os.Signal), ended: make(chan ended, 1),
	}
	fe, err := linemode.New(linemode.Config{
		Session: sess, Executor: ex, In: c.in, Out: c.out, Prompt: prompt, Interrupts: c.interrupts,
		InputIsTerminal: true, OutputIsTerminal: true, TTY: opts.tty, Completer: opts.completer,
	})
	require.NoError(t, err)
	t.Cleanup(fe.Close)

	require.NoError(t, sess.Start(ctx))
	if opts.stopOnEntry {
		require.NoError(t, fe.AwaitStop(ctx))
	}
	runCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		end, err := fe.Run(runCtx)
		c.ended <- ended{end, err}
	}()
	t.Cleanup(func() {
		_ = c.in.Close() // The end of the input ends Run, if it has not ended.
		cancel()
		select {
		case <-runDone:
		case <-time.After(waitTimeout):
			t.Errorf("the front end did not end within %v of the end of its input", waitTimeout)
		}
	})
	return c
}

// keys types them.
func (c *editConsole) keys(keys string) {
	c.t.Helper()
	_, err := io.WriteString(c.in, keys)
	require.NoError(c.t, err)
}

// await waits until what the front end wrote after the mark has text, moves the mark to
// the end of it, and returns what was written from the mark to there.
func (c *editConsole) await(text string) string {
	c.t.Helper()
	timeout := time.After(waitTimeout)
	for {
		c.out.mu.Lock()
		written, changed := c.out.text, c.out.changed
		c.out.mu.Unlock()
		i := strings.Index(written[c.mark:], text)
		if i >= 0 {
			got := written[c.mark : c.mark+i+len(text)]
			c.mark += i + len(text)
			return got
		}
		select {
		case <-changed:
		case <-timeout:
			c.t.Fatalf("no %q within %v; the front end wrote:\n%q\n(after %q)", text, waitTimeout, written[c.mark:], written[:c.mark])
		}
	}
}

// written returns what the front end wrote after the mark.
func (c *editConsole) written() string { return c.out.String()[c.mark:] }

// finish waits for the front end to end.
func (c *editConsole) finish() ended {
	c.t.Helper()
	select {
	case e := <-c.ended:
		return e
	case <-time.After(waitTimeout):
		c.t.Fatalf("the front end did not end within %v; it wrote %q", waitTimeout, c.written())
	}
	return ended{}
}

// Tab completes the name of a command, and the line that it leaves is run by Enter.
func TestEditorTabCompletesACommandName(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("stat\t")
	c.await("status")
	c.keys("\r")
	c.await("State: stopped (entry)")
}

// Tab completes an argument with what the completer says, which it is asked for with the
// command, the kind of the argument and what was typed; the line is run by Enter, and is
// what it was completed to.
func TestEditorTabCompletesAnArgument(t *testing.T) {
	var mu sync.Mutex
	var asked []cmdlang.ArgRequest
	completer := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, req)
		return []string{"twice"}
	})
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true, completer: completer})
	c.await(prompt)

	c.keys("break tw\t")
	c.await("break twice")
	c.keys("\r")
	c.await("Breakpoint 1 at main.b3:13 (twice)")

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []cmdlang.ArgRequest{{Command: "break", Kind: cmdlang.ArgLocation, Text: "tw", Prefix: "tw"}}, asked)
}

// The completer that the front end has when none is given asks the session: a function of
// the program, and a name that the stopped frame can use, are completed.
func TestEditorCompletesFromTheSessionByDefault(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("break wor\t")
	c.await("break worker")
	c.keys("\r")
	c.await("Breakpoint 1 at")
	c.await(prompt)

	c.keys("print twi\t")
	c.await("print twice")
}

// Several candidates complete what they have in common, and a second Tab lists them above
// the prompt, in columns, and leaves the line as it is.
func TestEditorSecondTabListsTheCandidates(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	// next, nexti and nexts have next in common: the first Tab completes it.
	c.keys("ne\t")
	c.await("next")
	require.NotContains(t, c.written(), "nexti", "the first Tab lists nothing")

	c.keys("\t")
	c.await("nexts\r\n")
	require.Regexp(t, regexp.MustCompile(`next\s+nexti\s+nexts\r\n`), c.out.String())

	// The line is what it was, and goes on: next 2 is two steps.
	c.keys(" 2\r")
	c.await("Step, ")
}

// When the candidates have nothing more in common than what was typed, the first Tab does
// nothing, and the second lists them.
func TestEditorTabListsWhenNothingCanBeCompleted(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("co\t")
	require.Eventually(t, func() bool { return strings.Contains(c.out.String(), "co") }, waitTimeout, time.Millisecond)
	before := len(c.out.String())
	c.keys("\t")
	c.await("coroutines\r\n")
	require.Regexp(t, regexp.MustCompile(`continue\s+coroutine\s+coroutines\r\n`), c.out.String()[before:])
}

// What the debuggee says is not put on the line, and is not listed, unless it is fit to be
// shown: the candidates with an escape sequence in them are not candidates.
func TestEditorCandidatesAreSanitized(t *testing.T) {
	completer := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		if strings.HasPrefix(req.Text, "evil") {
			return []string{"evil\x1b[31mred", "evil\ncase"}
		}
		return []string{"ab", "a\x1b[31mred", "a\x1b]0;title\x07", "ad"}
	})
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true, completer: completer})
	c.await(prompt)

	c.keys("print a\t\t")
	c.await("ab")
	c.await("ad")

	// A word that has only such candidates is not completed at all: the line is what was
	// typed, and nothing of the candidates is written.
	c.keys("\x15print evil\t\t\r") // Ctrl-U clears the line.
	c.await("Error: print")
	text := c.out.String()
	require.NotContains(t, text, "\x1b[31m")
	require.NotContains(t, text, "\x1b]0;")
	require.NotContains(t, text, "evilred")
	require.NotContains(t, text, "case")
}

// A list of more than fits is cut, and says how many are left.
func TestEditorListIsLimited(t *testing.T) {
	completer := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		var names []string
		for i := range 150 {
			names = append(names, fmt.Sprintf("name%03d", i))
		}
		return names
	})
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true, completer: completer})
	c.await(prompt)

	c.keys("print n\t") // name is what they have in common.
	c.await("print name")
	c.keys("\t")
	c.await("(50 more not shown)")
	require.NotContains(t, c.out.String(), "name100")
}

// An empty line repeats the last stepping command, as it does with any input, and the
// history is the lines of commands: the arrow up goes to the last one, which is not an
// empty line, and the answer to a question is not a line of it.
func TestEditorEmptyLineAndHistory(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("next\r")
	c.await("Step, <init> () at main.b3:5")
	c.await(prompt)
	c.keys("\r")
	c.await("Step, main () at main.b3:22")
	c.await(prompt)

	c.keys("\x1b[A") // Up.
	c.await("next")
	c.keys("\r")
	c.await("Step, main () at main.b3:23")
	c.await(prompt)

	c.keys("break 5\rdelete\r")
	c.await("(y or n) ")
	c.keys("y\r")
	c.await("Deleted")
	c.await(prompt)
	c.keys("\x1b[A")
	c.await("delete")
}

// Ctrl-C is a key at the prompt: with a program that runs it pauses it, as the signal
// does, and shows the key as a terminal does, and the line that was being typed is dropped.
func TestEditorCtrlCPausesTheProgram(t *testing.T) {
	d := startDebuggee(t, blockingProgram)
	c := startEditConsole(t, d, editOptions{forwardOutput: true})
	c.await(prompt)
	d.sess.WaitBlocked(1)
	require.Eventually(t, func() bool { return c.sess.State().Kind == client.StateRunning }, waitTimeout, time.Millisecond)

	c.keys("stat\x03")
	c.await("stat^C\r\n")
	c.await("Paused, main () at main.b3:4")
	c.await(prompt)
	require.Equal(t, 1, strings.Count(c.out.String(), "Paused"))

	// The line was not run, and the keys that follow Ctrl-C are the next line's.
	c.keys("status\r")
	c.await("State: stopped (pause)")
	d.sess.Unblock()
}

// Ctrl-C at the prompt, when the program does not run, ends the line without running it,
// and the prompt comes again: whatever follows it in the same keys is the next line.
func TestEditorCtrlCEndsTheLine(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("next\x03status\r")
	c.await("next^C\r\n")
	c.await(prompt)
	c.await("State: stopped (entry)")
	require.NotContains(t, c.out.String(), "Step")
	require.GreaterOrEqual(t, strings.Count(c.out.String(), prompt), 2, "the prompt again")
}

// Ctrl-D at the start of a line is the end of the input, and ends the line of the prompt.
func TestEditorCtrlDEndsTheInput(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("\x04")
	require.Equal(t, linemode.EndInput, c.finish().end)
	require.True(t, strings.HasSuffix(c.out.String(), prompt+"\r\n"), "%q", c.out.String())
}

// What the debuggee writes, and what happens to the program, while a line is being edited
// is written above it: the line is cleared, the text is written, and the prompt and the
// line are drawn again. A newline is the two characters that raw mode needs.
func TestEditorOutputDoesNotDisturbTheLine(t *testing.T) {
	d := startDebuggee(t, blockingProgram)
	c := startEditConsole(t, d, editOptions{forwardOutput: true})
	c.await(prompt)
	d.sess.WaitBlocked(1)
	require.Eventually(t, func() bool { return c.sess.State().Kind == client.StateRunning }, waitTimeout, time.Millisecond)

	c.keys("pri")
	c.await("pri")
	d.sess.Unblock() // The program writes done, and ends.
	c.await("Program exited with code 0\r\n")

	// The prompt and the line are on the screen again.
	require.Eventually(t, func() bool { return strings.HasSuffix(c.out.String(), prompt+"pri") }, waitTimeout, time.Millisecond)
	text := c.out.String()
	require.Contains(t, text, "done\r\n")
	require.NotRegexp(t, regexp.MustCompile(`[^\r]\n`), text, "every newline is two characters in raw mode")
}

// The terminal is raw only while a line is read. While a command waits for the program it
// is as it was, which is what makes Ctrl-C the signal that the front end is given, and it
// is as it was when the front end ends.
func TestEditorTerminalIsRawOnlyAtThePrompt(t *testing.T) {
	d := startDebuggee(t, blockingProgram)
	tty := &fakeTTY{}
	c := startEditConsole(t, d, editOptions{stopOnEntry: true, forwardOutput: true, tty: tty})
	c.await(prompt)
	require.True(t, tty.isRaw(), "at the prompt")

	c.keys("continue\r")
	d.sess.WaitBlocked(1)
	require.Eventually(t, func() bool { return c.sess.State().Kind == client.StateRunning }, waitTimeout, time.Millisecond)
	require.Eventually(t, func() bool { return !tty.isRaw() }, waitTimeout, time.Millisecond, "while a command waits")

	c.interrupts <- os.Interrupt // What Ctrl-C is now.
	c.await("Paused, main () at main.b3:4")
	c.await(prompt)
	require.Eventually(t, tty.isRaw, waitTimeout, time.Millisecond, "at the next prompt")

	c.keys("\x04")
	require.Equal(t, linemode.EndInput, c.finish().end)
	require.False(t, tty.isRaw())
	entered, restored := tty.counts()
	require.Equal(t, entered, restored)
	require.Equal(t, 2, entered)
	d.sess.Unblock()
}

// The terminal is put back as it was when the front end ends for any reason, also the end
// of its context, which is how a signal ends it, while a line is being read.
func TestEditorTerminalIsRestoredWhenTheContextEnds(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	tty := &fakeTTY{}
	c := startEditConsole(t, d, editOptions{stopOnEntry: true, tty: tty})
	c.await(prompt)
	require.True(t, tty.isRaw())

	c.cancel()
	require.ErrorIs(t, c.finish().err, context.Canceled)
	require.False(t, tty.isRaw())
}

// What a terminal that was not raw sends for Enter, a line feed, is Enter too: it is what
// was typed ahead while a command ran, and the line that follows a carriage return is not
// an empty one.
func TestEditorLineFeedIsEnter(t *testing.T) {
	d := startDebuggee(t, transcriptProgram)
	c := startEditConsole(t, d, editOptions{stopOnEntry: true})
	c.await(prompt)

	c.keys("next\r\n")
	c.await("Step, <init> () at main.b3:5")
	c.await(prompt)
	c.keys("status\r") // What would have repeated next has been run by now.
	c.await("State: stopped (step)")
	require.Equal(t, 1, strings.Count(c.out.String(), "Step,"), "the line feed after the carriage return is not a second Enter")
	c.await(prompt)

	c.keys("next\n")
	c.await("Step, main () at main.b3:22")
}
