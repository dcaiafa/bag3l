package tui

import (
	"sort"

	"github.com/dcaiafa/bag3l/internal/parser"
)

// This file is what the inline values of the Source pane need to know of a file, which they read from its
// tokens: which variables a line assigns, and which lines are a function's own. There is no parser here, so it
// reads only what a statement starts with, which is enough for both. A file that did not lex has neither.

// sourceBody is the body of a function that the file declares: the offsets in the text that was lexed of its
// opening brace and of the end of its closing one.
type sourceBody struct{ Start, End int }

// bodies returns the bodies of the functions of the file, named ones and literals, with the ones inside of
// others. The first brace after the keyword func opens the body, since the parameters have none. A func that is
// not followed by a name or by the parameters is a word that a key of an object literal may be, and no function.
func (f *sourceFile) bodies() []sourceBody {
	var out []sourceBody
	var open []int // The offset of each brace that is open, and -1 for one that does not open a body.
	pending := false
	for k, s := range f.spans {
		switch s.Type {
		case parser.FUNC:
			pending = k+1 < len(f.spans) && (f.spans[k+1].Type == parser.ID || f.spans[k+1].Type == parser.OPAREN)
		case parser.OCURLY:
			if pending {
				open = append(open, s.Start)
			} else {
				open = append(open, -1)
			}
			pending = false
		case parser.CCURLY:
			if len(open) == 0 {
				continue
			}
			start := open[len(open)-1]
			open = open[:len(open)-1]
			if start >= 0 {
				out = append(out, sourceBody{Start: start, End: s.End})
			}
		}
	}
	return out
}

// lineAt returns the line, from 0, that has the byte at the offset of the text that was lexed.
func (f *sourceFile) lineAt(offset int) int {
	return max(sort.Search(len(f.starts), func(k int) bool { return f.starts[k] > offset })-1, 0)
}

// OwnedLines says which lines of the file are the own of the function that has the position, line from 1 and
// column as the debuggee counts them: the lines of its body, but not the lines of the functions that are
// declared in it, which have variables of their own that may go by the same names. The first line of such a
// function stays, since it may be a statement of this one (var r = xs | map(func(x) {). A position that is in
// no body is at the top level of a script, which has all the lines that no function has. The result has a
// place for each line of the file, and none is true if the file did not lex or the position is not in it.
func (f *sourceFile) OwnedLines(line, col int) []bool {
	owned := make([]bool, len(f.lines))
	if f.spans == nil || line < 1 || line > len(f.lines) {
		return owned
	}
	at := f.starts[line-1] + f.Offset(line-1, col)
	bodies := f.bodies()
	var in *sourceBody // The innermost body that has the position.
	for k := range bodies {
		b := &bodies[k]
		if b.Start <= at && at < b.End && (in == nil || b.End-b.Start < in.End-in.Start) {
			in = b
		}
	}
	first, last := 0, len(owned)-1
	if in != nil {
		first, last = f.lineAt(in.Start), f.lineAt(in.End-1)
	}
	for l := first; l <= last; l++ {
		owned[l] = true
	}
	for _, b := range bodies {
		if in != nil && !(in.Start < b.Start && b.End <= in.End) {
			continue // Not inside the body that is the function's.
		}
		for l := f.lineAt(b.Start) + 1; l <= f.lineAt(b.End-1); l++ {
			owned[l] = false
		}
	}
	return owned
}

// Assigned returns the names of the variables that line i assigns, in the order that they are written and each
// once. A statement that starts in the line assigns the names that it declares (var), those that it gives a
// value (=, +=, ++ and the others), the names of a loop (for) and the name of a catch. Only a name that stands
// alone is a variable: a.b = 1 and a[0] = 1 assign none, and nor does the blank identifier. A statement starts
// at the start of the line, and after a semicolon or a brace.
func (f *sourceFile) Assigned(i int) []string {
	first, last := f.tokens(i)
	var names []string
	add := func(k int) {
		name := f.lines[i][f.spans[k].Start-f.starts[i] : f.spans[k].End-f.starts[i]]
		for _, n := range names {
			if n == name {
				return
			}
		}
		if name != "_" {
			names = append(names, name)
		}
	}
	// A line that begins inside a token, a string of several lines, has no statement at its start.
	start := first < last && f.spans[first].Start >= f.starts[i]
	for k := first; k < last; k++ {
		t := f.spans[k].Type
		if start {
			switch t {
			case parser.VAR, parser.FOR:
				ids, _ := f.idList(k+1, last)
				for _, id := range ids {
					add(id)
				}
			case parser.CATCH:
				ids, _ := f.idList(k+1, last)
				if len(ids) > 0 {
					add(ids[0])
				}
			case parser.ID:
				ids, next := f.idList(k, last)
				if next < last && (sourceAssigns(f.spans[next].Type) || len(ids) == 1 && sourceStepsBy(f.spans[next].Type)) {
					for _, id := range ids {
						add(id)
					}
				}
			}
		}
		start = t == parser.SEMICOLON || t == parser.OCURLY || t == parser.CCURLY
	}
	return names
}

// idList returns the tokens, from k, that are a list of names ("a, b"), and the index of the token after it.
func (f *sourceFile) idList(k, last int) (ids []int, next int) {
	for k < last && f.spans[k].Type == parser.ID {
		ids = append(ids, k)
		k++
		if k >= last || f.spans[k].Type != parser.COMMA {
			break
		}
		k++
	}
	return ids, k
}

// sourceAssigns reports whether the token is the operator of an assignment.
func sourceAssigns(typ int) bool {
	switch typ {
	case parser.ASSIGN, parser.ASSIGN_ADD, parser.ASSIGN_SUB, parser.ASSIGN_MUL, parser.ASSIGN_DIV, parser.ASSIGN_MOD:
		return true
	}
	return false
}

// sourceStepsBy reports whether the token is ++ or --, which assign too.
func sourceStepsBy(typ int) bool { return typ == parser.INC || typ == parser.DEC }
