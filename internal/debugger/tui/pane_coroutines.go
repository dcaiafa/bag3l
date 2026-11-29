package tui

// CoroutinesPane is the placeholder of the Coroutines pane (T7.4, spec 16.2 "Stack / Coroutines /
// Breakpoints"): it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*) and item.select (Session.SelectCoroutine, which asks the
//     debuggee for the stack: Env.Call, and the answer is a ResponseMsg).
//   - Update: client.StateChanged and client.Stopped (Session.Coroutines), client.SelectionChanged,
//     client.CoroutineStarted and client.CoroutineExited, ResyncMsg, and the ResponseMsg of its
//     requests.
//   - SetSize with the size of the content area of its slot. It is a tab with Stack and
//     Breakpoints.
type CoroutinesPane struct{ placeholder }

// NewCoroutinesPane makes the pane. env is what it has of the root: keep it.
func NewCoroutinesPane(env *Env) *CoroutinesPane {
	return &CoroutinesPane{newPlaceholder(PaneCoroutines, "Coroutines")}
}
