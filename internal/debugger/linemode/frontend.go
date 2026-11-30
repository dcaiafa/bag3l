package linemode

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// Config is the input to New. It is not retained.
type Config struct {
	// Session is the debugging session, and Executor runs the commands against it. Both
	// are required, and the front end closes neither.
	Session  *client.Session
	Executor *cmds.Executor

	// In is where the commands are read from, a line at a time. Nil is an input that
	// ends at once.
	In io.Reader

	// Out is where everything is written: the answers of the commands, the errors, the
	// stops, and what the debuggee writes. Required. It is written to by more than one
	// goroutine, but never by two at once.
	Out io.Writer

	// InputIsTerminal says that a person types the commands. A command that asks for
	// consent (delete without ids, quit) asks only then: from any other input, the answer
	// is yes.
	InputIsTerminal bool

	// OutputIsTerminal says that Out is a terminal. What the debuggee writes is shown as
	// it is then, and with each line prefixed out| or err| otherwise (spec 17).
	OutputIsTerminal bool

	// Prompt is written before each command is read, such as "(b3db) ". Nothing is
	// written if it is empty.
	Prompt string

	// Interrupts delivers Ctrl-C (os/signal.Notify gives such a channel; a test sends on
	// one). It is Ctrl-C while a command waits for the program, or while the program
	// runs: the wait ends and the program is paused (spec 14). Nil: no Ctrl-C. At the
	// prompt of the line editor (see TTY) Ctrl-C is a key and not a signal, and means the
	// same.
	Interrupts <-chan os.Signal

	// TTY is the terminal that In and Out are, when the line editor reads the commands,
	// which it does if the input and the output are terminals (InputIsTerminal and
	// OutputIsTerminal) and there is a Prompt: Tab completes, the arrow keys edit the line
	// and go through the lines typed before, and the text that the debuggee writes does not
	// disturb the line. The editor puts the terminal in raw mode through TTY while it reads
	// a line, and only then. Nil is for an input that is not a real terminal, as in a test:
	// the editor reads the keys from In as they are, and changes nothing.
	TTY TTY

	// Completer completes the arguments of the commands that only the session knows (the
	// editor's Tab): the locations, the expressions, the files. Nil is the completer that
	// asks the session, cmds.NewCompleter(Executor, 0). It is only for the editor.
	Completer cmdlang.ArgCompleter

	// History keeps the lines that are typed at the editor between runs of the debugger: the
	// editor starts with its lines and adds to it. Nil is a history that lasts as long as the
	// front end. It is only for the editor.
	History History

	// JSON makes the front end write what it shows as JSON objects, one on each line, and
	// nothing else (spec 17.1): no prompt, and no question to answer, whatever the input is.
	// OutputIsTerminal and Prompt are not looked at.
	JSON bool

	// Settle, if it is set, is called before the front end shows a stop, the exit, or
	// what happens to a coroutine, with the context of the command. It returns when the
	// output of the debuggee that was written before has been passed to DebuggeeOutput, or
	// after a short while if that does not happen: the code that captures the output of a
	// debuggee reads it apart from the session's notifications, and a stop that is made
	// known by the debuggee after it wrote could be shown before what it wrote.
	Settle func(ctx context.Context)
}

// End says why Run ended.
type End int

const (
	// EndInput: the input ended. Attach mode detaches then, and launch mode ends the
	// debuggee (bag3l --debug), also after the scripts of --init and --exec, whose commands
	// were run before the input was read.
	EndInput End = iota + 1

	// EndQuit: the user quit. The executor did what quitting is for the debuggee.
	EndQuit
)

