//go:build linux

package main_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// cursorQuery is what a question that reads a line writes to ask the terminal where
// the cursor is, and cursorReport is an answer to it.
const (
	cursorQuery  = "\x1b[6n"
	cursorReport = "\x1b[24;80R"
)

// typeLine types the line, and Enter, at a question that reads a line. The question
// first asks for the size of the terminal and for the position of the cursor, with a
// query each, which the test answers in place of the terminal.
func (p *atATerminal) typeLine(line string) {
	p.t.Helper()
	for range 2 {
		p.await(cursorQuery)
		p.type_(cursorReport)
	}
	// The question drops the keys that it reads along with a report, and writes nothing
	// once it has read the last one, so there is nothing to wait for but time.
	time.Sleep(100 * time.Millisecond)
	p.type_(line + "\r")
}

// startPrompt runs a program that prints the answer of call, a call of a function of the
// prompt package.
func startPrompt(t *testing.T, call string) *atATerminal {
	t.Helper()
	program := writeFile(t, "prog.b3",
		"import \"prompt\"\nvar answer = prompt."+call+"\nprint(\"<\", answer, \">\")\n", 0o644)
	return startAtATerminal(t, program)
}

// ask and confirm return what the user types.
func TestPromptLines(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		call  string
		shown string
		lines []string
		want  string
	}{
		{"ask", `ask("Q?")`, "Q?", []string{"Ada"}, `Ada`},
		{"ask_nothing", `ask("Q?")`, "Q?", []string{""}, ``},
		{"confirm_yes", `confirm("Q?")`, "(y/N)", []string{"y"}, `true`},
		{"confirm_no", `confirm("Q?")`, "(y/N)", []string{"n"}, `false`},
		{"confirm_nothing", `confirm("Q?")`, "(y/N)", []string{""}, `false`},
		{"confirm_asks_again", `confirm("Q?")`, "(y/N)", []string{"what", "YES"}, `true`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := startPrompt(t, tc.call)
			p.await(tc.shown)
			for _, line := range tc.lines {
				p.typeLine(line)
			}
			p.await("< " + tc.want + " >")
			require.Equal(t, 0, p.wait())
		})
	}
}

// select and multi_select return the indexes of the choices.
func TestPromptChoices(t *testing.T) {
	t.Parallel()
	const down = "\x1b[B"
	for _, tc := range []struct {
		name string
		call string
		keys string
		want string
	}{
		{"select_first", `select("Q?", ["a", "b", "c"])`, "\r", `0`},
		{"select_move", `select("Q?", ["a", "b", "c"])`, down + "\r", `1`},
		{"select_filter", `select("Q?", ["a", "b", "c"])`, "b\r", `1`},
		{"select_default", `select("Q?", ["a", "b", "c"], {default: "c"})`, "\r", `2`},
		{"select_vim_mode", `select("Q?", ["a", "b", "c"], {vim_mode: true})`, "jj\r", `2`},
		{"multi_select_none", `multi_select("Q?", ["a", "b", "c"])`, "\r", `[]`},
		{"multi_select_mark", `multi_select("Q?", ["a", "b", "c"])`,
			" " + down + down + " \r", `[0 2]`},
		{"multi_select_default", `multi_select("Q?", ["a", "b", "c"], {default: ["c", "b"]})`,
			"\r", `[1 2]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := startPrompt(t, tc.call)
			before := p.mode()
			p.await("Q?")
			// The keys are read one by one once the terminal is raw.
			require.Eventually(t, func() bool {
				return !reflect.DeepEqual(before, p.mode())
			}, waitTimeout, time.Millisecond)
			p.type_(tc.keys)
			p.await("< " + tc.want + " >")
			require.Equal(t, 0, p.wait())
		})
	}
}
