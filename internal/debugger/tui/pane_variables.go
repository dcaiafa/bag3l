package tui

import (
	"context"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/google/go-dap"
)

// VariablesPane is the Variables pane (spec 16.2, "Variables / Watch / IL Stack"): the tree of the scopes of
// the selected frame, Locals, Captures, Globals and Registers (and the Arguments of a native frame; the IL
// Stack has a pane of its own), each of which is expanded when the user asks and has its variables fetched
// then, a page of a hundred at a time, and the children of a variable (the elements of a list, the entries
// of a map, the captures of a function) the same way. It is a Tree (tree.go has what the user sees of it:
// the keys, the mouse, what is remembered across the stops, how a value that changed is shown).
//
// It reads the scopes of the frame at each stop, and when another frame or coroutine is selected, with
// Env.Async and Session.Query, which fails with client.ErrStale if the program ran meanwhile: it asks only
// while it is visible, and when it becomes visible, and not for a stop that came while it was hidden. While
// the program runs the pane says so and shows no rows, and when the connection ends it keeps what it showed.
// What it understands of the actions, besides the navigation and the expansion of the tree:
//
//   - value.edit ("e"): the prompt of the console line, "set NAME = ", with the value of the variable in it,
//     and the text that the user enters is a Bag3l expression, which the debuggee evaluates in the scope of
//     the frame: setVariable with the reference of the container and the name of the variable. The tree is
//     read again when it is done, since an expression may change more than the variable; if the debuggee
//     says no (the expression does not compile, the variable is read-only), the error is on the status bar.
//   - value.data_breakpoint ("W"): dataBreakpointInfo for the variable, and then a data breakpoint
//     (Session.AddDataBreakpoint) for the location that the debuggee names. It is an error, on the status
//     bar, if the debuggee has no support for data breakpoints or says that the variable cannot be watched
//     (and why); when it works the status bar says which watchpoint it is. That the program runs several
//     times slower while a watchpoint is enabled (spec 9.5; E4: a global costs 3 to 6 times, a local
//     variable of the running frame 14 times or more, in a loop that does nothing else) is said by the
//     console, once, when the list of breakpoints has the first one that is active: the pane does not.
//   - value.copy ("y"): the value as the row shows it goes to the clipboard (tea.SetClipboard, OSC 52), and
//     the status bar says "copied N bytes", since whether the terminal obeyed cannot be known.
//   - value.print ("p"): the command "print EXPRESSION" in the console, with the evaluate name of the
//     variable, and watch.add_cursor ("w"): the expression as a watch expression (Session.AddWatch). A
//     variable that has no evaluate name (an extra argument, a register) has neither.
//
// And of the messages, besides the notifications that move the state (client.Stopped, which is the
// trigger to read a stop, client.SelectionChanged, client.StateChanged, ResyncMsg and AreaMsg): the answers
// of its own requests, and the CommandResultMsg of a set that was made at the console, after which it
// reads the frame again.
type VariablesPane struct {
	*Tree
	env *Env

	// epoch is the epoch that the pane last saw, and own how many requests of its own are in flight in
	// it (the tree counts its own): they are not answered when the epoch moves.
	epoch uint64
	own   int

	visible bool // The pane is drawn (AreaMsg).
	dirty   bool // What is drawn is not what the session has: read it when visible.
	stopped bool // The stop that the session has is fetched (client.Stopped), so its frames are there to read.
	ran     bool // The program ran since the values that the tree last showed: the next stop is another stop.

	// gen is the generation of the roots: the answer to a request for the scopes of an earlier one is ignored.
	gen int
}

var (
	_ Pane         = (*VariablesPane)(nil)
	_ StatusHinter = (*VariablesPane)(nil)
	_ MouseHandler = (*VariablesPane)(nil)
)

// variablesScopesTag tags the request for the scopes of a frame.
type variablesScopesTag struct {
	gen int
	key string // Which frame: what the values are remembered by.
}

// NewVariablesPane makes the pane. env is what it has of the root: keep it.
func NewVariablesPane(env *Env) *VariablesPane {
	p := &VariablesPane{env: env, ran: true}
	s := env.Session()
	p.Tree = NewTree(TreeConfig{
		Env:  env,
		Pane: PaneVariables,
		Load: func(ctx context.Context, req TreeLoad) ([]TreeNode, error) { return variablesLoad(ctx, s, req) },
	})
	return p
}

// ID is PaneVariables.
func (p *VariablesPane) ID() PaneID { return PaneVariables }

// Title is "Variables", and "Variables …" while the pane waits for the debuggee.
func (p *VariablesPane) Title() string {
	if p.own > 0 || p.Busy() {
		return "Variables …"
	}
	return "Variables"
}

// Handle carries out the actions of the pane that are its own, and gives the rest to the tree.
func (p *VariablesPane) Handle(a Action) (bool, tea.Cmd) {
	switch a.ID {
	case ActEdit:
		return p.edit()
	case ActDataBreakpoint:
		return p.watchpoint()
	case ActCopy:
		return p.copyValue()
	case ActPrint:
		return p.printValue()
	case ActWatchCursor:
		return p.watch()
	}
	return p.Tree.Handle(a)
}

