package tui

// ILStackPane is the placeholder of the IL Stack pane (T7.5, spec 16.2 "Variables / Watch / IL
// Stack"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), tree.toggle and value.edit.
//   - Update: client.StateChanged, client.Stopped and client.SelectionChanged (the operand stack
//     of the selected frame is the "stack" scope: Session.Query, asked for with Env.Async),
//     ResyncMsg, and the ResponseMsg of its requests. It is on the screen in the il layout.
//   - SetSize with the size of the content area of its slot.
type ILStackPane struct{ placeholder }

// NewILStackPane makes the pane. env is what it has of the root: keep it.
func NewILStackPane(env *Env) *ILStackPane {
	return &ILStackPane{newPlaceholder(PaneILStack, "IL Stack")}
}
