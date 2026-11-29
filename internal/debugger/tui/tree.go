package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// This file is the public side of Tree, the widget that the Variables, Watch and IL Stack panes share
// (spec 16.2): its types and its methods. tree_nodes.go has the nodes, what they remember across the
// stops and how they are loaded, and tree_draw.go the rows.

// The numbers of the tree.
const (
	// treePageSize is how many children a node asks for at a time: the first page when it is expanded,
	// and each page that "… N more" fetches.
	treePageSize = 100

	// treeMaxRestore is the most children that one request asks for when it restores a node that had
	// more than a page of them loaded before the stop (the debuggee gives no more than this in one page).
	treeMaxRestore = 10000

	// treeNameCap is the widest that the column of the names grows: the names of a group of siblings are
	// padded to the widest, so that their values line up, and a name that is wider than this pushes only
	// its own value.
	treeNameCap = 24

	// treeGutter is the width of the cells at the left of every row that say that the value changed.
	treeGutter = 1
)

// TreeConfig is the input to NewTree. It is not retained.
type TreeConfig struct {
	// Env is the Env that the pane was made with, and is required.
	Env *Env

	// Pane is the pane that owns the tree, and is required: the answers to the requests of the tree are
	// delivered to it, as ResponseMsg, and it hands them to HandleResponse.
	Pane PaneID

	// Load fetches children, and is required. The tree calls it, when the user expands a node that has
	// children (or an earlier stop had it expanded), on a goroutine of its own, with the context of
	// Env.Async (it is cancelled when the program runs or the selection changes, and by Ctrl-C), and
	// shows a "… loading" row until it returns. It must not touch the pane or the tree, which belong to
	// the goroutine of the program: everything it needs is in req, which holds nothing that is
	// shared. It returns the children req asks for, in order, or an error, which the tree shows in a row
	// under the node ("! cancelled", "! the reference is stale").
	Load func(ctx context.Context, req TreeLoad) ([]TreeNode, error)

	// PageSize is how many children the tree asks for at a time: 100 if it is not positive.
	PageSize int
}

// TreeLoad is a request for children, as the tree makes it to TreeConfig.Load: a page of the children of
// one node.
type TreeLoad struct {
	// Ref is the Ref of the node whose children are wanted: whatever the pane put there when it made
	// the node (a variablesReference, an expression). It is shared with the tree, so a pane gives a value
	// that nothing changes.
	Ref any

	// Start is the position of the first child wanted, counted from 0: the number of children that the
	// tree has of the node already.
	Start int

	// Count is how many are wanted: the page size, or more for a node that is restored with the
	// children that it had at the stop before. The pane may return fewer (the node has no more).
	Count int
}

// TreeNode is what a pane says of one node of a Tree: it makes them for SetRoots, and returns them from
// Load for the children, and gets them back, as they were, from Tree.Cursor. The text is the debuggee's
// and is given as it is: the tree makes it safe to draw (SanitizeText) and the pane makes it safe when
// it shows it itself (a message on the status bar goes through Env.Flash, which does).
type TreeNode struct {
	// Name is the first column of the row: the name of a variable, a watch expression, the slot of the
	// stack ("1 local n"). The names of a group of siblings are padded to the widest, so that the values
	// line up.
	Name string

	// Key says which node it is among its siblings, for what the tree remembers across the stops (that
	// the user opened it, the value it had): it is Name if it is empty. Siblings have different keys
	// (two with the same share what is remembered), and what a node is called is its key: a name that
	// changes, which the pane should not make the key, makes a node that the tree has not seen.
	Key string

	// Value is the text of the value as the debuggee summarizes it, which the tree draws after the name
	// (and bold, with a "*" at the left of the row, if it is not what it was at the stop before). It is
	// empty for a node that has none, such as a scope.
	Value string

	// Type is the type hint, drawn dim after the value. It may be empty.
	Type string

	// Err says why the node has no value (a watch expression that does not compile): the tree draws it
	// in place of the Value and the Type, as an error, with "!" in front of it, so that the state is in
	// the text and not in a color. It is for one line, the first of the error.
	Err string

	// Expandable says that the node has children, which the tree asks Load for the first time that the
	// node is expanded. A node that has Children is expandable too.
	Expandable bool

	// Children is how many children the node has, when the pane knows it: it is what the row that
	// follows the children ("… 4,900 more") counts, and it is the end of the paging. If it is 0 and the
	// node is Expandable, the first page that Load returns is all of them.
	Children int

	// Open makes the node expanded the first time that the tree sees its path, which is what Locals is
	// in the Variables pane. After that what the user did to it is remembered (see Tree).
	Open bool

	// Ref is the pane's own data about the node, which the tree does not look at: Load gets it back
	// in TreeLoad.Ref, and the pane in Tree.Cursor, with the same value, which it makes of the answers of
	// the debuggee (the variablesReference of the node's own children, the name that setVariable takes,
	// whether it can be assigned).
	Ref any
}

