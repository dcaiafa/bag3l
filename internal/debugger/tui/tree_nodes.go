package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// This file is the inside of Tree: the nodes that it makes of what the pane says, how a node is
// expanded and its children fetched, what is remembered across the stops, and the rows that it
// shows.

// treeNode is a node of the tree, with what the tree knows of it besides what the pane said.
type treeNode struct {
	data   TreeNode
	parent *treeNode
	kids   []*treeNode // The children that were fetched, in order.

	depth   int
	path    []string // The keys from the root, and pathKey the same joined: what the node is remembered by.
	pathKey string

	// What is drawn, made safe once, here.
	name, value, typ, failure string
	nameW                     int // The width of the column of names of the group of siblings that it is in.

	open    bool
	loading bool   // A request for children is in flight.
	loaded  bool   // The first page of the children has come.
	err     string // Why the last request failed, until the next one starts.
	total   int    // How many children it has, if known: 0 if not.
	changed bool   // The value is not what it was at the stop before.
}

// expandable says that the node has children to show.
func (n *treeNode) expandable() bool { return n.data.Expandable || n.data.Children > 0 }

// treeState is what the tree remembers of a path that the user (or the first showing) decided.
type treeState struct {
	open   bool
	loaded int // How many children were loaded, so that the next stop restores as many.
}

// treeAnchor is where the cursor was when the nodes were replaced: the row it was on, and how far
// from the top of the window.
type treeAnchor struct {
	path   []string
	kind   treeRowKind
	offset int
}

// treeLoadTag tags the requests of the tree: which generation of the nodes made it, for which node,
// and how many children it asked for.
type treeLoadTag struct {
	gen   uint64
	node  *treeNode
	count int
}

// treeRowKind is what a row of the tree is.
type treeRowKind uint8

const (
	treeRowNode    treeRowKind = iota // A node.
	treeRowLoading                    // "… loading": the first page of the children of node has not come.
	treeRowMore                       // "… 4,900 more": the node has more children than were fetched.
	treeRowError                      // The request for the children of node failed.
)

// treeRow is a row: a node, or one of the rows that belong to a node that is open, which is node.
type treeRow struct {
	kind treeRowKind
	node *treeNode
}

// treeSameRow says that row r is the row that was, for the cursor: the row of the same node, and, for the rows that
// follow the children of a node (loading, more, an error), the one that the node has, which is another of the
// three as its request goes on: the error that Enter asks again for is "loading" and then the children.
func treeSameRow(r, was treeRow) bool {
	return r.node == was.node && (r.kind == was.kind || (r.kind != treeRowNode && was.kind != treeRowNode))
}

// adopt makes the nodes that specs say, children of parent (the roots if it is nil), and returns them.
// The ones that are to be open and have children get their first request, which is appended to cmds.
func (t *Tree) adopt(parent *treeNode, specs []TreeNode, cmds *[]tea.Cmd) []*treeNode {
	nodes := make([]*treeNode, 0, len(specs))
	for _, spec := range specs {
		n := t.newNode(parent, spec)
		nodes = append(nodes, n)
		if n.open {
			*cmds = append(*cmds, t.startLoad(n, t.restoreCount(n)))
		}
	}
	return nodes
}

// newNode makes the node for spec, and says whether it is open and whether its value changed.
func (t *Tree) newNode(parent *treeNode, spec TreeNode) *treeNode {
	key := SanitizeText(spec.Key)
	if spec.Key == "" {
		key = SanitizeText(spec.Name)
	}
	n := &treeNode{
		data:    spec,
		parent:  parent,
		name:    SanitizeText(spec.Name),
		value:   SanitizeText(spec.Value),
		typ:     SanitizeText(spec.Type),
		failure: SanitizeText(spec.Err),
		total:   spec.Children,
	}
	if parent == nil {
		n.path = []string{key}
	} else {
		n.depth = parent.depth + 1
		n.path = append(slices.Clone(parent.path), key)
	}
	n.pathKey = strings.Join(n.path, "\x00") // Sanitized text has no NUL: no two paths make one key.
	n.open = spec.Open
	st, known := t.state[n.pathKey]
	if known {
		n.open = st.open
	}
	n.open = n.open && n.expandable()
	n.changed = t.see(n)
	return n
}

