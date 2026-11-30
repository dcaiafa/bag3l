package tui

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// This file is how the rows of a Tree are drawn: the parts that each is made of (the text and the paint),
// which are painted for the screen and plain for the search, so that what the search finds is where it is
// drawn.

// treePart is a piece of a row: some text in one paint.
type treePart struct {
	text  string
	paint Paint
}

// Marks and words of the rows.
const (
	treeOpen    = "▾"
	treeClosed  = "▸"
	treeChanged = "*"
	treeLoading = "… loading"
	treeFailed  = "! "
)

// View draws the content area, as Pane.View does: the rows in the window, or, if there are none, the notice
// (SetNotice) in the first row.
func (t *Tree) View() string {
	if len(t.rows) > 0 || t.notice == "" {
		return t.sc.View()
	}
	if t.w <= 0 || t.h <= 0 {
		return ""
	}
	text, paint := t.notice, t.theme.Dim
	if t.noticeFailed {
		text, paint = treeFailed+text, t.theme.Error
	}
	blank := strings.Repeat(" ", t.w)
	lines := make([]string, t.h)
	for i := range lines {
		lines[i] = blank
	}
	first := ansi.Truncate(" "+text, t.w, "…")
	lines[0] = paint.Apply(first) + strings.Repeat(" ", t.w-ansi.StringWidth(first))
	return strings.Join(lines, "\n")
}

// line returns row i as the screen draws it: the gutter, which has the mark of a value that changed, and the
// parts, painted.
func (t *Tree) line(i int) string {
	r := t.rows[i]
	var sb strings.Builder
	if r.kind == treeRowNode && r.node.changed {
		sb.WriteString(t.theme.Warning.Apply(treeChanged))
	} else {
		sb.WriteByte(' ')
	}
	for _, p := range t.parts(r) {
		sb.WriteString(p.paint.Apply(p.text))
	}
	return sb.String()
}

// plain returns the text of row i, which is what the search looks in: the parts, with no paint and
// without the gutter.
func (t *Tree) plain(i int) string {
	var sb strings.Builder
	for _, p := range t.parts(t.rows[i]) {
		sb.WriteString(p.text)
	}
	return sb.String()
}

// parts returns what a row is made of, after the gutter.
func (t *Tree) parts(r treeRow) []treePart {
	n := r.node
	th := t.theme
	if r.kind != treeRowNode {
		// The rows that belong to a node are drawn where its children are, with no arrow.
		pad := treePart{text: strings.Repeat("  ", n.depth+1) + "  "}
		switch r.kind {
		case treeRowLoading:
			return []treePart{pad, {text: treeLoading, paint: th.Dim}}
		case treeRowMore:
			text := "… " + treeCount(n.total-len(n.kids)) + " more"
			if n.loading {
				text = treeLoading
			}
			return []treePart{pad, {text: text, paint: th.Dim}}
		}
		return []treePart{pad, {text: treeFailed + n.err, paint: th.Error}}
	}

	arrow := " "
	if n.expandable() {
		arrow = treeClosed
		if n.open {
			arrow = treeOpen
		}
	}
	parts := []treePart{{text: strings.Repeat("  ", n.depth) + arrow + " "}}

	// What follows the name: the value, or the reason that there is none, and the type hint.
	var rest []treePart
	switch {
	case n.failure != "":
		rest = append(rest, treePart{text: treeFailed + n.failure, paint: th.Error})
	case n.value != "":
		paint := Paint{}
		if n.changed {
			paint = th.Bold
		}
		rest = append(rest, treePart{text: n.value, paint: paint})
		if n.typ != "" {
			rest = append(rest, treePart{text: "  " + n.typ, paint: th.Dim})
		}
	case n.typ != "":
		rest = append(rest, treePart{text: n.typ, paint: th.Dim})
	}
	name := n.name
	if len(rest) > 0 {
		name += strings.Repeat(" ", max(n.nameW-ansi.StringWidth(name), 0)) + "  "
	}
	return append(append(parts, treePart{text: name}), rest...)
}

// treeCount returns n with a comma between the thousands: 4,900.
func treeCount(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
