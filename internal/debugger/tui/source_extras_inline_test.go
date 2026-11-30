package tui_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the inline values of the Source pane, on a script that has no main: its functions are closures of
// the one that the compiler makes, and a name is assigned in the script, in count and in a lambda, each time of
// another variable.
const sourceExtrasScript = `var total = 0

func count(path) {
  var n = 0
  for line in lines(path) {
    n += len(line)
  }
  return n
}

var n = 10
var words = ["a", "bb"] | map(func(w) {
  var n = len(w)
  return n
})
total = count("x") + n
`

// sourceExtrasWidth is the width of the screen of these tests: the pane has room for the values of every line.
const sourceExtrasWidth = 130

// sourceExtrasVar is a variable of a scripted frame.
func sourceExtrasVar(name, value string) dap.Variable {
	return dap.Variable{Name: name, Value: value, Type: "any"}
}

// sourceExtrasInline makes the application with the real Source pane on the script, and a scripted debuggee that
// has the variables of two stops: the script at its last line (frame 1), and count at line 6 with the script
// below it (frames 2 and 3).
func sourceExtrasInline(t *testing.T, values bool, hostile string) (*tuitest.Harness, *sourceExtrasDebuggee) {
	t.Helper()
	d := sourceExtrasNewDebuggee(t)
	script := []dap.Variable{
		sourceExtrasVar("total", "3"), sourceExtrasVar("n", "10"),
		sourceExtrasVar("words", `list(2) ["a", "bb"]`), sourceExtrasVar("count", "func count (script.b3:3)"),
	}
	if hostile != "" {
		script[0].Value = hostile
	}
	d.frame(1, script, nil)
	d.frame(2, []dap.Variable{sourceExtrasVar("path", `"x"`), sourceExtrasVar("n", "3"), sourceExtrasVar("line", `"abc"`)}, nil)
	d.frame(3, script, nil)

	cfg := sourceConfig()
	cfg.InlineValues = values
	h := tuitest.New(t, cfg, sourceExtrasWidth, 30)
	h.Session.SetConn(d.conn)
	h.Session.SetSource(sourcePath, sourceExtrasScript)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	return h, d
}

// sourceExtrasStop stops the program: in the script at its last line, or in count at line 6.
func sourceExtrasStop(h *tuitest.Harness, inCount bool) {
	src := &dap.Source{Name: "wc.b3", Path: sourcePath}
	script := dap.StackFrame{Id: 1, Name: "main", Line: 16, Column: 1, Source: src}
	if inCount {
		script.Id = 3
		h.Session.SetStack(dap.StackFrame{Id: 2, Name: "count", Line: 6, Column: 5, Source: src}, script)
	} else {
		h.Session.SetStack(script)
	}
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
}

// The lines of the function that the frame is in show the values of the variables that they assign, dimmed
// at their end, and the lines of the others do not, though they assign names that the frame has too: in the
// script (at the top level, with the header of the lambda) and in count (a function of its own, which the
// script has the closure of). The values are off until the key turns them on; they are gone while the program
// runs, and an answer that comes after it ran is dropped.
func TestSourceExtrasInlineValues(t *testing.T) {
	h, d := sourceExtrasInline(t, false, "")
	sourceExtrasStop(h, false)
	require.Empty(t, d.requests(), "nothing is asked while they are off")
	require.NotContains(t, h.Frame(), "»")

	h.Key("v")
	require.Contains(t, h.Status(), "inline values on")
	t.Run("script_main", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
		for line, want := range map[int]string{1: "» total = 3", 11: "» n = 10", 12: `» words = list(2) ["a", "bb"]`, 16: "» total = 3"} {
			require.Contains(t, sourceRow(t, h, line), want, "line %d", line)
		}
		for _, line := range []int{4, 6, 13} {
			require.NotContains(t, sourceRow(t, h, line), "»", "line %d is the lines of another function", line)
		}
		require.Contains(t, h.Styled(), tui.NewTheme(true).Dim.Apply("  » total = 3"), "the values are dim")
		require.Equal(t, []string{"scopes", "variables"}, d.requests(), "the scope with no variables is not read")
	})

	t.Run("inside_count", func(t *testing.T) {
		h.Session.Run()
		h.Settle()
		require.NotContains(t, h.Frame(), "»", "the program runs")
		sourceExtrasStop(h, true)
		tuitest.RequireGolden(t, h.Frame())
		for line, want := range map[int]string{4: "» n = 3", 5: `» line = "abc"`, 6: "» n = 3"} {
			require.Contains(t, sourceRow(t, h, line), want, "line %d", line)
		}
		require.NotContains(t, sourceRow(t, h, 1), "»")

		h.Key("K") // The script, which has count called from it.
		require.Contains(t, sourceRow(t, h, 16), "» total = 3")
		require.NotContains(t, sourceRow(t, h, 6), "»")
	})

	t.Run("an_answer_after_the_program_ran", func(t *testing.T) {
		gate := h.Session.Gate("Query")
		dropped := h.App.StaleDropped()
		h.Session.Run()
		h.Settle()
		sourceExtrasStop(h, false) // The request waits at the gate.
		h.Session.Run()
		h.Settle()
		h.Release(gate)
		require.Equal(t, dropped+1, h.App.StaleDropped())
		require.NotContains(t, h.Frame(), "»")
	})

	sourceExtrasStop(h, false)
	require.Contains(t, h.Frame(), "» total = 3")
	h.Key("v")
	require.Contains(t, h.Status(), "inline values off")
	require.NotContains(t, h.Frame(), "»")
}

// What the debuggee says of a value is made safe to show (spec 16.4): an escape sequence, a newline and a tab in
// it do not reach the screen, and a value that is very long is cut at the edge of the pane, so that the
// row, and the frame, stay as wide as they are. The values are on from the start, as Config.InlineValues says.
func TestSourceExtrasInlineValueIsSanitized(t *testing.T) {
	rectangle := func(h *tuitest.Harness) {
		t.Helper()
		lines := strings.Split(h.Frame(), "\n")
		require.Len(t, lines, 30)
		for i, line := range lines {
			require.Equal(t, sourceExtrasWidth, utf8.RuneCountInString(line), "row %d: %q", i, line)
		}
	}

	h, _ := sourceExtrasInline(t, true, "\"\x1b[2J\x1b]0;pwned\x07red\x1b[31m\nsecond\tline\r\"")
	sourceExtrasStop(h, false)
	require.Contains(t, sourceRow(t, h, 1), `» total = "redsecond    line"`)
	styled := h.Styled()
	for _, bad := range []string{"\x1b]", "\x1b[2J", "\x07", "\r", "\t", "pwned", "\x1b[31m"} {
		require.NotContains(t, styled, bad)
	}
	rectangle(h)

	h, _ = sourceExtrasInline(t, true, strings.Repeat("x", 500))
	sourceExtrasStop(h, false)
	row := sourceRow(t, h, 1)
	require.Contains(t, row, "» total = xxxxxxxx")
	require.Contains(t, row, "…│", "the cut is at the border of the pane")
	rectangle(h)
}
