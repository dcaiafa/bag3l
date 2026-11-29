package tui

// StackPane is the placeholder of the Stack pane (T7.4, spec 16.2 "Stack / Coroutines /
// Breakpoints"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*) and item.select (Session.SelectFrame, which is in memory and
//     tells every pane with a client.SelectionChanged).
//   - Update: client.Stopped (the trigger to read a stop: the stack is Session.Stack and
//     Session.Selection, which are in memory, so the pane reads them whether it is visible or not),
//     client.SelectionChanged (move the cursor), client.StateChanged (the program ran: clear),
//     ResyncMsg, AreaMsg (the size, while it is the tab in front). A native frame has no source
//     (PresentationHint "subtle"), and is drawn dimmed.
//   - SetSize with the size of the content area of its slot. It is a tab with Coroutines and
//     Breakpoints, and its number is in its title.
type StackPane struct{ placeholder }

// NewStackPane makes the pane. env is what it has of the root: keep it.
func NewStackPane(env *Env) *StackPane {
	return &StackPane{newPlaceholder(PaneStack, "Stack")}
}
