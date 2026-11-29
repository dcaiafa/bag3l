package tui

import (
	"maps"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// sourceState is how the gutter shows a breakpoint, which is also how important it is: when a line has
// several breakpoints, the one that is the greatest is shown.
type sourceState int

const (
	sourceDisabled   sourceState = iota + 1 // ○ The breakpoint is in the list, and the debuggee does not know it.
	sourceUnverified                        // ◌ The debuggee could not bind it.
	sourceEnabled                           // ● It is bound, and the program stops there.
)

// sourceGlyph returns the glyph of a breakpoint in the state, and the paint that it is drawn in: the
// state is the shape, and the paint only helps (spec 16.4).
func sourceGlyph(th *Theme, st sourceState) (string, Paint) {
	switch st {
	case sourceEnabled:
		return "●", th.Error
	case sourceUnverified:
		return "◌", th.Warning
	case sourceDisabled:
		return "○", th.Dim
	}
	return " ", Paint{}
}

// sourceInline is the mark of a breakpoint that was set at a column, which goes inside the line, before
// the character that it stops at.
type sourceInline struct {
	Off   int // Where in the line as it is drawn: a byte offset.
	State sourceState
}

// sourceEntry is a breakpoint of the list that is in the file, and where.
type sourceEntry struct {
	Breakpoint client.Breakpoint
	Line, Col  int // Where it is: where it is bound, or where it was asked for while it is not.
}

// sourceMarks is what the breakpoints of the session say about the file that the Source pane shows:
// the mark of each line, the marks inside the lines, and which breakpoints are at a line or a column,
// which is what the keys that toggle them act on. It is made by newSourceMarks and does not change: a
// change of the list makes another.
type sourceMarks struct {
	entries []sourceEntry
	states  map[int]sourceState    // By line number, from 1.
	inline  map[int][]sourceInline // By line number, in the order of the line.
}

// newSourceMarks returns the marks of the breakpoints in the list that are in the file f. A nil file has
// none.
func newSourceMarks(f *sourceFile, list []client.Breakpoint) *sourceMarks {
	m := &sourceMarks{states: make(map[int]sourceState), inline: make(map[int][]sourceInline)}
	if f == nil {
		return m
	}
	for _, b := range list {
		line, col, ok := sourcePlace(b, f.Path())
		if !ok || line < 1 || line > f.Len() {
			continue
		}
		m.entries = append(m.entries, sourceEntry{Breakpoint: b, Line: line, Col: col})
		st := sourceStateOf(b)
		m.states[line] = max(m.states[line], st)
		if b.Kind == client.SourceBreakpoint && b.Column > 0 {
			m.inline[line] = append(m.inline[line], sourceInline{Off: f.Offset(line-1, col), State: st})
		}
	}
	for _, marks := range m.inline {
		slices.SortStableFunc(marks, func(a, b sourceInline) int { return a.Off - b.Off })
	}
	return m
}

// sourceStateOf returns how the gutter shows the breakpoint.
func sourceStateOf(b client.Breakpoint) sourceState {
	switch {
	case !b.Enabled:
		return sourceDisabled
	case !b.Verified:
		return sourceUnverified
	}
	return sourceEnabled
}

// sourcePlace says where the breakpoint is in the file that has the path: the line and the column that
// it is bound to, or those that were asked for while it is not bound. It reports false for a breakpoint
// that is not in that file: a data breakpoint, which is in no place of the code, a function breakpoint
// of a native function, which has none, and the breakpoints of other files.
func sourcePlace(b client.Breakpoint, path string) (line, col int, ok bool) {
	switch b.Kind {
	case client.SourceBreakpoint:
		if b.File != path {
			return 0, 0, false
		}
		if b.Verified && b.Bound.Line > 0 {
			col = b.Bound.Column
			if col == 0 {
				col = b.Column
			}
			return b.Bound.Line, col, true
		}
		return b.Line, b.Column, true
	case client.FunctionBreakpoint, client.InstructionBreakpoint:
		if b.Verified && b.Bound.File == path && b.Bound.Line > 0 {
			return b.Bound.Line, b.Bound.Column, true
		}
	}
	return 0, 0, false
}

// State returns how the gutter shows line, from 1: 0 if it has no breakpoint.
func (m *sourceMarks) State(line int) sourceState { return m.states[line] }

// Inline returns the marks that go inside line, from 1, in the order of the line.
func (m *sourceMarks) Inline(line int) []sourceInline { return m.inline[line] }

// SameInline reports whether the other marks have the same marks inside the lines, which are part of
// the text that is drawn and searched.
func (m *sourceMarks) SameInline(o *sourceMarks) bool {
	return maps.EqualFunc(m.inline, o.inline, slices.Equal[[]sourceInline])
}

// At returns the breakpoints that are at line, from 1, and with a column (not 0) at that column only. A
// breakpoint that was asked for at the line and was bound to a later one, since a line with no
// statement binds to the next, is at both, as it is for the clear command.
func (m *sourceMarks) At(line, col int) []client.Breakpoint {
	var here []client.Breakpoint
	for _, e := range m.entries {
		b := e.Breakpoint
		onLine := e.Line == line || (b.Kind == client.SourceBreakpoint && b.Line == line)
		onCol := col == 0 || b.Column == col || e.Col == col
		if onLine && onCol {
			here = append(here, b)
		}
	}
	return here
}