// Frontend is line mode: it reads commands, runs them, and shows what happens, whether
// a command caused it or not. Create it with New, and see the package documentation.
type Frontend struct {
	sess       *client.Session
	ex         *cmds.Executor
	in         io.Reader
	prompt     string
	inTerm     bool
	interrupts <-chan os.Signal
	settleOut  func(ctx context.Context)

	// ed reads the commands, in place of the reader of the input, when a person types them
	// at a terminal: nil otherwise. It writes, too (out is it).
	ed *editor

	// The fields below are the ones of the goroutine that runs the commands (Run, AwaitStop
	// and RunScript, which are not used at the same time).
	sub      *client.Subscription // Nil once the session has ended it.
	lines    chan inputLine
	stop     chan struct{} // Closed when Run returns: the reader of the input ends.
	inputErr error         // What ended the input: it ends it for every later question as well.
	waiting  bool          // A command that waits for the program is running...
	held     []client.Notification
	last     *cmdlang.Command // ...the last command that an empty line repeats...
	depth    int              // ...the nesting of source...
	quit     bool             // ...whether a command quit...
	quitRes  cmds.Quit        // ...and what it did to the debuggee.
	quitting bool             // The command that runs is quit: the end of the program is what it asks for, and no news.

	slowNoticed bool // The user was told that a watchpoint slows the program, and one has been active since.

	// mu guards what is written, and the state of the writing: everything below.
	mu         sync.Mutex
	out        io.Writer
	rend       renderer
	prompting  bool // The prompt is on the screen, and a command is being read.
	promptText string
}

// New returns a front end for the session. It subscribes to the session at once, so that
// nothing that happens after New returns is missed: call it before Session.Start.
func New(cfg Config) (*Frontend, error) {
	switch {
	case cfg.Session == nil:
		return nil, errors.New("linemode: a front end needs a session")
	case cfg.Executor == nil:
		return nil, errors.New("linemode: a front end needs an executor")
	case cfg.Out == nil:
		return nil, errors.New("linemode: a front end needs an output")
	}
	in := cfg.In
	if in == nil {
		in = strings.NewReader("")
	}
	f := &Frontend{
		sess:       cfg.Session,
		ex:         cfg.Executor,
		in:         in,
		prompt:     cfg.Prompt,
		inTerm:     cfg.InputIsTerminal,
		interrupts: cfg.Interrupts,
		settleOut:  cfg.Settle,
		sub:        cfg.Session.Subscribe(),
		lines:      make(chan inputLine),
		stop:       make(chan struct{}),
		out:        cfg.Out,
		rend:       &textRenderer{terminal: cfg.OutputIsTerminal},
	}
	if cfg.JSON {
		f.prompt, f.inTerm, f.rend = "", false, &jsonRenderer{}
	}
	if f.inTerm && cfg.OutputIsTerminal && f.prompt != "" {
		completer := cfg.Completer
		if completer == nil {
			completer = cmds.NewCompleter(cfg.Executor, 0)
		}
		f.ed = newEditor(in, cfg.Out, cfg.TTY, completer, cfg.History)
		f.out = f.ed
	}
	return f, nil
}

// Close ends the subscription to the session, which the session's own Close does as well,
// and ends the line of the output of the debuggee that has no end yet.
func (f *Frontend) Close() {
	if f.sub != nil {
		f.sub.Unsubscribe()
	}
	f.emit(func(r renderer) string { return r.endLine() })
}

// settle has the output of the debuggee that was written so far delivered, so that it is
// shown before what is about to be.
func (f *Frontend) settle(ctx context.Context) {
	if f.settleOut != nil {
		f.settleOut(ctx)
	}
}

// show shows news that comes after the output of the debuggee that was written before it.
func (f *Frontend) show(ctx context.Context, render func(r renderer) string) {
	f.settle(ctx)
	f.emit(render)
}

// QuitResult returns the answer of the quit command that ended Run (EndQuit), which says
// what the executor did to the debuggee: Killed, if it was alive and was told to end.
// Launch mode needs it for its exit status, since a program that quit ended and one that
// had ended before look the same a moment later. It is for the goroutine that called Run,
// after it returned.
func (f *Frontend) QuitResult() cmds.Quit { return f.quitRes }

// DebuggeeOutput shows what the debuggee wrote: category is "stdout" or "stderr", or
// "console" for a notice of the debuggee, and the text is not necessarily whole lines.
// The output events of the session are shown the same way. It is for the code that
// captures the output of a debuggee that it launched (bag3l --debug), and is safe to call
// from any goroutine.
func (f *Frontend) DebuggeeOutput(category, text string) {
	f.emit(func(r renderer) string { return r.output(category, text) })
}

