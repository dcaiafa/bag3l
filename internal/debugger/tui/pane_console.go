package tui

// ConsolePane is the placeholder of the Console pane (T7.3, spec 16.2 "Output / Console"): it
// draws its title.
//
// The console line, the last row of the content area of the slot that holds Console and Output,
// is the root's: the prompt of the Command state (Enter runs the line, and stays in Command), and
// the one-shot prompts of the other panes. The root gives both panes of the slot one row less than
// the slot has, so the real pane draws the scrollback only. What the line has no code for, its
// history and its completion, is the pane's to supply, by implementing LineHandler: the root offers
// it Up, Down, Ctrl-r and Tab of the line in the Command state, with the text and the cursor, and
// applies the edit that it answers with, or the one that a command ends with (Env.EditLine).
//
// The real pane receives:
//   - Handle: the navigation (nav.*) and search.* of its scrollback.
//   - HandleLine (LineHandler): ActLineHistoryPrev, ActLineHistoryNext, ActLineHistorySearch and
//     ActLineComplete. The candidates of a completion are listed in the scrollback with Env.Echo;
//     cmds.NewCompleter takes a *cmds.Executor: Env.Executor() has it when it is the real one.
//   - Update: CommandMsg (echo the line; Typed says that the user typed it at the prompt, which is
//     what the history is made of) and CommandResultMsg (render the result, or the error; Result
//     is nil for what is shown by a notification), EchoMsg, and the notices that the notifications
//     make: client.Stopped (the one place a stop is shown), client.StateChanged (the exit),
//     client.WatchpointRemoved, client.Disconnected, client.CoroutineStarted and
//     client.CoroutineExited, ResyncMsg, and AreaMsg (the size, while it is the tab in front). The
//     text of a result is the debuggee's: sanitize it. The notice that the program runs slower while
//     a watchpoint is on (spec 9.5) is the console's, as it is line mode's (linemode/notify.go).
//   - SetSize with the content area of its slot, less the console line, which is no rows in the
//     smallest terminals.
type ConsolePane struct{ placeholder }

// NewConsolePane makes the pane. env is what it has of the root: keep it.
func NewConsolePane(env *Env) *ConsolePane {
	return &ConsolePane{newPlaceholder(PaneConsole, "Console")}
}