// see records the value of the node for the next stop, and says whether it is not what it was at the
// stop before, if the node was shown then (with the same key).
func (t *Tree) see(n *treeNode) bool {
	shown := n.value
	if n.failure != "" {
		shown = "! " + n.failure
	}
	k := t.key + "\x00" + n.pathKey
	before, ok := t.prev[k]
	if shown != "" || ok {
		t.cur[k] = shown
	}
	return ok && before != shown
}

// restoreCount is how many children to ask for when a node is made open: a page, or as many as it had
// loaded when it was last seen, if more.
func (t *Tree) restoreCount(n *treeNode) int {
	count := t.pageSize
	st, ok := t.state[n.pathKey]
	if ok && st.loaded > count {
		count = min(st.loaded, treeMaxRestore)
	}
	return count
}

// remember records what the user has done with the node: whether it is open, and how many children it has.
func (t *Tree) remember(n *treeNode) {
	t.state[n.pathKey] = treeState{open: n.open, loaded: len(n.kids)}
}

// startLoad returns the request for the next count children of n, and marks it as waiting for them.
func (t *Tree) startLoad(n *treeNode, count int) tea.Cmd {
	n.loading = true
	n.err = ""
	t.pending++
	req := TreeLoad{Ref: n.data.Ref, Start: len(n.kids), Count: count}
	load := t.load
	return t.env.Async(t.pane, treeLoadTag{gen: t.gen, node: n, count: count}, func(ctx context.Context) (any, error) {
		nodes, err := load(ctx, req)
		return nodes, err
	})
}

// toggle expands or collapses the node that the cursor is on, or asks again for the children of the node
// whose "more" row or error it is on.
func (t *Tree) toggle() tea.Cmd {
	r, ok := t.cursorRow()
	if !ok {
		return nil
	}
	switch r.kind {
	case treeRowNode:
		return t.toggleNode(r.node)
	case treeRowMore, treeRowError:
		return t.loadMore(r.node)
	}
	return nil
}

func (t *Tree) toggleNode(n *treeNode) tea.Cmd {
	if n.open {
		t.collapse(n)
		return nil
	}
	return t.expand(n)
}

// expand opens a node, and asks for its children unless it has them already.
func (t *Tree) expand(n *treeNode) tea.Cmd {
	if n.open || !n.expandable() {
		return nil
	}
	n.open = true
	n.err = ""
	var cmd tea.Cmd
	if !n.loaded && !n.loading {
		cmd = t.startLoad(n, t.pageSize)
	}
	t.remember(n)
	t.rebuild()
	return cmd
}

// collapse closes a node. Its children stay, and are shown again if it is opened in the same stop.
func (t *Tree) collapse(n *treeNode) {
	if !n.open {
		return
	}
	n.open = false
	n.err = ""
	t.remember(n)
	t.rebuild()
}

// loadMore asks for the next page of the children of n, or asks again for the page that failed.
func (t *Tree) loadMore(n *treeNode) tea.Cmd {
	if n.loading {
		return nil
	}
	cmd := t.startLoad(n, t.pageSize)
	t.rebuild()
	return cmd
}

// right is nav.right: expand the node, or go to its first child if it is open; on the row of "more" or of
// an error it asks again.
func (t *Tree) right() tea.Cmd {
	r, ok := t.cursorRow()
	if !ok {
		return nil
	}
	switch r.kind {
	case treeRowNode:
		n := r.node
		switch {
		case !n.expandable():
		case !n.open:
			return t.expand(n)
		case len(n.kids) > 0:
			t.sc.SetCursor(t.sc.Cursor() + 1) // The first child is the next row.
		}
	case treeRowMore, treeRowError:
		return t.loadMore(r.node)
	}
	return nil
}

// left is nav.left: collapse the node, or go to its parent if it is closed; from a row of the children of a node
// (the more row, an error) go to the node.
func (t *Tree) left() tea.Cmd {
	r, ok := t.cursorRow()
	if !ok {
		return nil
	}
	n := r.node
	switch {
	case r.kind != treeRowNode:
		t.goTo(n)
	case n.open:
		t.collapse(n)
	case n.parent != nil:
		t.goTo(n.parent)
	}
	return nil
}

// goTo puts the cursor on the row of the node.
func (t *Tree) goTo(n *treeNode) {
	i := t.indexOf(treeRowNode, n)
	if i >= 0 {
		t.sc.SetCursor(i)
	}
}

