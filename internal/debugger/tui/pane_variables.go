package tui

// VariablesPane is the placeholder of the Variables pane (T7.5, spec 16.2 "Variables / Watch / IL
// Stack"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*; nav.left and nav.right collapse and expand), tree.toggle,
//     value.edit (the prompt of Env.PromptWith, with the current value in Initial: Submit makes the
//     assignment, Cancel leaves the value as it was), value.data_breakpoint (Session.Query, then
//     Session.AddDataBreakpoint), value.copy (tea.SetClipboard, and Env.Flash with "copied N
//     bytes"), value.print (Env.Exec) and watch.add_cursor (Session.AddWatch).
//   - Update: client.Stopped (the trigger to read a stop: load the scopes of the selected frame),
//     client.SelectionChanged (another frame or coroutine was selected: the epoch moved, so forget
//     the pending requests and load again), client.StateChanged (the program ran: clear), ResyncMsg,
//     AreaMsg (it loads only while it is visible and when it becomes visible), and the ResponseMsg
//     of its requests: the scopes and the children of a node are asked for with Env.Async and
//     Session.Query, which answers client.ErrStale if the program ran, and a stale answer is dropped
//     before it gets here. Ctrl-C at a stop cancels the requests in flight: their answers have an
//     error that wraps context.Canceled, which the pane shows as "cancelled".
//   - SetSize with the size of the content area of its slot.
type VariablesPane struct{ placeholder }

// NewVariablesPane makes the pane. env is what it has of the root: keep it.
func NewVariablesPane(env *Env) *VariablesPane {
	return &VariablesPane{newPlaceholder(PaneVariables, "Variables")}
}
