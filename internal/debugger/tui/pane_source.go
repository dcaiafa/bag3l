package tui

// SourcePane is the placeholder of the Source pane (T7.2, spec 16.2 "Source"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), search.start, search.next and search.prev (declined while
//     no search is active, so that "n" steps over), cancel (clears the search; may decline),
//     source.open_file, source.goto_definition, value.print and watch.add_cursor. It is also the
//     code pane of the source mode, so the root offers it breakpoint.toggle (Count is the
//     column), breakpoint.enable and view.exec_point when the focused pane declines them. It asks
//     for the search prompt with Env.PromptWith (Change shows the match while the user types,
//     Cancel puts the cursor back, Submit makes the search active), runs a command line for
//     "print" with Env.Exec, and changes the breakpoints with Env.Call and
//     Session.AddSourceBreakpoint, DeleteBreakpoints.
//   - Update: client.Stopped (the trigger to read a stop: Session.SelectedFrame says which file
//     and line; the text of the file is Session.SourceText, asked for with Env.Async),
//     client.SelectionChanged (the user selected another frame or coroutine: the epoch moved, so
//     follow it and ask again), client.StateChanged (the program ran: the execution mark is gone),
//     client.BreakpointsChanged (the gutter marks), client.ModeChanged, GotoMsg, ResyncMsg
//     (nothing is known until the pane is visible), AreaMsg (it fetches only while it is visible,
//     and when it becomes visible: it is not on the screen in IL mode on a small terminal), and the
//     ResponseMsg of its requests. It may implement StatusHinter to show the search, and
//     MouseHandler for the gutter and the lines.
//   - SetSize with the size of the content area of its slot.
type SourcePane struct{ placeholder }

// NewSourcePane makes the pane. env is what it has of the root: keep it.
func NewSourcePane(env *Env) *SourcePane {
	return &SourcePane{newPlaceholder(PaneSource, "Source")}
}
