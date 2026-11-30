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
type ResyncMsg struct {
	// Stopped is for the first one, at the start of the application: the program was stopped when the
	// application subscribed to the session, so that no notification tells of that stop, which the
	// panes that write the stops write from the state of the session. A program that stops after the
	// application subscribed (it is started, as the application runs) has its notifications, which
	// the subscription holds until the application listens, and the stop is not told twice.
	Stopped bool
}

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

	// Typed says that the user typed the line at the console prompt (Enter in the Command state),
	// which is what a history is made of; it is false for a line that a pane asked to run with
	// Env.Exec ("print n" for a key, "stdin hello"). Line is empty when an empty line repeats the
	// last stepping command: the command that runs is that one.
	Typed bool
}

// CommandResultMsg is delivered to every pane when a command ends: the executor's answer to the
// command in Line. The text in the Result is the debuggee's: sanitize what is drawn.
//
// Result is nil when there is nothing to show: a command that is carried out by the root itself
// (layout, focus). The commands that wait for the program answer with the stop that it is in or its
// exit (cmds.Stop, cmds.Exited), which is delivered like the others, and which the notifications
// tell of too (client.Stopped, a client.StateChanged to the exit), whoever caused them: the two
// come from different goroutines, in any order, so a pane that writes a stop or an exit writes it
// once, from the notification, and takes from the answer what the notification has not (the values
// that finish returned, the stop that pause answers for a program that was stopped already: the
// Console pane has both). A ConfirmationNeeded is not delivered: the root asks the user, and the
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
// Initial, and the user types over it. Every prompt ends in one of two ways, and the root carries
// out the command that the callback returns:
//
//   - Enter calls Submit with the text, whatever it is (empty too).
//   - Esc, Ctrl-C and a click outside the console call Cancel, and Submit is not called. A request
//     that comes while a prompt is open, or a question is asked, is refused, and calls Cancel at
//     once (the status bar says that a prompt is open already), so that a pane that asked can drop
//     what it was waiting for.
//
// Both return to the Normal input state. Change is called with the text after each key, or paste,
// that changed it (an incremental search), and not for the text that the prompt starts with. Any
// of the three may be nil. The function keys do nothing while a prompt is open.
//
// Env.Prompt and Env.PromptWith do not deliver this message: the root takes the request when the
// message that the pane is handling is done, before the next, so that the keys that were typed behind
// the one that asked, in the same burst, are the prompt's. The message is carried out the same way
// when it arrives, which is how anything else asks.
type PromptMsg struct {
	Label   string
	Initial string
	Submit  func(text string) tea.Cmd
	Cancel  func() tea.Cmd
	Change  func(text string) tea.Cmd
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

	// Confirmed says that the user's consent to what the command asks to be confirmed is given: the
	// command is run with Executor.ExecuteConfirmed, and no question is asked. It is for the commands of
	// a script (spec 17: they run with what asks for confirmation taken as agreed).
	Confirmed bool
}

// ScriptMsg asks the Console pane to run the commands of a script, as it runs those of a file that
// the source command names (spec 15, 17): one at a time, each when the one before has ended, with what
// asks for confirmation taken as agreed, and ending at the first command that fails, unless it starts
// with "-". A line that the user types ends it. Name is what the script is called in the messages
// about it ("startup:2: ..." is the second line of Text), and Text is the commands, separated by
// newlines and by ";". It is broadcast like any message that the root does not know, and only the
// console takes it.
type ScriptMsg struct {
	Name string
	Text string
}

// FocusMsg asks the root to give the focus to a pane, which brings its tab to the front and
// leaves the zoom if the pane is not in the zoomed area. Env.Focus does not deliver it, as
// Env.Prompt does not deliver a PromptMsg: the root takes the request before the next message.
type FocusMsg struct {
	Pane PaneID
}

// AreaMsg is delivered to a pane, and to it alone, when what the screen shows of it changed: the
// pane became visible or hidden, or its content area changed size while it is visible. Visible says
// that the pane is drawn: it is in a slot of the layout at this size of the terminal (the
// layout leaves some out), it is the tab in front of its slot (the Command state puts the console in
// front of the Output pane), the zoom has not covered its slot, and the terminal is big enough to
// show the panes. W and H are the size that SetSize gave, which is called first; a hidden pane gets
// the last size it had.
//
// It is how a pane that costs something to keep up to date does only what is seen: it fetches
// while it is visible, and when it becomes visible, and not for a stop that came while it was
// hidden (the Disassembly and IL Stack panes are never on the screen in source mode). A pane that
// shows what fits in its area (a window of a long listing) fetches more when H grows. A pane that is
// made, and has had no AreaMsg, is hidden and has no size.
type AreaMsg struct {
	Visible bool
	W, H    int
}

// LineEditMsg asks the root to replace the text of the console line, from a command that took time:
// the completion of a word that needs the debuggee. The edit is made only if the line is in the
// Command state and still has the text it was made for, Base, which is LineState.Text of the
// request that started it: the user may have typed on while it was running. See Env.EditLine.
type LineEditMsg struct {
	Base string
	LineEdit
}
