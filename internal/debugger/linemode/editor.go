package linemode

import (
	"errors"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"golang.org/x/term"
)

// TTY is the terminal that the input and the output of the front end are, as the line
// editor needs to change it. cmd/bag3l gives the real one, and a test gives none: it sends
// the keys as a terminal in raw mode does.
type TTY interface {
	// MakeRaw puts the terminal in raw mode, in which the editor reads each key as it is
	// typed and writes the line itself: nothing is echoed, a line is not ended by the
	// terminal, and Ctrl-C is the byte 3 and not a signal. It returns the function that puts
	// the terminal back as it was, which may be called more than once.
	MakeRaw() (restore func() error, err error)

	// Size returns the width and the height of the terminal, in characters.
	Size() (width, height int, err error)
}

// History is where the lines that the user typed are kept from one run of the debugger to the next
// (cmd/bag3l gives the file that spec 14.1 describes). The editor starts its own history with the
// lines that Lines returns, and passes on each line that it adds to its own, which is the line
// of a command that was typed: not an answer to a question, not a blank line, not a repeat of the
// line before.
type History interface {
	// Lines returns the lines that were typed before, the oldest first.
	Lines() []string

	// Add keeps a line that was typed. It does not fail the editor: what cannot be kept is the
	// History's to tell.
	Add(line string)
}

// This file is the line editor of line mode (spec 15: Tab completes). It is
// golang.org/x/term's Terminal over the input and the output, which edits the line, keeps
// a history, and calls the completion for the key that the user typed; what this file adds
// is what the front end needs of it.
//
// The terminal is raw only while a line is read (enter and leave), and not while a command
// waits for the program: the terminal then is as the user had it, Ctrl-C is the signal that
// Config.Interrupts delivers, and what the program writes does not need the editor to
// write it. A debuggee that is stopped, or exits, and writes while a line is being edited
// has its text written through the Terminal, which clears the line, writes the text, and
// draws the prompt and the line again.

// errInterrupt is what the reader of the keys returns, in place of the key, for Ctrl-C:
// the line that was being edited is not read.
var errInterrupt = errors.New("interrupted")

// editor reads the commands that a person types. See the comment above for how it is used:
// enter, one read (a goroutine that calls read), leave; Write is the output of the front
// end for as long as it exists.
type editor struct {
	out       io.Writer
	tty       TTY // May be nil.
	completer cmdlang.ArgCompleter
	keys      *keyReader
	hist      *history

	mu      sync.Mutex
	term    *term.Terminal
	restore func() error // Puts the terminal back as it was: nil if it is not raw.

	// The fields below are set by enter, which no read overlaps, and are the read's.
	width  int      // The width of the terminal.
	answer bool     // The line is the answer to a question: it is not completed, and not kept.
	tab    tabState // What the last Tab did.
}

// newEditor returns an editor that reads keys from in and writes to out. Its history starts with the
// lines of keep, which may be nil: the history is that of the editor alone then.
func newEditor(in io.Reader, out io.Writer, tty TTY, completer cmdlang.ArgCompleter, keep History) *editor {
	e := &editor{out: &syncWriter{w: out}, tty: tty, completer: completer, keys: &keyReader{in: in}, hist: newHistory(keep), width: 80}
	e.term = e.newTerminal()
	return e
}

// syncWriter makes the writes of the terminals, and the ones that the editor makes when it
// replaces one, never two at once, as the output of the front end is to be written.
type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// newTerminal returns a terminal that reads what the key reader gives and writes to the
// output, with the history and the completion of the editor.
func (e *editor) newTerminal() *term.Terminal {
	t := term.NewTerminal(struct {
		io.Reader
		io.Writer
	}{e.keys, e.out}, "")
	t.History = e.hist
	t.AutoCompleteCallback = e.complete
	return t
}

func (e *editor) terminal() *term.Terminal {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.term
}

// Write writes text to the output. While the terminal is raw it goes through the
// Terminal: if a line is being edited it is cleared first, and the prompt and the line are
// drawn again after the text, which is to end with a newline, and a newline is written as a
// raw terminal needs it. Otherwise (a command waits for the program, as it would without the
// editor) the text is written as it is, and what the output shows is what it shows without
// the editor. An editor that has no terminal to change (see TTY) is always raw.
func (e *editor) Write(text []byte) (int, error) {
	e.mu.Lock()
	t, raw := e.term, e.restore != nil || e.tty == nil
	e.mu.Unlock()
	if !raw {
		return e.out.Write(text)
	}
	return t.Write(text)
}

// enter makes the terminal ready for a line: raw, if the editor has a terminal to change,
// of the size that it has now, with the prompt. answer says that the line is the answer to
// a question. It is called when no read is in progress.
func (e *editor) enter(prompt string, answer bool) error {
	if e.tty != nil {
		restore, err := e.tty.MakeRaw()
		if err != nil {
			return err
		}
		e.mu.Lock()
		e.restore = restore
		e.mu.Unlock()

		width, height, err := e.tty.Size()
		if err == nil && width > 0 {
			e.width = width
			_ = e.terminal().SetSize(width, height)
		}
	}
	e.terminal().SetPrompt(prompt)
	e.answer = answer
	e.hist.off = answer
	e.tab = tabState{}
	return nil
}