// TreeEntry is the node that the cursor is on, as Tree.Cursor reports it: the node as the pane made it, and
// where it is.
type TreeEntry struct {
	TreeNode

	// Parent is the node that it is a child of, as the pane made it, or nil for a root. It is what a
	// request about the node needs: setVariable and dataBreakpointInfo name the variable by the reference
	// of the container and its own name.
	Parent *TreeNode

	// Path is the keys of the nodes from the root to this one, and Depth how far from the root it is
	// (0 for a root).
	Path  []string
	Depth int

	// Changed says that the node had another value at the stop before.
	Changed bool
}

// Tree is the expandable tree of the panes that show values that have parts (Variables, Watch and IL Stack,
// spec 16.2): a row for each node, with its name, its value and a type hint dimmed after it, an arrow that
// says whether it has children and whether they are shown, and children that are fetched from the debuggee
// only when the node is expanded, a page at a time. It draws and navigates with a Scroller, so the
// navigation of every pane (spec 16.3: the cursor keys, half pages, "gg", "G", "zz", the wheel, and the search
// with "/", "n" and "N") is what it has, and it keeps what a stop must not lose: which nodes the user
// opened, where the cursor was, and the values that the stop before showed, to point out the ones that changed.
// It is used from the goroutine of the program, as a pane is.
//
// # What a pane does
//
// The pane embeds a *Tree, as a pane that shows rows embeds a *Scroller: that gives it SetSize, SetFocused,
// View, StatusHint and HandleMouse, which are what Pane, StatusHinter and MouseHandler want of it, and it
// adds ID, Title and Update, and a Handle that takes its own actions first and gives the rest to Tree.Handle
// (which carries out tree.toggle, nav.left and nav.right, and gives the rest to the Scroller) and returns its
// answer, so that a pane declines what the tree declines.
//
//	p := &watchPane{}
//	p.Tree = NewTree(TreeConfig{Env: env, Pane: PaneWatch, Load: p.load})
//
// Update does the following with the messages (Pane documents when each arrives):
//
//   - ResponseMsg: it calls HandleResponse first, which says whether the answer was a request of the tree
//     (an answer to Load), and goes on to its own requests if it was not.
//   - when the program stops, and the pane is visible: it asks the debuggee for the roots (Env.Async), and
//     gives them to SetRoots when the answer comes. Before that, once for each stop, it calls NextStop.
//   - when the program runs, or the selection changes: Clear, which empties the tree and keeps what it
//     remembers, and SetNotice for what is to be said in place of rows ("the program is running").
//
// Every tea.Cmd that SetRoots, Handle, HandleMouse and HandleResponse return is a request that Env made
// (Env.Async): the pane returns it from Update or Handle, or it is never answered.
//
// # What the tree remembers
//
// A node is known by its path: the Keys of the nodes from the root. The tree remembers by path, for the life of
// the Tree, whether the user expanded or collapsed a node and how many of its children were loaded, and so
// when the roots are set again for the next stop (SetRoots) the nodes that were open are opened and their
// children asked for again, as many as were loaded, down to the last: stepping does not collapse what was
// opened. The place of the cursor is kept as well, by the path of its row and where in the window it was, and
// is put back as the children that were open come in. A node that has not been seen before is open if its
// TreeNode.Open says so.
//
// The tree also remembers the Value of every node that it showed, by path and by the key of the SetRoots
// that made it (the frame that the values are of: another frame is not compared), for the stop before the
// present one (NextStop moves on to the next), and a node whose value is not what it was is marked as
// changed: a "*" in the first cell of its row and its value in bold, which is not a color alone, and survives
// NO_COLOR. A node that was not shown at the stop before is not marked.
//
// # What is drawn
//
// A row is the gutter (a "*" for a value that changed), two cells of indentation for each level, the arrow
// ("▾" open, "▸" closed, nothing for a node with no children), the name, the value and the type hint. Under
// an expanded node come its children and then, if it has more of them than were fetched, the row "… 4,900
// more", which Enter (or a click) turns into the request for the next page, with the cursor on the first
// child that comes; while a request is in flight the row says "… loading", and when it fails the row is the
// error ("! cancelled"), and Enter on it asks again. h (or Left) collapses an open node, and goes to the
// parent of a closed one; l (or Right) expands a closed node, and goes to the first child of an open one;
// Enter and Space toggle. A click on the arrow does what Enter does, a click on a row puts the cursor there,
// and one on the "more" row, or on an error, asks again.
type Tree struct {
	env      *Env
	theme    *Theme
	pane     PaneID
	load     func(ctx context.Context, req TreeLoad) ([]TreeNode, error)
	pageSize int
	sc       *Scroller

	w, h int

	// The nodes, and the rows that are shown of them: the roots, and each open node followed by its
	// children and the rows that belong to it.
	roots []*treeNode
	rows  []treeRow

	// gen is the generation of the nodes: it moves when they are replaced, and the answer to a request
	// of an earlier one is ignored. pending is how many requests of this generation have not been answered.
	gen     uint64
	pending int

	// key is the key of the SetRoots that made the nodes (the frame), part of what a value is remembered by.
	key string

	// state is what the user did to each path, and the values: prev those of the stop before, and cur those
	// of this one, by key and path.
	state map[string]treeState
	prev  map[string]string
	cur   map[string]string

	// anchor is where the cursor was when the nodes were replaced, and is put back as they come in.
	anchor *treeAnchor

	// notice is what is said in place of rows while there are none.
	notice       string
	noticeFailed bool
}

