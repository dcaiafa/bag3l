package tui

// ConsolePane is the placeholder of the Console pane (T7.3, spec 16.2 "Output / Console"): it
// draws its title.
//
// The console line, the last row of the content area of the slot that holds Console and Output,
// is the root's for now: the prompt of the Command state (Enter runs the line, and stays in
// Command), and the one-shot prompts of the other panes. The root gives both panes of the slot
// one row less than the slot has, so the real pane draws the scrollback only. Its history, Ctrl-r
// and Tab completion belong to that line (prompt.go), and move there with the task.
//
// The real pane receives:
//   - Handle: the navigation (nav.*) and search.* of its scrollback.
//   - Update: CommandMsg (echo the line) and CommandResultMsg (render the result, or the error;
//     Result is nil for what is shown by a notification), EchoMsg, and the notices that the
//     notifications make: client.Stopped (the one place a stop is shown), client.StateChanged
//     (the exit), client.WatchpointRemoved, client.Disconnected, client.CoroutineStarted and
//     client.CoroutineExited, ResyncMsg. The text of a result is the debuggee's: sanitize it.
//     The notice that the program runs slower while a watchpoint is on (spec 9.5) is the console's,
//     as it is line mode's (linemode/notify.go). cmds.NewCompleter takes a *cmds.Executor:
//     Env.Executor() has it when it is the real one.
//   - SetSize with the content area of its slot, less the console line.
type ConsolePane struct{ placeholder }

// NewConsolePane makes the pane. env is what it has of the root: keep it.
func NewConsolePane(env *Env) *ConsolePane {
	return &ConsolePane{newPlaceholder(PaneConsole, "Console")}
}
