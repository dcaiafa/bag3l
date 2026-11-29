package linemode

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// This file is the text of the answers of the commands that evaluate an expression
// (print, set, whatis, display, undisplay), and of the display expressions that a stop
// shows. What they hold is the debuggee's, and is passed through Sanitize.

// writePrinted writes the answer of print: the summary of the value on a line, and below
// it, indented, its parts, each on a line and with the parts of its own below it, as deep as
// the answer goes. A string that was asked for raw is its text as it is, whole.
func writePrinted(b *strings.Builder, p cmds.Printed) {
	v := p.Value
	if !v.Raw {
		writeNode(b, v, 0, 0)
		return
	}
	text := Sanitize(v.Value)
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	if v.Note != "" {
		b.WriteString(Sanitize(v.Note) + "\n")
	}
}

// writeNode writes a value on a line, "name = summary", or the summary alone for the one
// that has no name, indented two spaces for each level, and then its parts, whose names are
// aligned. A value that has more parts than were read says how many it left out.
func writeNode(b *strings.Builder, n cmds.ValueNode, level, nameWidth int) {
	indent := strings.Repeat("  ", level)
	if n.Name == "" {
		fmt.Fprintf(b, "%s%s\n", indent, Sanitize(n.Value))
	} else {
		fmt.Fprintf(b, "%s%-*s = %s\n", indent, nameWidth, Sanitize(n.Name), Sanitize(n.Value))
	}

	width := 0
	for _, c := range n.Children {
		width = max(width, utf8.RuneCountInString(Sanitize(c.Name)))
	}
	for _, c := range n.Children {
		writeNode(b, c, level+1, width)
	}
	if len(n.Children) > 0 && n.Total > len(n.Children) {
		fmt.Fprintf(b, "%s  (%d more not shown)\n", indent, n.Total-len(n.Children))
	}
}

// writeAssigned writes the answer of set: the lvalue and the value that it has now.
func writeAssigned(b *strings.Builder, a cmds.Assigned) {
	fmt.Fprintf(b, "%s = %s\n", Sanitize(a.Value.Name), Sanitize(a.Value.Value))
}

// writeTypeOf writes the answer of whatis: the type, and nothing else.
func writeTypeOf(b *strings.Builder, t cmds.TypeOf) {
	b.WriteString(Sanitize(t.TypeName) + "\n")
}

// writeDisplayAdded writes the answer of display: the display expression as a stop shows
// it, if it was evaluated, and otherwise only that it was added.
func writeDisplayAdded(b *strings.Builder, a cmds.DisplayAdded) {
	d := a.Display
	if d.Value == "" && d.Error == "" {
		fmt.Fprintf(b, "Display %d: %s\n", d.ID, Sanitize(d.Expr))
		return
	}
	writeDisplays(b, []cmds.Display{d})
}

// writeUndisplayed writes the answer of undisplay.
func writeUndisplayed(b *strings.Builder, u cmds.Undisplayed) {
	if len(u.IDs) == 0 {
		b.WriteString("No displays\n")
		return
	}
	fmt.Fprintf(b, "Deleted %s\n", idList("display", u.IDs))
}

// writeDisplays writes display expressions, each on a line as "1: n = 3", and for one that
// failed the reason in the place of the value: "2: x = <error: ...>". It is how a stop
// shows them, after its own lines (spec 17).
func writeDisplays(b *strings.Builder, list []cmds.Display) {
	for _, d := range list {
		value := Sanitize(d.Value)
		if d.Error != "" {
			value = "<error: " + Sanitize(d.Error) + ">"
		}
		fmt.Fprintf(b, "%d: %s = %s\n", d.ID, Sanitize(d.Expr), value)
	}
}