// NewTree returns a tree with no nodes and no size. It panics if cfg has no Env, no Load or no Pane.
func NewTree(cfg TreeConfig) *Tree {
	if cfg.Env == nil || cfg.Load == nil || cfg.Pane == "" {
		panic("tui: a Tree needs an Env, a Pane and a Load")
	}
	t := &Tree{
		env:      cfg.Env,
		theme:    cfg.Env.Theme(),
		pane:     cfg.Pane,
		load:     cfg.Load,
		pageSize: cfg.PageSize,
		state:    make(map[string]treeState),
		prev:     make(map[string]string),
		cur:      make(map[string]string),
	}
	if t.pageSize <= 0 {
		t.pageSize = treePageSize
	}
	t.sc = NewScroller(ScrollerConfig{
		Env:       cfg.Env,
		Row:       func(i, _ int) string { return t.line(i) },
		Text:      func(i int) string { return t.plain(i) },
		NoHScroll: true,
	})
	t.sc.SetGutter(treeGutter)
	return t
}

// SetSize gives the size of the content area of the pane, as Pane.SetSize does.
func (t *Tree) SetSize(w, h int) {
	t.w, t.h = max(w, 0), max(h, 0)
	t.sc.SetSize(w, h)
}

// SetFocused says whether the pane has the focus: the cursor row is in reverse video if it has.
func (t *Tree) SetFocused(focused bool) { t.sc.SetFocused(focused) }

