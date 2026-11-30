package tui

import (
	"context"
	"errors"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// Env is what a pane has of the root model, given to its PaneFactory: the session and the executor
// to ask, the theme to draw with, what the application was made with (PromptText, Launched, History,
// InlineValues), which panes are on the screen (Visible), the requests that cost time (Async, Call), and
// the requests to
// the rest of the screen (Prompt, PromptWith, Flash, Echo, Exec, ExecConfirmed, Goto, Focus,
// EditLine), each of which is a command for the pane to return, but for Prompt, PromptWith and Focus,
// which the root carries out itself, before the next message, and which return no command: they
// change where the keys go, and the keys that come behind the one that asked must go there. All of it
// is for the goroutine of the program, which is the one that runs Update, Handle and View: the
// commands that Env returns are what runs elsewhere.
type Env struct {
	session  Session
	executor Executor
	theme    *Theme

	// What the application was made with (Config), and where the panes are: the root gives visible.
	prompt       string
	launched     bool
	history      History // Nil if the lines typed at the console are not kept between runs.
	inlineValues bool
	visible      func(PaneID) bool

	// life is the context of the life of the application: App.Close cancels it, and every request
	// is made under it, so that nothing that a pane asked for outlives the program.
	life    context.Context
	endLife context.CancelFunc

	// The epoch is the generation of the state that the panes show: it moves when the program
	// resumes, stops, exits, or the connection ends, when another coroutine or frame is selected,
	// and when the panes have to read it all again. A request is tagged with the epoch it was made
	// in, and its answer is dropped if the epoch has moved. ctx, which is under life, is cancelled
	// when it does, so that the work for a state that is gone can end.
	epoch  uint64
	ctx    context.Context
	cancel context.CancelFunc

	outstanding atomic.Int64
	asyncs      atomic.Int64 // Of outstanding, the ones that were made with Async.
	dropped     atomic.Int64

	// requests are the messages that panes asked the root to carry out at once (ask), in the order that
	// they asked, until the root does (App.applyRequests). Only the goroutine of the program uses it.
	requests []tea.Msg
}

func newEnv(s Session, e Executor, th *Theme, prompt string, launched bool, history History) *Env {
	env := &Env{session: s, executor: e, theme: th, prompt: SanitizeText(prompt), launched: launched, history: history}
	env.life, env.endLife = context.WithCancel(context.Background())
	env.ctx, env.cancel = context.WithCancel(env.life)
	return env
}

// Session returns the debugging session. What it holds is the debuggee's text: sanitize it.
func (e *Env) Session() Session { return e.session }

// Executor returns the executor of the commands of the command language.
func (e *Env) Executor() Executor { return e.executor }

// Theme returns the paints to draw with.
func (e *Env) Theme() *Theme { return e.theme }

// PromptText returns the label of the console line in the Command state, which is Config.Prompt
// (DefaultPrompt if it was empty): what the console writes before a command that it echoes.
func (e *Env) PromptText() string { return e.prompt }

// Launched says that the debugger started the debuggee (Config.Launched) and did not attach to it:
// only then is there a standard input that it can write to (spec 14, launch-mode extras).
func (e *Env) Launched() bool { return e.launched }

// History returns where the lines typed at the console are kept between runs (Config.History), or nil
// if they are not.
func (e *Env) History() History { return e.history }

// InlineValues says that the application was made to show the inline values of the Source pane from the start
// (Config.InlineValues). The pane keeps its own state after that: the key of ActInlineValues changes it.
func (e *Env) InlineValues() bool { return e.inlineValues }

// Visible reports whether a pane is drawn now: it is the front of a slot of the layout at this size
// of the terminal, which no zoom covers. A pane is told about itself with AreaMsg, when that changes;
// this is how it asks about another, whose content it would not repeat: the console leaves out the
// display expressions of a stop while the Watch pane, which shows them, is on the screen.
func (e *Env) Visible(pane PaneID) bool {
	return e.visible != nil && e.visible(pane)
}

// Epoch returns the current stop epoch, which starts at 0 and only grows.
func (e *Env) Epoch() uint64 { return e.epoch }

// Outstanding returns the number of requests made with Async and Call whose answers the root has
// not handled yet: in flight, or waiting for the program to take them. Zero means that the
// interface is quiescent, which is what a test waits for. A request is counted when Async or Call
// makes it, and not when its command runs, so that a test sees one whose command has not started
// yet (Bubble Tea starts it after Update returns): return every command that they make, since one
// that is made and not returned is never answered, and the test that waits for it fails. It is
// safe to call from any goroutine.
func (e *Env) Outstanding() int64 { return e.outstanding.Load() }

// StaleDropped returns how many answers the root has dropped because the state that they were about
// is gone (the epoch moved).
func (e *Env) StaleDropped() int64 { return e.dropped.Load() }

// bump starts a new epoch, and cancels the context of the requests of the one before.
func (e *Env) bump() {
	e.cancel()
	e.epoch++
	e.ctx, e.cancel = context.WithCancel(e.life)
}

// cancelAsync ends the requests made with Async that are in flight, which is what Ctrl-C does at a
// stop: their contexts are cancelled, and the epoch stays, so that their answers, which have the
// cancellation as their error, are delivered, and so are those of the requests that come after.
// It reports whether there were any.
func (e *Env) cancelAsync() bool {
	pending := e.asyncs.Load() > 0
	e.cancel()
	e.ctx, e.cancel = context.WithCancel(e.life)
	return pending
}

// end ends the life of the application: every request that is in flight is cancelled.
func (e *Env) end() { e.endLife() }

// Async returns a command that runs fn and delivers its result to the pane, as a ResponseMsg with
// the tag, unless the state that it was about is gone: the epoch is that of the moment of the call,
// so call Async from Update or Handle, on the goroutine of the program, and the answer is about the
// state that the user was looking at. fn runs on another goroutine, and its context is cancelled when
// the epoch moves (the program ran, the selection changed, the panes resynchronized), and it should
// return when it is: the answer is dropped anyway, and an error that is the cancellation never
// shows. It is cancelled by Ctrl-C too, at a stop (the user ends an evaluation that takes too
// long): then the epoch stays, and the answer is delivered with an error that wraps
// context.Canceled, which the pane shows as "cancelled". A pane that counts its requests, to show
// that it waits, counts each answer that it gets, and starts again when the epoch moves (see Epoch,
// and the messages that move it in the documentation of Pane): the answers of the epochs before are
// not delivered.
func (e *Env) Async(pane PaneID, tag any, fn func(ctx context.Context) (any, error)) tea.Cmd {
	epoch, ctx := e.epoch, e.ctx
	return e.request(pane, tag, epoch, ctx, false, fn)
}

// Call is Async for what is not about a stop: the breakpoints, the watch expressions, a stdin
// line. Its answer is never stale, and its context is not cancelled by the program running, nor by
// Ctrl-C: only by the end of the application (App.Close).
func (e *Env) Call(pane PaneID, tag any, fn func(ctx context.Context) (any, error)) tea.Cmd {
	return e.request(pane, tag, e.epoch, e.life, true, fn)
}

func (e *Env) request(pane PaneID, tag any, epoch uint64, ctx context.Context, sticky bool, fn func(ctx context.Context) (any, error)) tea.Cmd {
	e.outstanding.Add(1)
	if !sticky {
		e.asyncs.Add(1)
	}
	return func() tea.Msg {
		v, err := fn(ctx)
		return ResponseMsg{Pane: pane, Tag: tag, Epoch: epoch, Value: v, Err: err, sticky: sticky, from: e}
	}
}

// answered takes an answer off the count of the requests that wait.
func (e *Env) answered(m ResponseMsg) {
	e.outstanding.Add(-1)
	if !m.sticky {
		e.asyncs.Add(-1)
	}
}

// accept says whether the answer is to be delivered to its pane: it is if it was made in this epoch
// and is not the answer of the session that the stop is gone (client.ErrStale), or if it is
// the answer of a Call.
func (e *Env) accept(m ResponseMsg) bool {
	if m.sticky {
		return true
	}
	if m.Epoch != e.epoch || errors.Is(m.Err, client.ErrStale) {
		e.dropped.Add(1)
		return false
	}
	return true
}

// The requests to the root, as commands that make the messages of messages.go.

func message(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// ask records a request that the root carries out when the message that the pane is handling is done,
// before it handles the next one (App.applyRequests). It is for the requests that change where the keys
// go (a prompt, the focus): the message of a command is delivered behind the keys that the program read
// from the terminal already, and the keys that were typed behind the one that asked, in the same burst,
// would be handled as if it had asked for nothing.
func (e *Env) ask(msg tea.Msg) { e.requests = append(e.requests, msg) }

// Prompt asks for a one-shot prompt on the console line, with the label and the text to start
// from: see PromptMsg. submit is called with the text when the user presses Enter. A prompt that
// wants to know when it is cancelled, or when its text changes, is asked for with PromptWith.
// The prompt is open when the message that the pane is handling is done, so the keys that come
// next are its. It returns no command: a pane returns what it returns all the same.
func (e *Env) Prompt(label, initial string, submit func(text string) tea.Cmd) tea.Cmd {
	return e.PromptWith(PromptMsg{Label: label, Initial: initial, Submit: submit})
}

// PromptWith is Prompt with every callback of PromptMsg: Submit, Cancel and Change.
func (e *Env) PromptWith(p PromptMsg) tea.Cmd {
	e.ask(p)
	return nil
}

// EditLine replaces the text of the console line with text, and puts the cursor at the byte offset
// cursor, if the line still has the text base, which is the one that the edit was made for
// (LineState.Text): see LineEditMsg. It is what the Console pane returns when it completes a word
// with a command that took time; an edit that it can make at once is returned by HandleLine.
func (e *Env) EditLine(base, text string, cursor int) tea.Cmd {
	return message(LineEditMsg{Base: base, LineEdit: LineEdit{Text: text, Cursor: cursor}})
}

// Flash shows the text on the status bar until the next key.
func (e *Env) Flash(text string) tea.Cmd {
	return message(FlashMsg{Text: SanitizeText(text)})
}

// FlashError is Flash for an error.
func (e *Env) FlashError(text string) tea.Cmd {
	return message(FlashMsg{Text: SanitizeText(text), Error: true})
}

// Echo posts a line to the console scrollback (EchoMsg).
func (e *Env) Echo(text string) tea.Cmd {
	return message(EchoMsg{Text: SanitizeText(text)})
}

// Exec runs a command line as if the user typed it at the prompt: "print n", "stdin hello".
func (e *Env) Exec(line string) tea.Cmd {
	return message(ExecMsg{Line: line})
}

// ExecConfirmed is Exec for the commands of a script, which are run as the commands of source are in
// line mode (spec 17): with what asks for confirmation taken as agreed, so that nothing is asked.
func (e *Env) ExecConfirmed(line string) tea.Cmd {
	return message(ExecMsg{Line: line, Confirmed: true})
}

// Goto shows a place of the code in the Source and Disassembly panes (GotoMsg). It does not
// move the focus: ask for that with Focus.
func (e *Env) Goto(file string, line, column int, address string) tea.Cmd {
	return message(GotoMsg{File: file, Line: line, Column: column, Address: address})
}

// Focus gives the focus to a pane, when the message that the pane is handling is done: the keys that
// come next go to it. It returns no command, as Prompt does not.
func (e *Env) Focus(pane PaneID) tea.Cmd {
	e.ask(FocusMsg{Pane: pane})
	return nil
}
