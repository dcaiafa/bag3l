package tui

import (
	"strings"
)

// This file is the scrollback of the Console pane: its rows, the order in which they are written, and
// the limit on how many are kept.

// consoleLimit is how many rows the scrollback keeps (spec 16.2): when there are more, the oldest are
// dropped.
const consoleLimit = 10000

// consoleKind says what a row is, which is how it is painted. The words of the row say it all; the
// paint only helps (spec 16.4: no state is conveyed by color alone).
type consoleKind uint8

const (
	consolePlain   consoleKind = iota // The answer of a command, a list of candidates, a line that a pane posted.
	consoleEcho                       // A command that was run: the prompt, which is accented, and the line.
	consoleStopped                    // The first line of a stop: why the program stopped, and where.
	consoleError                      // An error: "Error: ...", the loss of the connection.
	consoleNotice                     // News of the debugger that is not an answer: "Interrupted".
	consoleWarning                    // Something to look at: the program runs slower now.
)

// consoleRow is a line of the scrollback: sanitized text, one line, and what it is.
type consoleRow struct {
	text   string
	kind   consoleKind
	accent int // The bytes at the start of text that are painted as a prompt, for an echo.
}

// consoleRows makes the rows of a text that line mode writes (lines that end with a newline): each line is
// made safe to show again, whatever made it (SanitizeText: the tab that separates the number of a
// line of source from its text is four spaces), and the first line has the kind first, and the
// others the kind rest.
func consoleRows(text string, first, rest consoleKind) []consoleRow {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	rows := make([]consoleRow, len(lines))
	for i, line := range lines {
		rows[i] = consoleRow{text: SanitizeText(line), kind: rest}
	}
	rows[0].kind = first
	return rows
}

// consoleSlot is a place in the scrollback for rows that are on their way: the lines of a stop have to
// be looked up in the debuggee (the arguments, the line of source, the display expressions), which
// takes as long as it takes. What is written after it waits for it, so that the scrollback is in the
// order in which things happened and not in the order in which they were ready.
type consoleSlot struct {
	rows  []consoleRow
	first consoleKind // The kind of the first row that the slot is filled with.
	ready bool
}

// add writes rows at the end of the scrollback, or behind the slots that are not ready yet.
func (p *ConsolePane) add(rows ...consoleRow) {
	if len(rows) == 0 {
		return
	}
	if len(p.queue) > 0 {
		p.queue = append(p.queue, &consoleSlot{rows: rows, ready: true})
		return
	}
	p.put(rows)
}

// reserve makes a slot at the end of the scrollback, which fill gives its rows.
func (p *ConsolePane) reserve(first consoleKind) *consoleSlot {
	s := &consoleSlot{first: first}
	p.queue = append(p.queue, s)
	return s
}

// fill gives the rows to a slot, and writes what is ready at the head of the queue.
func (p *ConsolePane) fill(s *consoleSlot, rows []consoleRow) {
	s.rows, s.ready = rows, true
	for len(p.queue) > 0 && p.queue[0].ready {
		p.put(p.queue[0].rows)
		p.queue[0] = nil
		p.queue = p.queue[1:]
	}
	if len(p.queue) == 0 {
		p.queue = nil
	}
}

// put appends rows to the scrollback, and drops the oldest ones if there are more than consoleLimit.
// The Scroller keeps its window and its cursor by row number, and has no way to drop the rows at its
// head, so what is dropped moves what they show up the screen: the pane puts the window and the
// cursor back by the number of rows that were dropped, and the cursor that is on the last row is
// still on it, which is what following the end is.
func (p *ConsolePane) put(rows []consoleRow) {
	if len(rows) == 0 {
		return
	}
	p.rows = append(p.rows, rows...)
	p.sc.Grow(len(rows))
	over := len(p.rows) - consoleLimit
	if over <= 0 {
		return
	}
	cursor := p.sc.Cursor()
	top, _ := p.sc.Visible()
	n := copy(p.rows, p.rows[over:])
	clear(p.rows[n:])
	p.rows = p.rows[:n]
	p.sc.SetRows(n)
	p.sc.ScrollBy(-min(over, top))
	p.sc.SetCursor(max(cursor-over, 0))
}
