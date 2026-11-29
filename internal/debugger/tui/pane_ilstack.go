package tui

// ILStackPane is the placeholder of the IL Stack pane (T7.5, spec 16.2 "Variables / Watch / IL
// Stack"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), tree.toggle and value.edit.
//   - Update: client.Stopped (the trigger to read a stop: the operand stack of the selected frame is
//     the "stack" scope: Session.Query, asked for with Env.Async), client.SelectionChanged (another
//     frame or coroutine: the epoch moved, ask again), client.StateChanged (the program ran),
//     ResyncMsg, AreaMsg (it is on the screen only in the il layout, and asks only while it is
//     visible and when it becomes visible, so that a stop in source mode costs it nothing), and the
//     ResponseMsg of its requests.
//   - SetSize with the size of the content area of its slot.
type ILStackPane struct{ placeholder }

// NewILStackPane makes the pane. env is what it has of the root: keep it.
func NewILStackPane(env *Env) *ILStackPane {
	return &ILStackPane{newPlaceholder(PaneILStack, "IL Stack")}
}