// Update handles the messages of the pane: see VariablesPane.
func (p *VariablesPane) Update(msg tea.Msg) tea.Cmd {
	e := p.env.Epoch()
	if e != p.epoch {
		p.epoch, p.own = e, 0 // What was in flight is not answered any more.
	}
	switch msg := msg.(type) {
	case ResyncMsg:
		p.stopped = p.env.Session().State().Kind == client.StateStopped
		return p.reload()
	case AreaMsg:
		p.visible = msg.Visible
		if p.visible && p.dirty {
			return p.refresh()
		}
	case client.StateChanged:
		switch msg.State.Kind {
		case client.StateStopped:
			// Its stack is not fetched yet: client.Stopped is when to read it.
		case client.StateDisconnected:
			p.stopped = false
			p.Abandon("the connection to the debuggee ended")
			p.say()
		default:
			p.stopped, p.ran = false, true
			p.forget()
		}
	case client.Stopped:
		p.stopped = true
		if p.ran {
			p.NextStop()
			p.ran = false
		}
		return p.reload()
	case client.SelectionChanged:
		if p.stopped { // Before the Stopped it is the stack of the stop that was fetched.
			return p.reload()
		}
	case ResponseMsg:
		handled, cmd := p.HandleResponse(msg)
		if handled {
			return cmd
		}
		return p.answer(msg)
	case CommandResultMsg:
		_, assigned := msg.Result.(cmds.Assigned)
		if assigned && msg.Err == nil && p.stopped {
			return p.refresh()
		}
	}
	return nil
}

// forget takes what is shown away, and says why there is none.
func (p *VariablesPane) forget() {
	p.gen++
	p.Clear()
	p.say()
}

// say sets the notice that goes with the state of the program, for the pane that has no rows.
func (p *VariablesPane) say() {
	text := ""
	switch p.env.Session().State().Kind {
	case client.StateNotStarted:
		text = "the program has not started"
	case client.StateRunning:
		text = "the program is running"
	case client.StateExited:
		text = "the program has exited"
	case client.StateDisconnected:
		text = "not connected to the debuggee"
	}
	p.SetNotice(text, false)
}

// reload takes what is shown away, because it is not what the session has now, and reads it again if the pane
// is visible; if it is not, it does when it becomes.
func (p *VariablesPane) reload() tea.Cmd {
	p.forget()
	p.dirty = true
	return p.refresh()
}

// refresh asks for the scopes of the selected frame, if the pane is visible, and the program is stopped with a
// frame selected; the rows that it has stay until the answer replaces them.
func (p *VariablesPane) refresh() tea.Cmd {
	if !p.visible {
		p.dirty = true
		return nil
	}
	p.dirty = false
	s := p.env.Session()
	frame, ok := s.SelectedFrame()
	if s.State().Kind != client.StateStopped || !p.stopped || !ok {
		p.forget()
		if s.State().Kind == client.StateStopped && p.stopped {
			p.SetNotice("no frame is selected", false)
		}
		return nil
	}
	p.gen++
	p.own++
	p.SetNotice("… loading", false)
	tag := variablesScopesTag{gen: p.gen, key: variablesFrameKey(s, frame)}
	return p.env.Async(PaneVariables, tag, func(ctx context.Context) (any, error) {
		var scopes []dap.Scope
		err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
			if conn == nil {
				return variablesErrNoConn
			}
			var err error
			scopes, err = conn.Scopes(ctx, frame.Id)
			return err
		})
		return scopes, err
	})
}

// variablesFrameKey says which frame this is, across the stops: the coroutine, how far it is from the
// bottom of the stack, and the function. The ids of the frames do not last, and the same name in another
// frame is another variable.
func variablesFrameKey(s Session, f dap.StackFrame) string {
	sel := s.Selection()
	return strconv.Itoa(sel.Coroutine) + "/" + strconv.Itoa(s.Stack().Total-sel.Frame) + "/" + f.Name
}

// answer handles the answers to the requests of the pane that are not the tree's.
func (p *VariablesPane) answer(msg ResponseMsg) tea.Cmd {
	p.own = max(p.own-1, 0)
	switch tag := msg.Tag.(type) {
	case variablesScopesTag:
		return p.onScopes(tag, msg)
	case variablesSetTag:
		return p.onSet(tag, msg)
	case variablesWatchTag:
		return p.onWatchpoint(tag, msg)
	}
	return nil
}

// onScopes makes the roots of the tree of the scopes of the frame, or says why there are none.
func (p *VariablesPane) onScopes(tag variablesScopesTag, msg ResponseMsg) tea.Cmd {
	if tag.gen != p.gen {
		return nil
	}
	if msg.Err != nil {
		p.Clear()
		p.SetNotice(treeErrorText(msg.Err), true)
		return nil
	}
	scopes, _ := msg.Value.([]dap.Scope)
	var roots []TreeNode
	for _, s := range scopes {
		if s.Name != variablesILStack {
			roots = append(roots, variablesScopeNode(s))
		}
	}
	p.SetNotice("", false)
	if len(roots) == 0 {
		p.SetNotice("the frame has no variables", false)
	}
	return p.SetRoots(tag.key, roots)
}
