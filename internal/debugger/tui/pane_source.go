package tui

// SourcePane is the placeholder of the Source pane (T7.2, spec 16.2 "Source"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), search.start, search.next and search.prev (declined while
//     no search is active, so that "n" steps over), cancel (clears the search; may decline),
//     source.open_file, source.goto_definition, value.print and watch.add_cursor. It is also the
//     code pane of the source mode, so the root offers it breakpoint.toggle (Count is the
//     column), breakpoint.enable and view.exec_point when the focused pane declines them. It asks
//     for the search prompt with Env.Prompt, runs a command line for "print" with Env.Exec, and
//     changes the breakpoints with Env.Call and Session.AddSourceBreakpoint, DeleteBreakpoints.
//   - Update: client.StateChanged, client.Stopped and client.SelectionChanged (follow the
//     selected frame; the text of the file is Session.SourceText, asked for with Env.Async),
//     client.BreakpointsChanged (the gutter marks), client.ModeChanged, GotoMsg, ResyncMsg, and
//     the ResponseMsg of its requests. It may implement StatusHinter to show the search.
//   - SetSize with the size of the content area of its slot.
type SourcePane struct{ placeholder }

// NewSourcePane makes the pane. env is what it has of the root: keep it.
func NewSourcePane(env *Env) *SourcePane {
	return &SourcePane{newPlaceholder(PaneSource, "Source")}
}
