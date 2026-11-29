package tui

// WatchPane is the placeholder of the Watch pane (T7.5, spec 16.2 "Variables / Watch / IL Stack"):
// it draws its title.
//
// The real pane receives:
//   - Handle: the navigation (nav.*), tree.toggle, value.edit, watch.add (the prompt of
//     Env.PromptWith, then Session.AddWatch), item.delete (Session.RemoveWatch).
//   - Update: client.WatchesChanged (the list), client.Stopped (the trigger to read a stop:
//     evaluate the expressions again, with Executor.Displays asked for with Env.Async; an
//     expression that fails has its Error, which is shown inline), client.SelectionChanged (another
//     frame or coroutine: the epoch moved, evaluate again), client.StateChanged (the program ran),
//     ResyncMsg, AreaMsg (it evaluates only while it is visible and when it becomes visible: in the
//     stacked layout it is a tab behind Stack), and the ResponseMsg of its requests. Ctrl-C at a stop
//     cancels an evaluation that takes too long: the answer has an error that wraps
//     context.Canceled.
//   - SetSize with the size of the content area of its slot.
type WatchPane struct{ placeholder }

// NewWatchPane makes the pane. env is what it has of the root: keep it.
func NewWatchPane(env *Env) *WatchPane {
	return &WatchPane{newPlaceholder(PaneWatch, "Watch")}
}
