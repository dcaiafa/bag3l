package tui_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The references of the values that the tests of the Watch pane evaluate.
const (
	watchRefWords = 110 // A list of 250 elements: the elements are paged.
	watchRefCfg   = 120 // A map.
)

// watchFrames are the frames of the program that the tests debug (the spec has it in 16.1): count, which is the frame of the
// stop, and its caller.
func watchFrames() []dap.StackFrame {
	wc := &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: 12, Source: wc},
		{Id: 2, Name: "main", Line: 21, Source: wc},
	}
}

// watchScript gives the debuggee the values of the expressions that the tests watch.
func watchScript(d *watchDebuggee) {
	d.setResult("n", dap.EvaluateResponseBody{Result: "0", Type: "Int"})
	d.setResult("len(totals)", dap.EvaluateResponseBody{Result: "3", Type: "Int"})
	d.setResult("words", dap.EvaluateResponseBody{Result: "list(250)", Type: "list", VariablesReference: watchRefWords, IndexedVariables: 250})
	d.setResult("cfg", dap.EvaluateResponseBody{Result: "map(2)", Type: "map", VariablesReference: watchRefCfg, NamedVariables: 2})
	d.setFailure("1 / 0", dapwire.ErrorDetail{Message: dapwire.MessageEvalRuntime, ID: dapwire.ErrIDEvalRuntime, Format: "divide by zero\n  at count (wc.b3:12)"})
	// "nosuch" has no result: the debuggee does not compile it.

	words := make([]dap.Variable, 250)
	for i := range words {
		words[i] = dap.Variable{Name: "[" + strconv.Itoa(i) + "]", Value: strconv.Itoa(i * i), Type: "Int"}
	}
	d.setChildren(watchRefWords, words...)
	d.setChildren(watchRefCfg,
		dap.Variable{Name: "limit", Value: "10", Type: "Int"},
		dap.Variable{Name: "mode", Value: `"fast"`, Type: "str"},
		dap.Variable{Name: "pid", Value: "7", Type: "Int", PresentationHint: &dap.VariablePresentationHint{Attributes: []string{"readOnly"}}},
	)
}

// watchApp makes the application with the real Watch pane (the others only draw their title) over a session that has a
// scripted debuggee behind it. The program has not stopped yet.
func watchApp(t *testing.T, d *watchDebuggee, cfg tui.Config, w, h int) *tuitest.Harness {
	t.Helper()
	cfg.Addr = "127.0.0.1:4711"
	if cfg.Theme == nil {
		cfg.Theme = tui.NewTheme(true)
	}
	cfg.Panes = tuitest.TitlePanes(tui.PaneWatch)
	hn := tuitest.New(t, cfg, w, h)
	hn.Session.SetConn(d.conn)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	hn.Session.SetStack(watchFrames()...)
	return hn
}

// The terminal of watchNewApp: the data layout, which gives the Watch pane a column of its own with the room for sixteen
// rows, and a width that has the room for what a row says.
const (
	watchWidth  = 200
	watchHeight = 40
)

// watchNewApp is watchApp for the common case: a new debuggee that has the script, and the terminal above, with the
// focus on the Watch pane, which is where the keys of the tests go.
func watchNewApp(t *testing.T) (*tuitest.Harness, *watchDebuggee) {
	t.Helper()
	d := watchNewDebuggee(t)
	watchScript(d)
	h := watchApp(t, d, tui.Config{Layout: tui.LayoutData}, watchWidth, watchHeight)
	h.Key("ctrl+w", "6")
	require.Equal(t, tui.PaneWatch, h.App.Focus())
	return h, d
}

// watchStop stops the program, and waits for the pane to read the stop.
func watchStop(h *tuitest.Harness) {
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
}

// watchStep runs the program and stops it again, as a step does: the stack is that of the stop, so the fake has it
// again before it stops.
func watchStep(h *tuitest.Harness) {
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(watchFrames()...)
	watchStop(h)
}

// watchArea returns the content area of the Watch pane of the layout at the size.
func watchArea(t *testing.T, layout string, w, h int) tui.Rect {
	t.Helper()
	scr, err := tui.Arrange(layout, w, h)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneWatch)
	require.True(t, ok)
	return scr.Slots()[i].Content()
}

