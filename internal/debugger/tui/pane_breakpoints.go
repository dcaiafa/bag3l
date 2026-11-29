package tui

// BreakpointsPane is the placeholder of the Breakpoints pane (T7.4, spec 16.2 "Stack / Coroutines
// / Breakpoints"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), item.goto (Env.Goto to show the place, and Env.Focus to
//     give the code pane the focus), breakpoint.enable (space: Session.EnableBreakpoints and
//     DisableBreakpoints, with Env.Call) and item.delete (Session.DeleteBreakpoints).
//   - Update: client.BreakpointsChanged (Session.Breakpoints, in memory), client.WatchpointRemoved
//     (a watchpoint that the debuggee dropped: the entry is gone, and the notification says why),
//     client.Stopped (the hit counts), ResyncMsg, AreaMsg (the size, while it is the tab in front),
//     and the ResponseMsg of its requests.
//   - SetSize with the size of the content area of its slot. It is a tab with Stack and
//     Coroutines.
type BreakpointsPane struct{ placeholder }

// NewBreakpointsPane makes the pane. env is what it has of the root: keep it.
func NewBreakpointsPane(env *Env) *BreakpointsPane {
	return &BreakpointsPane{newPlaceholder(PaneBreakpoints, "Breakpoints")}
}
