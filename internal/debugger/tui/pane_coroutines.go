package tui

// CoroutinesPane is the placeholder of the Coroutines pane (T7.4, spec 16.2 "Stack / Coroutines /
// Breakpoints"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*) and item.select (Session.SelectCoroutine, which asks the
//     debuggee for the stack: Env.Call, and the answer is a ResponseMsg).
//   - Update: client.Stopped (the trigger to read a stop: Session.Coroutines, in memory),
//     client.StateChanged (the program ran), client.SelectionChanged, client.CoroutineStarted and
//     client.CoroutineExited, ResyncMsg, AreaMsg (the size, while it is the tab in front), and the
//     ResponseMsg of its requests.
//   - SetSize with the size of the content area of its slot. It is a tab with Stack and
//     Breakpoints.
type CoroutinesPane struct{ placeholder }

// NewCoroutinesPane makes the pane. env is what it has of the root: keep it.
func NewCoroutinesPane(env *Env) *CoroutinesPane {
	return &CoroutinesPane{newPlaceholder(PaneCoroutines, "Coroutines")}
}
