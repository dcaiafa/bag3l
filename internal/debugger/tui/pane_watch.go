package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// WatchPane is the Watch pane (spec 16.2, "Variables / Watch / IL Stack"): a tree with a root for each watch
// expression of the session, whose value is what the debuggee makes of the expression in the selected frame, and
// whose parts, if it has any (a list, a map, a closure), are fetched when the root is expanded, a page of a hundred
// at a time, as those of a variable are. It is a Tree (tree.go has what the user sees of it: the keys, the mouse,
// what is remembered across the stops, how a value that changed is shown).
//
// The list is the session's (Session.Watches), which the display and undisplay commands of the console, and the w of
// the Source and Variables panes, change too: they all call Session.AddWatch and Session.RemoveWatch, and the pane
// follows what it is told (client.WatchesChanged). The session has no call that replaces an expression, so editing
// one removes the watch and adds another, which goes to the end of the list and has another number.
//
// Evaluating. At each stop, and when another frame or coroutine is selected, the pane evaluates the expressions in
// the selected frame, in the watch context (spec 11.1 and 13.3: the debuggee gives an expression a second), in one
// query of the session (Env.Async and Session.Query, which fails with client.ErrStale if the program ran meanwhile),
// one expression after the other. It asks only while it is visible, and when it becomes visible, and not for a stop
// that came while it was hidden: the il layout has no Watch pane, and in the stacked one it is a tab behind Stack. A
// change of the list asks for the expressions that have no value for this stop, and not for the others. An
// expression that fails does not fail the rest: its row shows why, in place of the value ("! compile error: 1:1:
// undefined: x", "! divide by zero", "! cancelled" for what Ctrl-C cut short), and the next stop tries again. The
// values are those of the stop, so the answer of a request that the program outran is not shown. The debuggee runs
// one evaluation at a time, in the order that it was asked, so the console, which evaluates the display
// expressions at each stop as well (Executor.Displays), and this pane take turns.
//
// While the program runs, has exited or is not connected, the rows that were shown stay, since they are the last
// that is known, and are marked as stale: dim, and "(stale)" in the title, which is a mark that NO_COLOR keeps. Rows
// that are made again then, because the list changed, have no parts to expand, which are of a stop that is over. While
// a request waits for the debuggee the title says "Watch …", and the rows that are shown are those of the stop
// before. An expression that has no value yet says "(not evaluated)" or "…".
//
// What it understands of the actions, besides the navigation and the expansion of the tree:
//
//   - watch.add ("a"): the one-shot prompt "watch: ", and the text that the user enters becomes a watch
//     expression (Session.AddWatch) and the cursor goes to it. An empty text adds nothing.
//   - item.delete ("d"): removes the expression that the cursor is on (Session.RemoveWatch); on a row that is
//     part of a value it says so and does nothing, since that is not a watch.
//   - value.edit ("e"): on the row of an expression, the prompt "watch: " with the expression in it, whose answer
//     replaces it; on a part of a value, as in Variables, the prompt "set NAME = " with its value, and the text
//     that the user enters is a Bag3l expression that the debuggee evaluates in the scope of the frame: setVariable
//     with the reference of the container and the name of the variable. The values are read again when it is done,
//     since an expression may change more than the variable; if the debuggee says no, the error is on the status
//     bar.
//
// And of the messages, besides the notifications that move the state (client.Stopped, which is the trigger to read a
// stop, client.SelectionChanged, client.StateChanged, client.WatchesChanged, ResyncMsg and AreaMsg): the answers of
// its own requests, and the CommandResultMsg of a set that was made at the console, after which it reads the values
// again.
type WatchPane struct {
	*Tree
	env *Env

	// epoch is the epoch that the pane last saw, and own how many requests of its own are in flight in it (the
	// tree counts its own): they are not answered when the epoch moves.
	epoch uint64
	own   int

	visible bool // The pane is drawn (AreaMsg).
	dirty   bool // What is drawn is not what the session has: read it when visible.
	stopped bool // The stop that the session has is fetched (client.Stopped), so its frames are there to read.
	ran     bool // The program ran since the values that the tree last showed: the next stop is another stop.

	// values is what the debuggee last answered for each watch, by its id. round moves when what the values
	// are about changes (another stop, another frame, an assignment): a value is of this stop if it is of this
	// round, and one that is not is asked for again. key says which frame the last answer is of, which is what
	// the tree remembers the values by.
	values map[int]watchValue
	round  int
	key    string

	// evaluating says that a request for values is in flight, and the pane makes no other until it ends: the
	// answer asks for whatever it left out. reveal is the id of a watch that the user has just added, which the
	// cursor goes to when the roots are made again.
	evaluating bool
	reveal     int
}

