package tui

// OutputPane is the placeholder of the Output pane (T7.3, spec 16.2 "Output / Console"): it draws
// its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), search.* and cancel, and output.stdin (the prompt of
//     Env.Prompt, then Env.Exec with "stdin TEXT"; the executor says so if the debugger did not
//     launch the debuggee). The search prompt is Env.PromptWith.
//   - Update: client.Output (Category "stdout" or "stderr", or "console" for a notice of the
//     debuggee; the text is sanitized and keeps its line breaks, and is not necessarily whole
//     lines, so the pane joins them), ResyncMsg, and AreaMsg (the size, while it is the tab in front:
//     the Command state puts the console in front of it). The pane gets every client.Output, in
//     order, and keeps the lines whether it is visible or not. The bridge brings a burst in one
//     message, and the root hands the panes each notification; the pane must stay cheap per write.
//   - SetSize with the content area of its slot, less the console line that the root draws, which
//     is no rows in the smallest terminals.
type OutputPane struct{ placeholder }

// NewOutputPane makes the pane. env is what it has of the root: keep it.
func NewOutputPane(env *Env) *OutputPane {
	return &OutputPane{newPlaceholder(PaneOutput, "Output")}
}