// leave puts the terminal back as it was before enter. It does nothing if it was done.
func (e *editor) leave() {
	e.mu.Lock()
	restore := e.restore
	e.restore = nil
	e.mu.Unlock()
	if restore != nil {
		_ = restore()
	}
}

// read reads the line that enter made ready, and blocks until a line is typed, or the
// input ends, or Ctrl-C ends the line. It is called by one goroutine at a time.
func (e *editor) read() inputLine {
	line, err := e.terminal().ReadLine()
	switch {
	case errors.Is(err, errInterrupt):
		e.restart("^C\r\n") // The line is on the screen as it was typed: it is ended as the terminal ends a line.
		return inputLine{interrupted: true}
	case err != nil:
		e.restart("") // The end of the input (Ctrl-D, at the start of a line), or a failure of it.
		return inputLine{err: err}
	}
	return inputLine{text: line}
}

// putBackOnPanic is deferred by the code that runs on a goroutine of its own while the
// terminal is raw: a panic ends the process, and no deferred call of another goroutine
// runs, so nothing else would put the terminal back as it was. It does, and the panic goes
// on.
func (e *editor) putBackOnPanic() {
	r := recover()
	if r != nil {
		e.leave()
		panic(r)
	}
}

// restart replaces the terminal, whose state is not one to go on from after ReadLine
// returned an error (it keeps the line that was being edited, and where the cursor is on
// the screen), and writes what ends the line on the screen.
func (e *editor) restart(end string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.term = e.newTerminal()
	if end != "" {
		_, _ = io.WriteString(e.out, end)
	}
}

// keyReader is the input of the terminal. It makes Ctrl-C the error errInterrupt, which
// ends ReadLine (the Terminal would take it for the end of the input, as it does Ctrl-D),
// and a line feed that a terminal that is not in raw mode sends for Enter the same key as
// the one that it sends when it is (typed ahead while a command ran).
type keyReader struct {
	in  io.Reader
	buf [256]byte

	pending   []byte // Bytes that are translated, and not yet returned.
	later     []byte // Bytes read after a Ctrl-C, which are translated when the Ctrl-C has been returned.
	interrupt bool   // The Read that follows the bytes of pending returns errInterrupt.
	afterCR   bool   // The last byte was a carriage return.
}

// endKey is the key that moves the cursor to the end of the line, which the terminal gets
// before the error that ends the line: ReadLine leaves it where the cursor is, and the
// text that follows the line is written after it.
const endKey = 5

func (k *keyReader) Read(p []byte) (int, error) {
	for len(k.pending) == 0 {
		if k.interrupt {
			k.interrupt = false
			return 0, errInterrupt
		}
		chunk := k.later
		k.later = nil
		if len(chunk) == 0 {
			n, err := k.in.Read(k.buf[:])
			if n == 0 {
				return 0, err
			}
			chunk = k.buf[:n]
		}
		k.translate(chunk)
	}
	n := copy(p, k.pending)
	k.pending = k.pending[n:]
	return n, nil
}

// translate puts the bytes of chunk in pending, up to the first Ctrl-C.
func (k *keyReader) translate(chunk []byte) {
	k.pending = k.pending[:0]
	for i, b := range chunk {
		switch {
		case b == 3: // Ctrl-C.
			k.pending = append(k.pending, endKey)
			k.interrupt = true
			k.later = chunk[i+1:]
			return
		case b == '\n' && !k.afterCR: // Enter, as the terminal sends it when it is not raw.
			k.pending = append(k.pending, '\r')
		case b == '\n':
		default:
			k.pending = append(k.pending, b)
		}
		k.afterCR = b == '\r'
	}
}

// maxHistory is how many lines the history keeps.
const maxHistory = 1000

// history is the lines that the arrow keys go through, the most recent first (the
// interface of term.Terminal). It leaves out the blank lines, the line that is the same
// as the one before, and, when off, what answers a question. What it keeps it hands to keep
// as well, if there is one, so that the next run of the debugger has it.
type history struct {
	entries []string
	off     bool
	keep    History // Nil: the history is not kept after the editor.
}

// newHistory returns a history that starts with the lines of keep, the oldest of which are
// dropped if there are more than the history keeps.
func newHistory(keep History) *history {
	h := &history{keep: keep}
	if keep != nil {
		lines := keep.Lines()
		for i := len(lines) - 1; i >= 0 && len(h.entries) < maxHistory; i-- {
			h.entries = append(h.entries, lines[i])
		}
	}
	return h
}

func (h *history) Add(entry string) {
	if h.off || strings.TrimSpace(entry) == "" || (len(h.entries) > 0 && h.entries[0] == entry) {
		return
	}
	h.entries = slices.Insert(h.entries, 0, entry)
	if len(h.entries) > maxHistory {
		h.entries = h.entries[:maxHistory]
	}
	if h.keep != nil {
		h.keep.Add(entry)
	}
}

func (h *history) Len() int { return len(h.entries) }

func (h *history) At(i int) string { return h.entries[i] }