var (
	_ Pane         = (*WatchPane)(nil)
	_ StatusHinter = (*WatchPane)(nil)
	_ MouseHandler = (*WatchPane)(nil)
)

// NewWatchPane makes the pane. env is what it has of the root: keep it.
func NewWatchPane(env *Env) *WatchPane {
	p := &WatchPane{env: env, ran: true, values: make(map[int]watchValue)}
	s := env.Session()
	p.Tree = NewTree(TreeConfig{
		Env:  env,
		Pane: PaneWatch,
		Load: func(ctx context.Context, req TreeLoad) ([]TreeNode, error) { return variablesLoad(ctx, s, req) },
	})
	return p
}

// ID is PaneWatch.
func (p *WatchPane) ID() PaneID { return PaneWatch }

// Title is "Watch", "Watch …" while the pane waits for the debuggee, and "Watch (stale)" while it shows the values
// of a stop that is over.
func (p *WatchPane) Title() string {
	switch {
	case p.own > 0 || p.Busy():
		return "Watch …"
	case p.stale():
		return "Watch (stale)"
	}
	return "Watch"
}

// stale says that the rows are the last values that are known, and the program is not stopped.
func (p *WatchPane) stale() bool { return !p.stopped && len(p.values) > 0 }

// View draws the tree, dim while its values are stale.
func (p *WatchPane) View() string {
	view := p.Tree.View()
	if !p.stale() {
		return view
	}
	return watchDim(view, p.env.Theme().Dim)
}

// watchDim returns the lines of view in the dim paint, which they keep through the paints of their own parts: each of
// those ends with a reset, after which the dim paint is put back.
func watchDim(view string, dim Paint) string {
	open, closing := dim.Open(), dim.Close()
	if open == "" || closing == "" {
		return view
	}
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = open + strings.ReplaceAll(line, closing, closing+open) + closing
		}
	}
	return strings.Join(lines, "\n")
}

// Handle carries out the actions of the pane that are its own, and gives the rest to the tree.
func (p *WatchPane) Handle(a Action) (bool, tea.Cmd) {
	switch a.ID {
	case ActWatchAdd:
		return p.add()
	case ActDelete:
		return p.remove()
	case ActEdit:
		return p.edit()
	}
	return p.Tree.Handle(a)
}

// Update handles the messages of the pane: see WatchPane.
func (p *WatchPane) Update(msg tea.Msg) tea.Cmd {
	e := p.env.Epoch()
	if e != p.epoch {
		p.epoch, p.own, p.evaluating = e, 0, false // What was in flight is not answered any more.
	}
	switch msg := msg.(type) {
	case ResyncMsg:
		p.stopped = p.env.Session().State().Kind == client.StateStopped
		p.round++
		return p.sync()
	case AreaMsg:
		p.visible = msg.Visible
		if p.visible && p.dirty {
			return p.sync()
		}
	case client.StateChanged:
		switch msg.State.Kind {
		case client.StateStopped:
			// Its stack is not fetched yet: client.Stopped is when to read it.
		case client.StateDisconnected:
			p.stopped = false
			p.Abandon("the connection to the debuggee ended")
		default:
			p.stopped, p.ran = false, true
		}
	case client.Stopped:
		p.stopped = true
		if p.ran {
			p.NextStop()
			p.ran = false
		}
		p.round++
		p.own, p.evaluating = 0, false // A request of the stop before that was dropped as stale is not waited for.
		return p.ask()
	case client.SelectionChanged:
		if p.stopped { // Before the Stopped it is the stack of the stop that was fetched.
			p.round++
			return p.ask()
		}
	case client.WatchesChanged:
		return p.sync()
	case ResponseMsg:
		handled, cmd := p.HandleResponse(msg)
		if handled {
			return cmd
		}
		return p.answer(msg)
	case CommandResultMsg:
		_, assigned := msg.Result.(cmds.Assigned)
		if assigned && msg.Err == nil && p.stopped {
			p.round++
			return p.ask()
		}
	}
	return nil
}

// answer handles the answers to the requests of the pane that are not the tree's.
func (p *WatchPane) answer(msg ResponseMsg) tea.Cmd {
	p.own = max(p.own-1, 0)
	switch tag := msg.Tag.(type) {
	case watchEvalTag:
		return p.onEvaluated(tag, msg)
	case watchSetTag:
		return p.onSet(tag, msg)
	}
	return nil
}