// StatusHint is what the status bar shows at the right while the pane has the focus: the position of the
// cursor ("Ln 3/12"), or the search.
func (t *Tree) StatusHint() string { return t.sc.StatusHint() }

// SetRoots replaces the nodes of the tree by roots, which is what a pane does when it has what is at the top
// for a stop: the scopes of the frame, the watch expressions, the slots of the stack. key says which state
// the values are of (the selected frame, for Variables), and the values that the stop before showed are
// compared only with those that were shown with the same key. The nodes that the user had open (and the roots
// with Open, the first time) are opened, and their children asked for, in the commands that it returns, and
// the cursor goes back to the node that it was on as they arrive. Whatever was asked for before is forgotten:
// its answers are ignored. It leaves the notice as it is: SetNotice("", false) takes it away.
func (t *Tree) SetRoots(key string, roots []TreeNode) tea.Cmd {
	t.captureAnchor()
	t.gen++
	t.pending = 0
	t.key = key
	var cmds []tea.Cmd
	t.roots = t.adopt(nil, roots, &cmds)
	t.rebuild()
	t.settle()
	return tea.Batch(cmds...)
}

// Clear takes every node away, and keeps what the tree remembers (what the user opened, the values of the
// stop before, where the cursor was). It is what a pane does when what is shown is gone: the program ran, or
// the selection moved to another frame, which SetRoots follows. Whatever was asked for is forgotten.
func (t *Tree) Clear() {
	t.captureAnchor()
	t.gen++
	t.pending = 0
	t.roots = nil
	t.rebuild()
}

// NextStop says that the program has run and stopped again: the values that were shown since the last
// call are the ones that the next are compared with, and the ones before them are forgotten. A pane calls it
// once for each stop, at the client.Stopped that follows a client.StateChanged that left the stopped state,
// and before the SetRoots of that stop; for a selection that moves within a stop it does not.
func (t *Tree) NextStop() {
	t.prev, t.cur = t.cur, make(map[string]string)
}

// Abandon ends the requests that are in flight without taking the nodes away, which a pane does when the
// answers will not come but what is shown stays: the connection was lost. The nodes that were waiting for
// their children show reason as an error, in place of "… loading".
func (t *Tree) Abandon(reason string) {
	t.gen++
	t.pending = 0
	text := SanitizeText(reason)
	t.walk(t.roots, func(n *treeNode) {
		if n.loading {
			n.loading = false
			n.err = text
		}
	})
	t.rebuild()
}

// Busy says that requests of the tree are in flight: a pane shows it in its title ("Variables …").
func (t *Tree) Busy() bool { return t.pending > 0 }

// SetNotice sets the text that is drawn in the first row while the tree has no rows, in the dim paint, or as
// an error ("! text") if failed is set: "the program is running", "undefined: x". An empty text takes it
// away. It is not shown over rows.
func (t *Tree) SetNotice(text string, failed bool) {
	t.notice, t.noticeFailed = SanitizeText(text), failed
}

// Cursor returns the node that the cursor is on. It reports false if there is no node there: the tree has no
// rows, or the cursor is on a row that is not a node ("… 4,900 more", "… loading", an error).
func (t *Tree) Cursor() (TreeEntry, bool) {
	r, ok := t.cursorRow()
	if !ok || r.kind != treeRowNode {
		return TreeEntry{}, false
	}
	return t.entry(r.node), true
}

// Handle carries out the actions of a tree for the focused pane: tree.toggle (Enter, Space), nav.right ("l",
// Right) and nav.left ("h", Left) as the documentation of Tree says, and gives the rest to the Scroller (the
// navigation, the search, cancel), whose answer it returns: the pane returns it too, so that it declines
// what the tree declines. The command is a request for children, or the prompt of the search.
func (t *Tree) Handle(a Action) (bool, tea.Cmd) {
	t.anchor = nil // The user is moving: the cursor stays where they put it.
	switch a.ID {
	case ActTreeToggle:
		return true, t.toggle()
	case ActNavRight:
		return true, t.right()
	case ActNavLeft:
		return true, t.left()
	}
	return t.sc.Handle(a)
}

