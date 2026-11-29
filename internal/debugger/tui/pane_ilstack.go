package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/google/go-dap"
)

// ILStackPane is the IL Stack pane (spec 16.2, "Variables / Watch / IL Stack", and the IL scope of 10.1): the
// operand stack of the selected frame, the top first, a row for each slot of the frame's region of it, from its
// first argument to the top. A row has the index of the slot, its role (arg, local or tmp), the name of the variable
// it holds, for an argument and a local, and the value that the slot holds, as the debuggee shows it with no
// interpretation (a variable that closures share is a box, and is shown as one):
//
//	5 tmp          "a b c"
//	4 tmp          <native str.fields>
//	1 local n      0
//	0 arg   path   "notes.txt"
//
// A slot that holds a value that has parts (a list, a map, a closure, a box) is expanded as a variable is, with the
// same keys and the same mouse. It is a Tree (tree.go has what the user sees of it, what it remembers across the
// stops, and how a value that changed is shown: a slot is the same one at the next stop if it has the same index,
// role and name, whatever it holds).
//
// It reads the stack of the frame, which is the IL Stack scope of the frame (spec 10.1: a native frame has none), at
// each stop and when another frame or coroutine is selected, with Env.Async and Session.Query, which fails with
// client.ErrStale if the program ran meanwhile. It asks only while it is visible, and when it becomes visible, and
// not for a stop that came while it was hidden: it is on the screen in the il layout alone, and the scope is the
// expensive one of the frame, so a stop in source mode costs it nothing. While the program runs the pane says so and
// shows no rows, and when the connection ends it keeps what it showed. What it understands of the actions, besides
// the navigation and the expansion of the tree:
//
//   - value.edit ("e"): the prompt of the console line, "set 1 local n = ", with the value in it, and the text that
//     the user enters is a Bag3l expression, which the debuggee evaluates in the scope of the frame: setVariable
//     with the reference of the scope (of the value, for a part of one) and the name that the debuggee gave
//     the slot. The debuggee writes the raw slot, so a temporary that gets a value of the wrong type for the
//     instruction that uses it crashes the program; it refuses a slot that holds a box (the content of the box is
//     its child "value"), and the status bar says so. The stack is read again when it is done, since an expression
//     may change more than the slot.
//
// And of the messages, besides the notifications that move the state (client.Stopped, which is the trigger to read a
// stop, client.SelectionChanged, client.StateChanged, ResyncMsg and AreaMsg): the answers of its own requests, and the
// CommandResultMsg of a set that was made at the console, after which it reads the stack again.
type ILStackPane struct {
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

	// gen is the generation of the roots: the answer to a request for the stack of an earlier one is ignored.
	gen int

	// container is the reference of the scope that the slots are the variables of: what setVariable names a
	// slot by, as the slots are roots of the tree and have no parent.
	container int
}

var (
	_ Pane         = (*ILStackPane)(nil)
	_ StatusHinter = (*ILStackPane)(nil)
	_ MouseHandler = (*ILStackPane)(nil)
)

// ilstackReadTag tags the request for the stack of a frame.
type ilstackReadTag struct {
	gen int
	key string // Which frame: what the values are remembered by.
}

// ilstackRead is the answer to it: the IL Stack scope of the frame, and its slots.
type ilstackRead struct {
	none      bool // The frame has no such scope: it is a native one.
	container int  // The reference of the scope.
	total     int  // How many slots the scope has, which may be more than vars (the debuggee gives a page).
	vars      []dap.Variable
}

// NewILStackPane makes the pane. env is what it has of the root: keep it.
func NewILStackPane(env *Env) *ILStackPane {
	p := &ILStackPane{env: env, ran: true}
	s := env.Session()
	p.Tree = NewTree(TreeConfig{
		Env:  env,
		Pane: PaneILStack,
		Load: func(ctx context.Context, req TreeLoad) ([]TreeNode, error) { return variablesLoad(ctx, s, req) },
	})
	return p
}

// ID is PaneILStack.
func (p *ILStackPane) ID() PaneID { return PaneILStack }

// Title is "IL Stack", and "IL Stack …" while the pane waits for the debuggee.
func (p *ILStackPane) Title() string {
	if p.own > 0 || p.Busy() {
		return "IL Stack …"
	}
	return "IL Stack"
}

// Handle carries out the actions of the pane that are its own, and gives the rest to the tree.
func (p *ILStackPane) Handle(a Action) (bool, tea.Cmd) {
	if a.ID == ActEdit {
		return p.edit()
	}
	return p.Tree.Handle(a)
}

// Update handles the messages of the pane: see ILStackPane.
func (p *ILStackPane) Update(msg tea.Msg) tea.Cmd {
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
func (p *ILStackPane) forget() {
	p.gen++
	p.Clear()
	p.say()
}

// say sets the notice that goes with the state of the program, for the pane that has no rows.
func (p *ILStackPane) say() {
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

// reload takes what is shown away, because it is not what the session has now, and reads it again if the pane is
// visible; if it is not, it does when it becomes.
func (p *ILStackPane) reload() tea.Cmd {
	p.forget()
	p.dirty = true
	return p.refresh()
}

// refresh asks for the stack of the selected frame, if the pane is visible, and the program is stopped with a frame
// selected; the rows that it has stay until the answer replaces them.
func (p *ILStackPane) refresh() tea.Cmd {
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
	tag := ilstackReadTag{gen: p.gen, key: variablesFrameKey(s, frame)}
	return p.env.Async(PaneILStack, tag, func(ctx context.Context) (any, error) {
		var read ilstackRead
		err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
			if conn == nil {
				return variablesErrNoConn
			}
			scopes, err := conn.Scopes(ctx, frame.Id)
			if err != nil {
				return err
			}
			i := slices.IndexFunc(scopes, func(sc dap.Scope) bool { return sc.Name == variablesILStack })
			if i < 0 {
				read.none = true
				return nil
			}
			sc := scopes[i]
			read.container, read.total = sc.VariablesReference, sc.NamedVariables+sc.IndexedVariables
			if read.total == 0 {
				return nil
			}
			read.vars, err = conn.Variables(ctx, dap.VariablesArguments{VariablesReference: sc.VariablesReference})
			return err
		})
		return read, err
	})
}

// answer handles the answers to the requests of the pane that are not the tree's.
func (p *ILStackPane) answer(msg ResponseMsg) tea.Cmd {
	p.own = max(p.own-1, 0)
	switch tag := msg.Tag.(type) {
	case ilstackReadTag:
		return p.onRead(tag, msg)
	case ilstackSetTag:
		return p.onSet(tag, msg)
	}
	return nil
}

// onRead makes the roots of the tree of the slots of the frame, or says why there are none.
func (p *ILStackPane) onRead(tag ilstackReadTag, msg ResponseMsg) tea.Cmd {
	if tag.gen != p.gen {
		return nil
	}
	if msg.Err != nil {
		p.Clear()
		p.SetNotice(treeErrorText(msg.Err), true)
		return nil
	}
	read, _ := msg.Value.(ilstackRead)
	p.container = read.container
	roots := ilstackRoots(read.vars, read.total)
	p.SetNotice("", false)
	switch {
	case read.none:
		p.SetNotice("a native frame has no IL stack", false)
	case len(roots) == 0:
		p.SetNotice("the IL stack of the frame is empty", false)
	}
	return p.SetRoots(tag.key, roots)
}