// watchRows returns the rows of the Watch pane of the layout at the size, as plain text, without the spaces at the
// right of each, up to the last that has anything in it.
func watchRows(t *testing.T, h *tuitest.Harness, layout string, w, hh int) []string {
	t.Helper()
	area := watchArea(t, layout, w, hh)
	var rows []string
	for y := area.Y; y < area.Y+area.H; y++ {
		rows = append(rows, strings.TrimRight(ansi.Cut(h.Line(y), area.X, area.X+area.W), " "))
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// watchShown is watchRows for the terminal of watchNewApp.
func watchShown(t *testing.T, h *tuitest.Harness) []string {
	t.Helper()
	return watchRows(t, h, tui.LayoutData, watchWidth, watchHeight)
}

// watchArgs returns the arguments of the calls that were made to the fake session.
func watchArgs(calls []tuitest.Call) [][]any {
	var out [][]any
	for _, c := range calls {
		out = append(out, c.Args)
	}
	return out
}

// watchAsked returns what the debuggee was asked to evaluate, as "expression@frame context".
func watchAsked(d *watchDebuggee) []string {
	var out []string
	for _, a := range d.evaluated() {
		out = append(out, fmt.Sprintf("%s@%d %s", a.Expression, a.FrameId, a.Context))
	}
	return out
}

// watchAdd adds the expressions to the list of the session, as the console's display does, and has the pane read it.
func watchAdd(h *tuitest.Harness, exprs ...string) {
	for _, e := range exprs {
		h.Session.AddWatch(e)
	}
	h.Settle()
}

// The expressions are evaluated at each stop, in the selected frame and in the watch context, and again when another
// frame is selected; a result that has parts opens like a variable, a page at a time, from the keys and from the
// mouse, and what is open stays open at the next stop.
func TestWatchEvaluatesAndExpands(t *testing.T) {
	h, d := watchNewApp(t)
	watchAdd(h, "n", "words", "cfg")
	require.Equal(t, []string{"   n      (not evaluated)", "   words  (not evaluated)", "   cfg    (not evaluated)"}, watchShown(t, h))
	require.Empty(t, d.expressions(), "the program has not stopped")

	watchStop(h)
	require.Equal(t, []string{"   n      0", " ▸ words  list(250)", " ▸ cfg    map(2)"}, watchShown(t, h))
	require.Equal(t, []string{"n@1 watch", "words@1 watch", "cfg@1 watch"}, watchAsked(d))

	h.Key("K") // The caller: the same expressions, in its frame.
	require.Equal(t, []string{"n@1 watch", "words@1 watch", "cfg@1 watch", "n@2 watch", "words@2 watch", "cfg@2 watch"}, watchAsked(d))
	h.Key("J")
	require.Len(t, d.expressions(), 9)

	// The map opens from the keyboard, and closes and opens again with the parts that it has.
	h.Key("G", "enter")
	require.Equal(t, []string{
		"   n      0", " ▸ words  list(250)", " ▾ cfg    map(2)",
		"     limit  10", `     mode   "fast"`, "     pid    7",
	}, watchShown(t, h))
	h.Key("enter")
	require.Len(t, watchShown(t, h), 3)
	h.Key("l")
	require.Len(t, watchShown(t, h), 6)
	require.Equal(t, [][2]int{{0, 100}}, d.pagesOf(watchRefCfg), "it had its parts already")

	// The list has 250 elements: a hundred at a time, and the row of "more" asks for the next page.
	area := watchArea(t, tui.LayoutData, watchWidth, watchHeight)
	h.Click(area.X+1, area.Y+1) // The arrow of words.
	require.Equal(t, [][2]int{{0, 100}}, d.pagesOf(watchRefWords))
	h.Key("1", "0", "3", "G") // The row of "more", after the hundred elements.
	require.Contains(t, watchShown(t, h), "     … 150 more")
	h.Key("enter")
	require.Equal(t, [][2]int{{0, 100}, {100, 100}}, d.pagesOf(watchRefWords))
	h.Key("2", "0", "3", "G")
	require.Contains(t, watchShown(t, h), "     … 50 more")

	// What is open stays open, with as many of its parts as were loaded, and the cursor stays where it was, at the next stop.
	h.Key("1", "5", "5", "G")
	before := watchShown(t, h)
	watchStep(h)
	require.Equal(t, [][2]int{{0, 100}, {100, 100}, {0, 200}}, d.pagesOf(watchRefWords))
	require.Equal(t, [][2]int{{0, 100}, {0, 100}}, d.pagesOf(watchRefCfg))
	require.Contains(t, h.Status(), "Ln 155/207")
	require.Equal(t, before, watchShown(t, h))
}

// The display expressions are shown at every stop (spec 15): by the Watch pane while it is on the screen, and
// then the stop that the console writes does not evaluate them again; by the console when the pane is not
// drawn, as line mode shows them: behind a tab, for one, which has it in the layout and not on the screen.
func TestConsoleDoesNotRepeatTheDisplaysThatTheWatchPaneShows(t *testing.T) {
	d := watchNewDebuggee(t)
	watchScript(d)
	panes := tuitest.TitlePanes(tui.PaneWatch, tui.PaneConsole)
	panes[tui.PaneConsole] = tui.DefaultPanes()[tui.PaneConsole]
	h := tuitest.New(t, tui.Config{Addr: "127.0.0.1:4711", Panes: panes}, 120, 40)
	h.Session.SetConn(d.conn)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	consoleStopFixture(h.Executor, h.Session)
	h.Executor.SetDisplays(cmds.Display{ID: 1, Expr: "n", Value: "0"})
	h.Session.AddWatch("n")
	step := func() {
		h.Session.Run()
		h.Settle()
		h.Session.SetStack(watchFrames()...)
		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
	}

	step() // The pane is on the screen: it evaluates n, and the console does not.
	require.Equal(t, []string{"n@1 watch"}, watchAsked(d))

	h.Resize(85, 40) // The terminal is narrow: Watch is a tab behind Stack.
	step()
	require.Equal(t, []string{"n@1 watch"}, watchAsked(d), "the pane does not evaluate while it is not drawn")

	h.Key("ctrl+w", "3", "tab") // The tab of Watch comes to the front, and the pane reads the stop that it missed.
	require.Equal(t, tui.PaneWatch, h.App.Focus())
	require.Len(t, watchAsked(d), 2)
	step()
	require.Len(t, watchAsked(d), 3, "and it evaluates at the stops again")

	h.Send(tui.FocusMsg{Pane: tui.PaneConsole})
	h.Key("ctrl+w", "z")
	stop := consoleStopLines("Step")
	require.Equal(t, slices.Concat(stop, stop, []string{"1: n = 0"}, stop), consoleLines(h),
		"the displays are in the stop that the pane does not show them for, and only there")
}

// An expression that fails shows why on its own row, the first line of what the debuggee said, and does not fail the
// others; Ctrl-C ends the evaluation of those that wait, and the rows say so; the next stop tries again.
func TestWatchErrorsAreInline(t *testing.T) {
	h, d := watchNewApp(t)
	watchAdd(h, "nosuch", "n", "1 / 0")
	watchStop(h)
	require.Equal(t, []string{
		"   nosuch  ! compile error: 1:1: undefined: nosuch",
		"   n       0",
		"   1 / 0   ! divide by zero",
	}, watchShown(t, h))

	h.AllowInFlight = true
	gate := h.Session.Gate("Query")
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(watchFrames()...)
	watchStop(h)
	require.Contains(t, h.Line(watchArea(t, tui.LayoutData, watchWidth, watchHeight).Y-1), "6 Watch …", "the pane waits for the debuggee")
	h.Key("ctrl+c")
	h.Release(gate)
	require.Equal(t, int64(0), h.App.Outstanding())
	require.Equal(t, []string{"*  nosuch  ! cancelled", "*  n       ! cancelled", "*  1 / 0   ! cancelled"}, watchShown(t, h), "they are not what they were")
	require.Len(t, h.Session.CallsOf("Pause"), 1, "the debuggee is told to end the evaluation")

	h.AllowInFlight = false
	d.setResult("n", dap.EvaluateResponseBody{Result: "1", Type: "Int"})
	watchStep(h)
	require.Equal(t, "*  n       1", watchShown(t, h)[1])
}

// The list is the session's: a adds an expression and d deletes the one under the cursor, with the calls of the
// session, and what the console's display and undisplay do, or the w of another pane, shows here too.
func TestWatchAddAndDelete(t *testing.T) {
	h, _ := watchNewApp(t)
	watchStop(h)
	require.Equal(t, []string{" no watch expressions: a adds one"}, watchShown(t, h))

	h.Key("a")
	require.Contains(t, h.Frame(), "watch: ", "the prompt")
	h.Type("len(totals)")
	h.Key("enter")
	require.Equal(t, [][]any{{"len(totals)"}}, watchArgs(h.Session.CallsOf("AddWatch")))
	require.Equal(t, []string{"   len(totals)  3"}, watchShown(t, h), "it is evaluated at once")
	h.Key("a", "enter")
	require.Contains(t, h.Status(), "no expression")
	require.Len(t, h.Session.CallsOf("AddWatch"), 1)

	// What is added elsewhere comes, and the cursor goes to what the user adds.
	h.Session.AddWatch("n")
	h.Settle()
	require.Equal(t, []string{"   len(totals)  3", "   n            0"}, watchShown(t, h))
	h.Key("a")
	h.Type("cfg")
	h.Key("enter")
	require.Equal(t, [][]any{{"len(totals)"}, {"n"}, {"cfg"}}, watchArgs(h.Session.CallsOf("AddWatch")))
	require.Contains(t, h.Status(), "Ln 3/3")

	// d deletes an expression, and not a part of a value.
	h.Key("enter", "j", "d")
	require.Contains(t, h.Status(), "not on a watch expression")
	require.Empty(t, h.Session.CallsOf("RemoveWatch"))
	h.Key("k", "d")
	require.Equal(t, [][]any{{3}}, watchArgs(h.Session.CallsOf("RemoveWatch")))
	require.Equal(t, []string{"   len(totals)  3", "   n            0"}, watchShown(t, h))

	h.Session.RemoveWatch(1) // As undisplay 1 does.
	h.Settle()
	require.Equal(t, []string{"   n  0"}, watchShown(t, h))
}

// e edits the expression of a watch, which the session can only replace: the watch is removed and added again, at
// the end, and only that expression is evaluated; on a part of a value it assigns, with the reference of the
// container and the name, and the values are read again.
func TestWatchEdit(t *testing.T) {
	h, d := watchNewApp(t)
	watchAdd(h, "n", "cfg")
	watchStop(h)

	h.Key("e")
	require.Contains(t, h.Frame(), "watch: n", "the prompt has the expression")
	h.Key("backspace")
	h.Type("len(totals)")
	h.Key("enter")
	require.Equal(t, [][]any{{1}}, watchArgs(h.Session.CallsOf("RemoveWatch")))
	require.Equal(t, [][]any{{"n"}, {"cfg"}, {"len(totals)"}}, watchArgs(h.Session.CallsOf("AddWatch")))
	require.Equal(t, []string{" ▸ cfg          map(2)", "   len(totals)  3"}, watchShown(t, h))
	require.Contains(t, h.Status(), "Ln 2/2", "the cursor is on it")
	require.Equal(t, []string{"n@1 watch", "cfg@1 watch", "len(totals)@1 watch"}, watchAsked(d))

	h.Key("e", "esc") // Nothing changes if the prompt is left.
	h.Key("e", "enter")
	require.Len(t, h.Session.CallsOf("RemoveWatch"), 1, "the same text is not a change")

	// The value of a part: the debuggee evaluates what the user types, and may refuse it.
	h.Key("1", "G", "enter", "j", "e")
	require.Contains(t, h.Frame(), "set limit = 10")
	h.Key("backspace", "backspace")
	h.Type("25")
	h.Key("enter")
	require.Equal(t, []dap.SetVariableArguments{{VariablesReference: watchRefCfg, Name: "limit", Value: "25"}}, d.assigned())
	require.Equal(t, "     limit  25", watchShown(t, h)[1], "read again")
	require.Equal(t, []string{"cfg@1 watch", "len(totals)@1 watch"}, watchAsked(d)[3:5])

	d.rejectValue("oops", "1:1: undefined: oops")
	h.Key("j", "e")
	h.Key("backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	h.Type("oops")
	h.Key("enter")
	require.Len(t, d.assigned(), 2)
	require.Contains(t, h.Status(), "mode: 1:1: undefined: oops")
	h.Key("j", "e") // pid is read-only: the debuggee is not asked.
	require.Contains(t, h.Status(), "pid is read-only")
	require.Len(t, d.assigned(), 2)
}

// The pane asks only while it is visible, and when it becomes visible: a stop that came while it was hidden is read
// then. At a size where the layout leaves it out nothing is asked, and in the stacked layout it is a tab behind Stack.
func TestWatchAsksOnlyWhileVisible(t *testing.T) {
	d := watchNewDebuggee(t)
	watchScript(d)
	h := watchApp(t, d, tui.Config{}, 70, 18)
	watchAdd(h, "n")
	watchStop(h)
	require.Empty(t, h.Session.CallsOf("Query"))
	require.Empty(t, d.expressions())

	h.Resize(120, 40)
	require.Equal(t, []string{"n@1 watch"}, watchAsked(d))
	require.Equal(t, []string{"   n  0"}, watchRows(t, h, tui.LayoutDefault, 120, 40))

	h.Resize(85, 30)
	watchStep(h)
	require.Len(t, d.expressions(), 1, "a stop does not ask for a tab that is behind another")
	h.Key("ctrl+w", "4")
	require.Equal(t, tui.PaneWatch, h.App.Focus())
	require.Equal(t, []string{"n@1 watch", "n@1 watch"}, watchAsked(d))
}

// While the program runs the last values stay, with what is open, dim and with "(stale)" in the title, which survives
// NO_COLOR; the next stop evaluates again, and a value that is not what it was is marked.
func TestWatchKeepsTheLastValuesWhileTheProgramRuns(t *testing.T) {
	h, d := watchNewApp(t)
	watchAdd(h, "n", "cfg")
	watchStop(h)
	h.Key("G", "enter")
	before := watchShown(t, h)
	title := watchArea(t, tui.LayoutData, watchWidth, watchHeight).Y - 1
	dim := tui.NewTheme(true).Dim.Open()
	require.Contains(t, h.Line(title), "6 Watch ─")
	require.NotContains(t, h.Styled(), dim+"   n  ")

	h.Session.Run()
	h.Settle()
	require.Equal(t, before, watchShown(t, h), "the last values stay")
	require.Contains(t, h.Line(title), "6 Watch (stale)")
	require.Contains(t, h.Styled(), dim+"   n  ", "and are dim")

	d.setResult("n", dap.EvaluateResponseBody{Result: "1", Type: "Int"})
	h.Session.SetStack(watchFrames()...)
	watchStop(h)
	require.Contains(t, h.Line(title), "6 Watch ─")
	require.NotContains(t, h.Styled(), dim+"   n  ")
	require.Equal(t, append([]string{"*  n    1"}, before[1:]...), watchShown(t, h), "n changed, and cfg is open")
}

// What the debuggee says is its own text, and it must not be able to change the terminal: the escape sequences in an
// expression, a value, a type and an error are gone from the rows, the prompt and the status bar.
func TestWatchHostileText(t *testing.T) {
	h, d := watchNewApp(t)
	d.setResult("a\x1b[2Jb", dap.EvaluateResponseBody{Result: "\x1b]0;pwned\x07\"v\"\r\n2", Type: "str\x1b[31m"})
	d.setFailure("c", dapwire.ErrorDetail{Message: dapwire.MessageEvalRuntime, ID: dapwire.ErrIDEvalRuntime, Format: "bad\x1b]0;pwned\x07 thing\n\x1b[2Jmore"})
	watchAdd(h, "a\x1b[2Jb", "c")
	watchStop(h)
	require.Equal(t, []string{`   ab  "v"2  str`, "   c   ! bad thing"}, watchShown(t, h))
	h.Key("e")
	for _, text := range []string{h.Styled(), h.Frame()} {
		require.NotContains(t, text, "\x1b[2J")
		require.NotContains(t, text, "\x1b]0;")
		require.NotContains(t, text, "pwned")
	}
}

// The frames of the pane: the default layout at the size of the plan, where it has three rows, with a value that
// changed, an expression that fails and one that has parts, and the same while the program runs; and the data layout,
// where it has a column of its own, with the parts of a value open.
func TestWatchFrames(t *testing.T) {
	d := watchNewDebuggee(t)
	watchScript(d)
	h := watchApp(t, d, tui.Config{}, 120, 40)
	watchAdd(h, "len(totals)", "1 / 0", "cfg")
	watchStop(h)
	d.setResult("len(totals)", dap.EvaluateResponseBody{Result: "4", Type: "Int"})
	watchStep(h)
	h.Key("ctrl+w", "3")
	t.Run("stopped_120x40", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
	})
	h.Session.Run()
	h.Settle()
	t.Run("running_120x40", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
	})

	t.Run("expanded_data_120x40", func(t *testing.T) {
		d := watchNewDebuggee(t)
		watchScript(d)
		h := watchApp(t, d, tui.Config{Layout: tui.LayoutData}, 120, 40)
		watchAdd(h, "n", "cfg", "words")
		watchStop(h)
		h.Key("ctrl+w", "6", "j", "enter", "j", "j", "j", "j", "enter")
		tuitest.RequireGolden(t, h.Frame())
	})
}