// emit writes what render makes of the renderer. A line that has the prompt on it is
// left first, and the prompt is written again after the text, as a front end that
// shows what happens while the user is asked for a command must. The editor does that
// itself, for the line that it has too, and needs the text to end its line.
func (f *Frontend) emit(render func(r renderer) string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ed != nil {
		defer f.ed.putBackOnPanic() // The goroutines of the debuggee's output come here.
	}
	text := render(f.rend)
	if text == "" {
		return
	}
	if f.prompting {
		if f.ed != nil {
			text += f.rend.endLine()
		} else {
			text = "\n" + text + f.rend.endLine() + f.promptText
		}
	}
	_, _ = io.WriteString(f.out, text)
}

// say shows a message of the front end.
func (f *Frontend) say(text string) {
	f.emit(func(r renderer) string { return r.notice(text) })
}

// setPrompt shows the prompt, which a command is read after, and ends it if it is empty.
func (f *Frontend) setPrompt(prompt string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prompting, f.promptText = prompt != "", prompt
	if prompt != "" {
		_, _ = io.WriteString(f.out, f.rend.endLine()+prompt)
	}
}

// inputLine is a line of the input, without its end, or the error that ended it, or the
// Ctrl-C that was typed to the editor, which ended the line that was being edited.
type inputLine struct {
	text        string
	err         error
	interrupted bool
}

// readInput reads the lines of the input and hands them over, until the input ends or Run
// does. It is a goroutine that Run does not wait for: it may be in a read that only the
// input ending can end.
func (f *Frontend) readInput() {
	r := bufio.NewReader(f.in)
	for {
		text, err := r.ReadString('\n')
		if text != "" && !f.deliver(inputLine{text: strings.TrimRight(text, "\r\n")}) {
			return
		}
		if err != nil {
			f.deliver(inputLine{err: err})
			return
		}
	}
}

func (f *Frontend) deliver(l inputLine) bool {
	select {
	case f.lines <- l:
		return true
	case <-f.stop:
		return false
	}
}

// showPrompt shows the prompt and starts the read of a line, which arrives on f.lines.
// With the editor the terminal is made raw, and a goroutine reads the one line, and
// hidePrompt puts the terminal back; without, the goroutine that Run started reads them all.
func (f *Frontend) showPrompt(prompt string, answer bool) error {
	if f.ed == nil {
		f.setPrompt(prompt)
		return nil
	}
	f.mu.Lock()
	f.prompting, f.promptText = true, prompt
	end := f.rend.endLine() // The line that the debuggee left unended, which the prompt starts after.
	if end != "" {
		_, _ = io.WriteString(f.out, end)
	}
	f.mu.Unlock()

	err := f.ed.enter(prompt, answer)
	if err != nil {
		f.hidePrompt()
		return err
	}
	go f.readEdited()
	return nil
}

// hidePrompt is the end of showPrompt: nothing waits for a line.
func (f *Frontend) hidePrompt() {
	if f.ed == nil {
		f.setPrompt("")
		return
	}
	f.mu.Lock()
	f.prompting = false
	f.mu.Unlock()
	f.ed.leave()
}

// readEdited reads one line with the editor, and hands it over.
func (f *Frontend) readEdited() {
	defer f.ed.putBackOnPanic()
	f.deliver(f.ed.read())
}

// Run reads commands and runs them, until the user quits (EndQuit) or the input ends
// (EndInput), and returns the error if the context ends first or the input fails. What
// happens meanwhile is shown as it happens, without waiting for a command. Run is called
// at most once. It starts a goroutine that reads In, which ends when In does: a caller
// that cannot wait for that closes In.
func (f *Frontend) Run(ctx context.Context) (End, error) {
	defer close(f.stop)
	if f.ed == nil {
		go f.readInput()
	}
	for !f.quit {
		line, err := f.nextLine(ctx, f.prompt, false)
		if errors.Is(err, io.EOF) {
			if f.prompt != "" { // The end of the input is not echoed: the prompt is left on its line.
				f.emit(func(renderer) string { return "\n" })
			}
			return EndInput, nil
		}
		if err != nil {
			return 0, err
		}
		f.command(ctx, line)
	}
	return EndQuit, nil
}

