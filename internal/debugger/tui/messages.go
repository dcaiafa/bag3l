package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// The messages of the TUI besides the notifications of the session. A notification (client.Stopped,
// client.StateChanged, client.Output, client.SelectionChanged, client.BreakpointsChanged and the
// others of package client) is a message as it is, with its text sanitized: the bridge makes it,
// and the root delivers it to every pane.

// ResyncMsg is delivered to every pane when the panes are to read what they show from the session
// again: at the start, and after the notifications were missed, which is what a subscription
// that lagged did (the state of the session is what it is now, whatever the panes were told).
// The epoch has moved, so no answer to an earlier request is delivered after it.
type ResyncMsg struct{}

// ResponseMsg is the answer to a request that a pane made with Env.Async or Env.Call, and is
// delivered to that pane alone. Tag is what the pane gave, and says which request it answers.
//
// An answer to Env.Async that comes after the state that it is about is gone (the program ran, or
// the selection changed: the epoch moved) is dropped by the root, and so is one that has
// client.ErrStale as its error: the pane never sees an answer about a stop that is gone. Only Env
// makes a ResponseMsg: the root counts the answers of the requests that it made (Env.Outstanding)
// and ignores one that something else made, since nothing was asked.
type ResponseMsg struct {
	Pane  PaneID
	Tag   any
	Epoch uint64 // The epoch in which the request was made.
	Value any
	Err   error

	sticky bool // From Env.Call: never stale.
	from   *Env // The Env that made the request: no other can make an answer that counts.
}

// CommandMsg is delivered to every pane when a command line is run, from the prompt of the Command
// state or with Env.Exec: the console echoes it, and CommandResultMsg follows when it ends.
type CommandMsg struct {
	Line string // As typed, sanitized.
}

// CommandResultMsg is delivered to every pane when a command ends: the executor's answer to the
// command in Line. The text in the Result is the debuggee's: sanitize what is drawn.
//
// Result is nil when there is nothing to show: a command that is carried out by the root itself
// (layout, focus), and the commands whose answer is a stop or the exit of the program (cmds.Stop,
// cmds.Exited), which the console is told of by the notification, so that each stop is shown once,
// whoever caused it. A ConfirmationNeeded is not delivered: the root asks the user, and the
// answer of the command that follows is. Err has its text sanitized, and still wraps the
// original error (errors.Is finds context.Canceled for a command that Ctrl-C ended).
type CommandResultMsg struct {
	Line   string
	Result cmds.Result
	Err    error
}

// EchoMsg is delivered to every pane when a pane (or the root) posts a line for the console
// scrollback: see Env.Echo.
type EchoMsg struct {
	Text string // One line, sanitized.
}

// GotoMsg is delivered to every pane when a pane asks to show a place of the code (a breakpoint
// that is gone to): the Source pane shows File and Line, the Disassembly pane Address, if it has
// one. See Env.Goto.
type GotoMsg struct {
	File    string
	Line    int
	Column  int
	Address string
}

// The requests of a pane to the root: a pane returns a command that makes the message, which is
// what the methods of Env do.

// PromptMsg asks for a one-shot prompt on the console line: a search, the edit of a value, a new
// watch expression, a line for the stdin of the debuggee. The root shows Label and the text in
// Initial, and the user types over it. Enter calls Submit with the text, whatever it is, and
// carries out the command that it returns; Enter and Esc both end the prompt and return to the
// Normal input state. A request that comes while a prompt is open is refused.
type PromptMsg struct {
	Label   string
	Initial string
	Submit  func(text string) tea.Cmd
}

// FlashMsg asks for a short text on the status bar, which stays until the next key.
type FlashMsg struct {
	Text  string
	Error bool // The text is an error.
}

// ExecMsg asks the root to run a command line, as if it was typed at the prompt of the Command
// state: it is echoed and its answer is delivered (CommandMsg, CommandResultMsg).
type ExecMsg struct {
	Line string
}

// FocusMsg asks the root to give the focus to a pane, which brings its tab to the front and
// leaves the zoom if the pane is not in the zoomed area.
type FocusMsg struct {
	Pane PaneID
}
