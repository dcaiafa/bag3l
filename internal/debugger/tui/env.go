package tui

import (
	"context"
	"errors"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// Env is what a pane has of the root model, given to its PaneFactory: the session and the executor
// to ask, the theme to draw with, the requests that cost time (Async, Call), and the requests to
// the rest of the screen (Prompt, Flash, Echo, Exec, Goto, Focus), each of which is a command for
// the pane to return. All of it is for the goroutine of the program, which is the one that runs
// Update, Handle and View: the commands that Env returns are what runs elsewhere.
type Env struct {
	session  Session
	executor Executor
	theme    *Theme

	// The epoch is the generation of the stop that the panes show: it moves when the program
	// resumes, stops, exits, or the connection ends, and when the panes have to read it all
	// again. A request is tagged with the epoch it was made in, and its answer is dropped if the
	// epoch has moved. ctx is cancelled when it does, so that the work for a stop that is gone
	// can end.
	epoch  uint64
	ctx    context.Context
	cancel context.CancelFunc

	outstanding atomic.Int64
	dropped     atomic.Int64
}

func newEnv(s Session, e Executor, th *Theme) *Env {
	env := &Env{session: s, executor: e, theme: th}
	env.ctx, env.cancel = context.WithCancel(context.Background())
	return env
}

// Session returns the debugging session. What it holds is the debuggee's text: sanitize it.
func (e *Env) Session() Session { return e.session }

// Executor returns the executor of the commands of the command language.
func (e *Env) Executor() Executor { return e.executor }

// Theme returns the paints to draw with.
func (e *Env) Theme() *Theme { return e.theme }

// Epoch returns the current stop epoch, which starts at 0 and only grows.
func (e *Env) Epoch() uint64 { return e.epoch }

// Outstanding returns the number of requests made with Async and Call whose answers the root has
// not handled yet: in flight, or waiting for the program to take them. Zero means that the
// interface is quiescent, which is what a test waits for. It is safe to call from any goroutine.
func (e *Env) Outstanding() int64 { return e.outstanding.Load() }

// StaleDropped returns how many answers the root has dropped because the program ran meanwhile.
func (e *Env) StaleDropped() int64 { return e.dropped.Load() }

// bump starts a new epoch, and cancels the context of the requests of the one before.
func (e *Env) bump() {
	e.cancel()
	e.epoch++
	e.ctx, e.cancel = context.WithCancel(context.Background())
}

// Async returns a command that runs fn and delivers its result to the pane, as a ResponseMsg with
// the tag, unless the program ran in the meantime: the epoch is that of the moment of the call, so
// call Async from Update or Handle, on the goroutine of the program, and the answer is about the
// state that the user was looking at. fn runs on another goroutine; its context is cancelled when
// the epoch moves, and it should return when it is: the answer is dropped anyway, and an error
// that is the cancellation never shows. A pane that counts its requests, to show that it waits,
// counts each answer that it gets, and starts again at a new stop (StateChanged, Stopped,
// ResyncMsg): the answers of the epochs before are not delivered.
func (e *Env) Async(pane PaneID, tag any, fn func(ctx context.Context) (any, error)) tea.Cmd {
	epoch, ctx := e.epoch, e.ctx
	return e.request(pane, tag, epoch, ctx, false, fn)
}

// Call is Async for what is not about a stop: the breakpoints, the watch expressions, a stdin
// line. Its answer is never stale, and its context is not cancelled by the program running.
func (e *Env) Call(pane PaneID, tag any, fn func(ctx context.Context) (any, error)) tea.Cmd {
	return e.request(pane, tag, e.epoch, context.Background(), true, fn)
}

func (e *Env) request(pane PaneID, tag any, epoch uint64, ctx context.Context, sticky bool, fn func(ctx context.Context) (any, error)) tea.Cmd {
	e.outstanding.Add(1)
	return func() tea.Msg {
		v, err := fn(ctx)
		return ResponseMsg{Pane: pane, Tag: tag, Epoch: epoch, Value: v, Err: err, sticky: sticky}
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

// Prompt asks for a one-shot prompt on the console line, with the label and the text to start
// from: see PromptMsg. submit is called with the text when the user presses Enter.
func (e *Env) Prompt(label, initial string, submit func(text string) tea.Cmd) tea.Cmd {
	return message(PromptMsg{Label: label, Initial: initial, Submit: submit})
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

// Goto shows a place of the code in the Source and Disassembly panes (GotoMsg). It does not
// move the focus: ask for that with Focus.
func (e *Env) Goto(file string, line, column int, address string) tea.Cmd {
	return message(GotoMsg{File: file, Line: line, Column: column, Address: address})
}

// Focus gives the focus to a pane.
func (e *Env) Focus(pane PaneID) tea.Cmd {
	return message(FocusMsg{Pane: pane})
}
