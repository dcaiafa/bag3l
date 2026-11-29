package tui

// OutputPane is the placeholder of the Output pane (T7.3, spec 16.2 "Output / Console"): it draws
// its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), search.* and cancel, and output.stdin (the prompt of
//     Env.Prompt, then Env.Exec with "stdin TEXT"; the executor says so if the debugger did not
//     launch the debuggee).
//   - Update: client.Output (Category "stdout" or "stderr", or "console" for a notice of the
//     debuggee; the text is sanitized and keeps its line breaks, and is not necessarily whole
//     lines, so the pane joins them), ResyncMsg. A program that prints as fast as it can makes one
//     message for each write: the root does not coalesce them, and the pane must stay cheap.
//   - SetSize with the content area of its slot, less the console line that the root draws.
type OutputPane struct{ placeholder }

// NewOutputPane makes the pane. env is what it has of the root: keep it.
func NewOutputPane(env *Env) *OutputPane {
	return &OutputPane{newPlaceholder(PaneOutput, "Output")}
}
