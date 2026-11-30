package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
)

// This file is what the Console pane does for the console line (LineHandler): the history, the
// search of it, and the completion. The line belongs to the root, which asks the pane about four
// keys, with the text on the line and the cursor, and edits the line as the pane answers.

// HandleLine answers the keys of the console line that are the pane's: Up, Down, Ctrl-r and Tab.
func (p *ConsolePane) HandleLine(a Action, line LineState) (*LineEdit, tea.Cmd) {
	switch a.ID {
	case ActLineHistoryPrev:
		return p.hist.prev(line), nil
	case ActLineHistoryNext:
		return p.hist.next(line), nil
	case ActLineHistorySearch:
		edit, pattern := p.hist.search(line)
		if edit == nil && len(p.hist.entries) > 0 {
			return nil, p.env.Flash("no match in the history: " + pattern)
		}
		return edit, nil
	case ActLineComplete:
		return p.complete(line)
	}
	return nil, nil
}

// consoleMaxHistory is how many lines the history keeps, as many as line mode's (spec 17).
const consoleMaxHistory = 1000

// consoleHistory is the lines that the user typed at the console, and where the user is in them.
// Nothing marks the line as being in the history: the pane tells that the user is going through
// it because the line is the text that the pane put there last, and a line that was typed over is
// a new one.
type consoleHistory struct {
	entries []string // The oldest first.
	keep    History  // Where the entries are kept between runs: nil if they are not.

	browsing bool   // The user is going through the entries, or searching them.
	at       int    // The entry that is on the line: len(entries) is the line that was being typed.
	shown    string // What the pane put on the line last.
	draft    string // The line that was being typed before the first Up, which comes back after the newest entry.
	pattern  string // What Ctrl-r looks for, once it has been pressed.
}

// KeepIn starts the history with the lines that keep has, the oldest of which are dropped if there
// are more than the history keeps, and has what is added from now on go to keep as well. keep may
// be nil, and then nothing is kept after the run.
func (h *consoleHistory) KeepIn(keep History) {
	if keep == nil {
		return
	}
	h.keep = keep
	lines := keep.Lines()
	h.entries = slices.Clone(lines[max(0, len(lines)-consoleMaxHistory):])
}

// add keeps a line that was run. A line that is blank, and one that is the same as the one before
// it, are not kept.
func (h *consoleHistory) add(line string) {
	h.browsing = false
	if strings.TrimSpace(line) == "" {
		return
	}
	n := len(h.entries)
	if n > 0 && h.entries[n-1] == line {
		return
	}
	if n >= consoleMaxHistory {
		h.entries = slices.Delete(h.entries, 0, 1)
	}
	h.entries = append(h.entries, line)
	if h.keep != nil {
		h.keep.Add(line)
	}
}

// start makes the line the one that the user goes through the history from, unless the line is
// the entry that was put there last: then the user is going through it already.
func (h *consoleHistory) start(line LineState) {
	if h.browsing && line.Text == h.shown {
		return
	}
	h.browsing, h.at, h.draft, h.pattern, h.shown = true, len(h.entries), line.Text, "", ""
}

// show puts entry i on the line.
func (h *consoleHistory) show(i int) *LineEdit {
	h.at, h.shown = i, h.entries[i]
	return &LineEdit{Text: h.shown, Cursor: len(h.shown)}
}

// prev is Up: the entry before the one that is on the line.
func (h *consoleHistory) prev(line LineState) *LineEdit {
	h.start(line)
	if h.at == 0 {
		return nil
	}
	return h.show(h.at - 1)
}

// next is Down: the entry after the one that is on the line, and after the newest the line that was
// being typed. It does nothing if the user is not going through the history.
func (h *consoleHistory) next(line LineState) *LineEdit {
	if !h.browsing || line.Text != h.shown {
		return nil
	}
	if h.at+1 < len(h.entries) {
		return h.show(h.at + 1)
	}
	h.browsing = false
	return &LineEdit{Text: h.draft, Cursor: len(h.draft)}
}

// search is Ctrl-r: it puts on the line the entry before the one that is there that has the pattern
// in it. The pattern is what was typed before the first Ctrl-r (the line that was being typed), and
// stays the same for the Ctrl-r that follow, while the line is the entry that was found. There is
// no edit if no entry has the pattern, and the pattern is returned for the message.
func (h *consoleHistory) search(line LineState) (edit *LineEdit, pattern string) {
	h.start(line)
	if h.pattern == "" {
		h.pattern = h.draft
	}
	for i := h.at - 1; i >= 0; i-- {
		if consoleHas(h.entries[i], h.pattern) {
			return h.show(i), h.pattern
		}
	}
	return nil, h.pattern
}