// indexOf returns the position of the row of that kind that belongs to n, or -1.
func (t *Tree) indexOf(kind treeRowKind, n *treeNode) int {
	return slices.IndexFunc(t.rows, func(r treeRow) bool { return r.kind == kind && r.node == n })
}

// cursorRow returns the row that the cursor is on.
func (t *Tree) cursorRow() (treeRow, bool) {
	if len(t.rows) == 0 {
		return treeRow{}, false
	}
	return t.rows[min(t.sc.Cursor(), len(t.rows)-1)], true
}

// walk calls f for every node of the trees of nodes, each before its children.
func (t *Tree) walk(nodes []*treeNode, f func(n *treeNode)) {
	for _, n := range nodes {
		f(n)
		t.walk(n.kids, f)
	}
}

// rebuild makes the rows again, after the nodes or what is open changed, and keeps the cursor on the row
// that it was on: on the node, if its row is gone (a "more" row that came to be children), or on the
// closest node that is shown.
func (t *Tree) rebuild() {
	was, had := t.cursorRow()
	t.rows = t.rows[:0]
	t.appendRows(t.roots)
	t.sc.SetRows(len(t.rows))
	if t.applyAnchor() || !had {
		return
	}
	for n := was.node; n != nil; n = n.parent {
		was.node = n
		i := slices.IndexFunc(t.rows, func(r treeRow) bool { return treeSameRow(r, was) })
		if i < 0 {
			i = t.indexOf(treeRowNode, n)
		}
		if i >= 0 {
			t.sc.SetCursor(i)
			return
		}
		was.kind = treeRowNode
	}
}

// appendRows appends the rows of a group of siblings, and of what is under the ones that are open.
func (t *Tree) appendRows(nodes []*treeNode) {
	w := 0
	for _, n := range nodes {
		w = max(w, ansi.StringWidth(n.name))
	}
	w = min(w, treeNameCap)
	for _, n := range nodes {
		n.nameW = w
		t.rows = append(t.rows, treeRow{kind: treeRowNode, node: n})
		if !n.open {
			continue
		}
		t.appendRows(n.kids)
		switch {
		case n.err != "":
			t.rows = append(t.rows, treeRow{kind: treeRowError, node: n})
		case n.loading && !n.loaded:
			t.rows = append(t.rows, treeRow{kind: treeRowLoading, node: n})
		}
		if n.loaded && n.total > len(n.kids) {
			t.rows = append(t.rows, treeRow{kind: treeRowMore, node: n})
		}
	}
}

// captureAnchor records where the cursor is, to put it back when the nodes that it was on come again. It does
// nothing if a place is waiting to be found already (the nodes were replaced twice before it was).
func (t *Tree) captureAnchor() {
	r, ok := t.cursorRow()
	if t.anchor != nil || !ok {
		return
	}
	lo, _ := t.sc.Visible()
	t.anchor = &treeAnchor{path: r.node.path, kind: r.kind, offset: t.sc.Cursor() - lo}
}

// applyAnchor puts the cursor on the row that it was on before the nodes were replaced, and at the same
// place in the window, if that row is there. If it is not, it settles for the node of the row, or the
// closest of the nodes that it was in that is, which is where the cursor goes until the children that it
// was on come. It reports whether it was the row itself, which ends the search.
func (t *Tree) applyAnchor() bool {
	a := t.anchor
	if a == nil {
		return false
	}
	exact := slices.IndexFunc(t.rows, func(r treeRow) bool {
		return slices.Equal(r.node.path, a.path) && (r.kind == a.kind || (r.kind != treeRowNode && a.kind != treeRowNode))
	})
	i := exact
	for n := len(a.path); i < 0 && n > 0; n-- {
		i = slices.IndexFunc(t.rows, func(r treeRow) bool { return r.kind == treeRowNode && slices.Equal(r.node.path, a.path[:n]) })
	}
	if i < 0 {
		return false
	}
	t.sc.SetCursor(i)
	lo, _ := t.sc.Visible()
	t.sc.ScrollBy(i - min(a.offset, max(t.h-1, 0)) - lo)
	if exact >= 0 {
		t.anchor = nil
	}
	return exact >= 0
}

// settle ends the search for the cursor's place when nothing is left to come that could bring it.
func (t *Tree) settle() {
	if t.pending == 0 {
		t.anchor = nil
	}
}
