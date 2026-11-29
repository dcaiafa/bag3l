package tui

// WatchPane is the placeholder of the Watch pane (T7.5, spec 16.2 "Variables / Watch / IL Stack"):
// it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), tree.toggle, value.edit, watch.add (the prompt of
//     Env.Prompt, then Session.AddWatch), item.delete (Session.RemoveWatch).
//   - Update: client.WatchesChanged (the list), client.StateChanged, client.Stopped and
//     client.SelectionChanged (evaluate the expressions again: Executor.Displays, asked for with
//     Env.Async; an expression that fails has its Error, which is shown inline), ResyncMsg, and
//     the ResponseMsg of its requests.
//   - SetSize with the size of the content area of its slot.
type WatchPane struct{ placeholder }

// NewWatchPane makes the pane. env is what it has of the root: keep it.
func NewWatchPane(env *Env) *WatchPane {
	return &WatchPane{newPlaceholder(PaneWatch, "Watch")}
}