// consoleHas reports whether the entry has the pattern in it: as the search of a pane does it, case
// is not looked at unless the pattern has a capital.
func consoleHas(entry, pattern string) bool {
	if pattern == strings.ToLower(pattern) {
		entry = strings.ToLower(entry)
	}
	return strings.Contains(entry, pattern)
}

// consoleListed is the line that the candidates were listed for last, and the cursor on it: Tab
// that finds the same line again does not list them again.
type consoleListed struct {
	text   string
	cursor int
}

// consoleCompletion is the tag of the request of a completion that needs the session, and what
// the line was when it was asked.
type consoleCompletion struct {
	line LineState
}

// consoleCandidates is what cmdlang.Complete found: the words, and the bytes of the line that each
// replaces.
type consoleCandidates struct {
	found    []string
	from, to int
}

// complete is Tab. What cmdlang.Complete finds without the session (the names of the commands,
// the fixed words, the flags) is applied at once. If it asks the completer for more (an expression,
// a location, the file of source) the lookup is a request of its own, which has a deadline of its
// own, and the line is edited when it is answered, if it still is the line that was asked about.
func (p *ConsolePane) complete(line LineState) (*LineEdit, tea.Cmd) {
	if p.completer == nil {
		found, from, to := cmdlang.Complete(line.Text, line.Cursor, nil)
		return p.completed(line, consoleCandidates{found, from, to}), nil
	}
	asked := false
	probe := cmdlang.ArgCompleterFunc(func(cmdlang.ArgRequest) []string {
		asked = true
		return nil
	})
	found, from, to := cmdlang.Complete(line.Text, line.Cursor, probe)
	if !asked {
		return p.completed(line, consoleCandidates{found, from, to}), nil
	}
	completer := p.completer
	return nil, p.env.Async(PaneConsole, &consoleCompletion{line: line}, func(context.Context) (any, error) {
		found, from, to := cmdlang.Complete(line.Text, line.Cursor, completer)
		return consoleCandidates{found, from, to}, nil
	})
}

// onCompletion handles the answer of a lookup for Tab: the candidates are listed, and the line is edited
// by the root if the user has not typed on.
func (p *ConsolePane) onCompletion(c *consoleCompletion, m ResponseMsg) tea.Cmd {
	got, ok := m.Value.(consoleCandidates)
	if m.Err != nil || !ok {
		return nil
	}
	edit := p.completed(c.line, got)
	if edit == nil {
		return nil
	}
	return p.env.EditLine(c.line.Text, edit.Text, edit.Cursor)
}

// completed applies the candidates to the line: one candidate completes the word, several complete
// what they have in common, and when several are left they are listed. It returns the edit of the
// line, which is nil if the line stays as it is. A candidate that is not fit to be shown (spec 16.4)
// is no candidate: the words come from the debuggee, and what is completed is put on the line.
func (p *ConsolePane) completed(line LineState, c consoleCandidates) *LineEdit {
	found := slices.DeleteFunc(c.found, func(w string) bool { return SanitizeText(w) != w })
	if len(found) == 0 {
		return nil
	}

	// Every candidate replaces the word that the cursor is in, and the text that they have in
	// common is what they all start with, which is no gain if the word has it already.
	insert := linemode.CommonPrefix(found)
	var edit *LineEdit
	text, cursor := line.Text, line.Cursor
	if len(found) == 1 || len(insert) > line.Cursor-c.from {
		text, cursor = line.Text[:c.from]+insert+line.Text[c.to:], c.from+len(insert)
		if text != line.Text || cursor != line.Cursor {
			edit = &LineEdit{Text: text, Cursor: cursor}
		}
	}

	if len(found) > 1 && p.listed != (consoleListed{text, cursor}) {
		p.listed = consoleListed{text, cursor}
		p.list(found)
	}
	return edit
}

// list writes candidates in the scrollback, in columns, as many as line mode lists.
func (p *ConsolePane) list(candidates []string) {
	shown := candidates
	if len(shown) > linemode.MaxListed {
		shown = shown[:linemode.MaxListed]
	}
	text := linemode.Columns(shown, max(p.width, 1))
	if len(shown) < len(candidates) {
		text += fmt.Sprintf("(%d more not shown)\n", len(candidates)-len(shown))
	}
	p.addText(text, consolePlain)
}
