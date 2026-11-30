package linemode

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// This file is what Tab does in the editor (spec 15): cmdlang.Complete finds what the
// word under the cursor can be, and the editor shows it as a shell does. One candidate
// completes the word. Several complete what they have in common, and a second Tab, at the
// place that the first left the cursor in, lists them, in columns, above the prompt.
//
// The candidates are the debuggee's text for the most part (names of its variables and
// functions, its files), and the word that completes is put on the line and echoed by the
// terminal: a candidate that is not fit to be shown (spec 16.4) is not one.

// maxListed is how many candidates a list shows: more would push what the user was reading
// off the screen, and the word that is typed next makes it shorter.
const maxListed = 100

// tabState is what the last Tab did, for the Tab that follows it.
type tabState struct {
	// line and pos are the line that it left, and where the cursor was.
	line string
	pos  int

	// cands is what it found, if more than one: the Tab at the same place lists them.
	cands []string
}

// complete is the AutoCompleteCallback of the terminal: it is called for each key that
// the terminal does not take as a command of its own, with the line and the cursor (a byte
// offset), and says whether it did something about the key, and the line and the cursor
// that the key leaves.
func (e *editor) complete(line string, pos int, key rune) (string, int, bool) {
	// The terminal calls this with its lock released, and unlocks it as a panic unwinds
	// ReadLine, which is a fatal error that no deferred call survives.
	defer e.putBackOnPanic()
	if key != '\t' || e.answer {
		e.tab = tabState{}
		return "", 0, false
	}
	if len(e.tab.cands) > 1 && line == e.tab.line && pos == e.tab.pos {
		e.list(e.tab.cands)
		return "", 0, false
	}
	e.tab = tabState{}

	found, from, to := cmdlang.Complete(line, pos, e.completer)
	found = slices.DeleteFunc(found, func(c string) bool { return Sanitize(c) != c || strings.Contains(c, "\n") })
	if len(found) == 0 {
		return "", 0, false
	}

	// Every candidate replaces the word that the cursor is in, and the text they have in
	// common is what they all start with, which is no gain if the word has it already.
	insert := commonPrefix(found)
	if len(found) > 1 && len(insert) <= pos-from {
		e.tab = tabState{line: line, pos: pos, cands: found}
		return "", 0, false
	}
	newLine, newPos := line[:from]+insert+line[to:], from+len(insert)
	if len(found) > 1 {
		e.tab = tabState{line: newLine, pos: newPos, cands: found}
	}
	return newLine, newPos, true
}

// commonPrefix returns the longest text, of whole characters, that all the words start
// with. There is at least one word.
func commonPrefix(words []string) string {
	prefix := words[0]
	for _, w := range words[1:] {
		n := 0
		for n < len(prefix) && n < len(w) {
			a, size := utf8.DecodeRuneInString(prefix[n:])
			b, _ := utf8.DecodeRuneInString(w[n:])
			if a != b {
				break
			}
			n += size
		}
		prefix = prefix[:n]
	}
	return prefix
}

// list writes the candidates above the prompt: the terminal clears the line, writes them,
// and draws the line again.
func (e *editor) list(candidates []string) {
	shown := candidates
	if len(shown) > maxListed {
		shown = shown[:maxListed]
	}
	text := columns(shown, e.width)
	if len(shown) < len(candidates) {
		text += fmt.Sprintf("(%d more not shown)\n", len(candidates)-len(shown))
	}
	_, _ = e.Write([]byte(text))
}

// columns lays the words out in columns that fit in width, filled down the columns and
// not across, as ls does, and returns the lines, each ended by a newline.
func columns(words []string, width int) string {
	cell := 0
	for _, w := range words {
		cell = max(cell, utf8.RuneCountInString(w))
	}
	cell += 2
	perRow := max(1, width/cell)
	rows := (len(words) + perRow - 1) / perRow

	var b strings.Builder
	for r := range rows {
		var line strings.Builder
		for i := r; i < len(words); i += rows {
			line.WriteString(words[i])
			line.WriteString(strings.Repeat(" ", cell-utf8.RuneCountInString(words[i])))
		}
		b.WriteString(strings.TrimRight(line.String(), " "))
		b.WriteByte('\n')
	}
	return b.String()
}