// HandleMouse is what MouseHandler wants: the wheel scrolls by PaneMouse.Delta lines, a click puts the cursor
// on the row, and one on the arrow of a node (its cell and the one after it) toggles it, and one on the row
// of "… N more", or on an error, asks for the page again.
func (t *Tree) HandleMouse(ev PaneMouse) tea.Cmd {
	t.anchor = nil
	if ev.Button == tea.MouseWheelUp || ev.Button == tea.MouseWheelDown {
		t.sc.ScrollBy(ev.Delta)
		return nil
	}
	lo, hi := t.sc.Visible()
	i := lo + ev.Y
	if ev.Y < 0 || i >= hi {
		return nil
	}
	t.sc.SetCursor(i)
	r := t.rows[i]
	switch r.kind {
	case treeRowNode:
		x := treeGutter + 2*r.node.depth
		if r.node.expandable() && ev.X >= x && ev.X <= x+1 {
			return t.toggleNode(r.node)
		}
	case treeRowMore, treeRowError:
		return t.loadMore(r.node)
	}
	return nil
}

// HandleResponse is what a pane does first with every ResponseMsg that it gets: it takes the answers to the
// requests that the tree made (the children of a node, from Load), puts the nodes in, and reports true, with
// the commands for the children that were open before and are now to be fetched. It reports false for any
// other answer, which is the pane's. An answer to a request of nodes that are gone (SetRoots, Clear) is
// taken, and nothing is done with it.
func (t *Tree) HandleResponse(msg ResponseMsg) (bool, tea.Cmd) {
	tag, ok := msg.Tag.(treeLoadTag)
	if !ok {
		return false, nil
	}
	if tag.gen != t.gen {
		return true, nil
	}
	t.pending = max(t.pending-1, 0)
	n := tag.node
	n.loading = false
	if msg.Err != nil {
		n.err = treeErrorText(msg.Err)
		t.rebuild()
		t.settle()
		return true, nil
	}
	nodes, _ := msg.Value.([]TreeNode)
	var cmds []tea.Cmd
	n.err = ""
	first := len(n.kids) // The first child of this page.
	r, onTail := t.cursorRow()
	onTail = onTail && r.kind != treeRowNode && r.node == n
	n.kids = append(n.kids, t.adopt(n, nodes, &cmds)...)
	n.loaded = true
	if len(nodes) == 0 || (n.total == 0 && len(nodes) < tag.count) {
		n.total = len(n.kids) // There are no more: the page was short, or empty.
	}
	t.remember(n)
	t.rebuild()
	if onTail && len(n.kids) > first {
		t.goTo(n.kids[first]) // The row of "more", or of the error, was where the page is: the cursor goes to the first of it.
	}
	t.settle()
	return true, tea.Batch(cmds...)
}

// treeErrorText returns the text of an error of a request, for one line: "cancelled" for one that Ctrl-C or the
// end of the stop cut short, the first line of what the debuggee said for an error response (the problem of
// an expression, the message of a runtime error), and else the text of the error. It is made safe to show.
func treeErrorText(err error) string {
	if errors.Is(err, context.Canceled) || errors.Is(err, client.ErrCancelled) {
		return "cancelled"
	}
	text := err.Error()
	var re *client.RequestError
	if errors.As(err, &re) {
		switch {
		case re.Format != "":
			text = re.Format
		case re.Message != "":
			text = re.Message
		}
	}
	line, _, _ := strings.Cut(text, "\n")
	return SanitizeText(strings.TrimSpace(line))
}

// entry returns the TreeEntry of a node.
func (t *Tree) entry(n *treeNode) TreeEntry {
	e := TreeEntry{TreeNode: n.data, Path: slices.Clone(n.path), Depth: n.depth, Changed: n.changed}
	if n.parent != nil {
		parent := n.parent.data
		e.Parent = &parent
	}
	return e
}