// nextLine shows the prompt and waits for a line of the input, showing what happens
// meanwhile. answer says that the line answers a question, which the editor does not
// complete or keep.
func (f *Frontend) nextLine(ctx context.Context, prompt string, answer bool) (string, error) {
	if f.inputErr != nil {
		return "", f.inputErr
	}
	err := f.showPrompt(prompt, answer)
	if err != nil {
		return "", err
	}
	defer f.hidePrompt()
	for {
		select {
		case l := <-f.lines:
			if l.interrupted {
				// Ctrl-C was typed to the editor, which ended the line. It means what the
				// signal means, with the terminal as it is when a command runs.
				f.hidePrompt()
				f.interrupted(ctx)
				err = f.showPrompt(prompt, answer)
				if err != nil {
					return "", err
				}
				continue
			}
			f.inputErr = l.err
			return l.text, l.err
		case n, ok := <-f.notes():
			if !ok {
				f.notesEnded()
				continue
			}
			f.handle(ctx, n)
		case <-f.interrupts:
			f.interrupted(ctx)
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// command runs a line that was typed: an empty one repeats the last stepping command
// or list (spec 15).
func (f *Frontend) command(ctx context.Context, line string) {
	cmd, err := cmdlang.ParseLine(line)
	if err != nil {
		f.emit(func(r renderer) string { return r.failure("", err) })
		return
	}
	repeated := cmd == nil
	if repeated {
		if strings.TrimSpace(line) != "" || f.last == nil {
			return // A comment, or nothing to repeat.
		}
		cmd = f.last
	}
	spec, ok := cmdlang.Lookup(cmd.Name)
	if ok && spec.Repeatable {
		f.last = cmd
	}
	if repeated && cmd.Name == "list" {
		// The repeat of list goes on where the last one ended, whatever that was about.
		cmd = &cmdlang.Command{Name: "list", Args: cmdlang.ListArgs{}, Raw: "list"}
	}
	_ = f.run(ctx, cmd, false, "")
}

// ScriptError is the error of RunScript: the command that failed, and why. Its error has
// been shown already.
type ScriptError struct {
	Name string // What the script is called: a file, or "--exec".
	Line int
	Err  error
}

func (e *ScriptError) Error() string { return fmt.Sprintf("%s:%d: %v", e.Name, e.Line, e.Err) }
func (e *ScriptError) Unwrap() error { return e.Err }

// RunScript runs the commands of text, which are separated by newlines and by ";" (spec
// 15), as if they had been typed, but with no confirmation asked for. A command that
// fails is shown as an error, and ends the script with a *ScriptError, unless it starts
// with "-". name is what the script is called in the messages. It ends at a quit
// command, with no error; Run then returns at once.
func (f *Frontend) RunScript(ctx context.Context, name, text string) error {
	for _, sc := range cmdlang.ParseScript(text) {
		if f.quit {
			return nil
		}
		where := fmt.Sprintf("%s:%d: ", name, sc.Line)
		var err error
		if sc.Err != nil {
			err = sc.Err
			f.emit(func(r renderer) string { return r.failure(where, err) })
		} else {
			err = f.run(ctx, sc.Command, true, where)
		}
		if err != nil && !sc.IgnoreFailure {
			return &ScriptError{Name: name, Line: sc.Line, Err: err}
		}
	}
	return nil
}

// maxScriptDepth is how deep source commands nest: a file that sources itself ends.
const maxScriptDepth = 16

// source runs the commands of a file.
func (f *Frontend) source(ctx context.Context, file string) error {
	if f.depth >= maxScriptDepth {
		return fmt.Errorf("source %s: scripts are nested more than %d deep", file, maxScriptDepth)
	}
	text, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	f.depth++
	defer func() { f.depth-- }()
	return f.RunScript(ctx, file, string(text))
}

// AwaitStop waits until the program has stopped, exited or been disconnected, and shows
// it. It is for after Session.Start, when the debuggee was asked to stop at the entry:
// the commands that need a stop fail until it has. The caller says whether to wait, since
// a program that is running already does not stop: the debuggee's status says whether the
// program has started (dapwire.StateWaiting). Ctrl-C ends the wait by pausing the program.
func (f *Frontend) AwaitStop(ctx context.Context) error {
	for {
		select {
		case n, ok := <-f.notes():
			if !ok {
				err := f.notesEnded()
				if err != nil {
					return err
				}
				continue
			}
			if f.handle(ctx, n) {
				return nil
			}
		case <-f.interrupts:
			f.interrupted(ctx)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
