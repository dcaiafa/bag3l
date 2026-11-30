package tui_test

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// variablesApp makes the application with the real Variables pane (and the others that draw their title) over a
// session that has a scripted debuggee behind it: the program has not stopped yet. cfg is what the test adds to
// the config; the theme is the one with colors, if it has none, so that the paints can be told apart.
func variablesApp(t *testing.T, d *variablesDebuggee, cfg tui.Config, w, h int) *tuitest.Harness {
	t.Helper()
	cfg.Addr = "127.0.0.1:4711"
	if cfg.Theme == nil {
		cfg.Theme = tui.NewTheme(true)
	}
	panes := tuitest.TitlePanes(tui.PaneVariables)
	for id, factory := range cfg.Panes {
		panes[id] = factory
	}
	cfg.Panes = panes
	hn := tuitest.New(t, cfg, w, h)
	hn.Session.SetConn(d.conn)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	hn.Session.SetStack(variablesFrames()...)
	return hn
}

// variablesNewApp is variablesApp for the common case: a new debuggee that has the program of variablesScript
// and can set data breakpoints, and a terminal of 120 by 40 with the focus on the Variables pane, which is
// where the keys of the tests go. The program has not stopped yet.
func variablesNewApp(t *testing.T, cfg tui.Config) (*tuitest.Harness, *variablesDebuggee) {
	t.Helper()
	d := variablesNewDebuggee(t, dap.Capabilities{SupportsDataBreakpoints: true})
	variablesScript(d)
	h := variablesApp(t, d, cfg, 120, 40)
	h.Key("ctrl+w", "2")
	require.Equal(t, tui.PaneVariables, h.App.Focus())
	return h, d
}

// variablesStop stops the program, and waits for the pane to read the stop.
func variablesStop(h *tuitest.Harness) {
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
}

// variablesStep runs the program and stops it again, as a step does: the stack is that of the stop, so the
// fake has it again before it stops.
func variablesStep(h *tuitest.Harness) {
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(variablesFrames()...)
	variablesStop(h)
}

// variablesLines returns the rows of the Variables pane of a screen of 120 by 40 as plain text, with the
// spaces at the right of each row taken away.
func variablesLines(h *tuitest.Harness) []string {
	lines := strings.Split(h.Frame(), "\n")
	rows := make([]string, 0, 13)
	for _, line := range lines[1:14] {
		cells := []rune(line)
		rows = append(rows, strings.TrimRight(string(cells[75:119]), " "))
	}
	return rows
}

// variablesShown returns the rows of the pane up to the last that has anything in it.
func variablesShown(h *tuitest.Harness) []string {
	rows := variablesLines(h)
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// variablesPages returns the (start, count) of the requests for the children of a container.
func variablesPages(d *variablesDebuggee, ref int) [][2]int {
	var pages [][2]int
	for _, a := range d.variableRequests(ref) {
		pages = append(pages, [2]int{a.Start, a.Count})
	}
	return pages
}

// The scopes are fetched when a stop is read, Locals is open at the start and what is closed is asked for when
// it is opened, once: collapsing a node and opening it again shows what it had. A list of 5,000 elements is
// paged: a hundred at a time, "… 4,900 more" is the row that asks for the next page, and the cursor lands on the
// first element of it.
func TestVariablesExpandCollapseAndPaging(t *testing.T) {
	h, d := variablesNewApp(t, tui.Config{})
	variablesStop(h)

	require.Equal(t, []string{
		" ▾ Locals",
		`     path   "notes.txt"`,
		"     n      0",
		"   ▸ words  list(5000) [0, 1, 4, 9, 16]",
		`   ▸ cfg    map(2) {limit: 10, mode: "fast"}`,
		"     re     a+b  Regex",
		"   Captures",
		" ▸ Globals",
		" ▸ Registers",
	}, variablesShown(h))
	require.Equal(t, [][2]int{{0, 100}}, variablesPages(d, variablesRefLocals))
	require.Empty(t, variablesPages(d, variablesRefGlobals), "what is closed is not asked for")

	h.Key("8", "G", "enter")
	require.Equal(t, []string{" ▾ Globals", "     limit  10", " ▸ Registers"}, variablesShown(h)[7:])
	h.Key("enter")
	require.Equal(t, []string{" ▸ Globals", " ▸ Registers"}, variablesShown(h)[7:])
	h.Key("enter")
	require.Equal(t, " ▾ Globals", variablesShown(h)[7])
	require.Len(t, variablesPages(d, variablesRefGlobals), 1, "opened again, it has its children already")

	// The elements of the list: the first page, and then the one that the row of "more" asks for.
	h.Key("4", "G", "enter")
	require.Equal(t, [][2]int{{0, 100}}, variablesPages(d, variablesRefWords))
	h.Key("1", "0", "5", "G")
	require.Contains(t, variablesShown(h), "       … 4,900 more")
	h.Key("enter")
	require.Equal(t, [][2]int{{0, 100}, {100, 100}}, variablesPages(d, variablesRefWords))
	require.Contains(t, h.Status(), "Ln 105/211", "the cursor is on the first element of the page")
	require.Contains(t, variablesShown(h), "       [100]  10000")
	h.Key("G")
	require.Contains(t, variablesShown(h), "       … 4,800 more")

	// h collapses the list, l opens it again with the children that it had, and goes to the first of them, and h
	// from there goes to the list.
	h.Key("4", "G", "h")
	require.Contains(t, h.Status(), "Ln 4/10")
	require.NotContains(t, strings.Join(variablesShown(h), "\n"), "[0]")
	h.Key("l")
	require.Contains(t, h.Status(), "Ln 4/211")
	h.Key("l", "j", "h")
	require.Contains(t, h.Status(), "Ln 4/211")
	require.Len(t, variablesPages(d, variablesRefWords), 2, "it was not asked for again")
}

// A value that is not what it was at the stop before is marked, with a "*" in the first cell of its row and in
// bold, which survives NO_COLOR; one that is the same as at the stop before is not, and a frame is compared with
// itself only.
func TestVariablesChangedValues(t *testing.T) {
	h, d := variablesNewApp(t, tui.Config{Theme: tui.NewTheme(false)})
	variablesStop(h)
	require.NotContains(t, h.Frame(), "*", "there is no stop before the first")

	d.setValue(variablesRefLocals, "n", "1")
	variablesStep(h)
	require.Equal(t, `     path   "notes.txt"`, variablesLines(h)[1])
	require.Equal(t, "*    n      1", variablesLines(h)[2])
	require.Contains(t, h.Styled(), tui.NewTheme(false).Bold.Apply("1"), "the value is bold, and there is no color")

	variablesStep(h)
	require.Equal(t, "     n      1", variablesLines(h)[2], "it is the same as at the stop before")

	h.Key("K")
	require.Equal(t, []string{" ▾ Locals", "     n  99", "   Captures"}, variablesShown(h), "the caller has variables of its own, which are not compared with these")
	d.setValue(variablesRefLocals, "n", "2")
	variablesStep(h)
	require.Equal(t, "*    n      2", variablesLines(h)[2])
}

// The cursor stays on the node that it was on, and what the user opened stays open, from one stop to the next:
// the elements of the list that were loaded come again in a single request for as many.
func TestVariablesKeepsWhatWasOpenAcrossStops(t *testing.T) {
	h, d := variablesNewApp(t, tui.Config{})
	variablesStop(h)
	h.Key("4", "G", "enter", "1", "0", "5", "G", "enter") // The list is open with two pages, and the cursor is on [100].
	h.Key("2", "0", "6", "G", "enter")                    // cfg, which follows the list and its row of "more".
	h.Key("1", "5", "5", "G")
	require.Contains(t, h.Status(), "Ln 155/212")
	before := variablesLines(h)
	require.Contains(t, before, "       [150]  22500")

	d.setValue(variablesRefLocals, "n", "7")
	variablesStep(h)

	require.Equal(t, [][2]int{{0, 100}, {100, 100}, {0, 200}}, variablesPages(d, variablesRefWords))
	require.Equal(t, [][2]int{{0, 100}, {0, 100}}, variablesPages(d, variablesRefCfg))
	require.Contains(t, h.Status(), "Ln 155/212")
	require.Equal(t, before, variablesLines(h))
}

// An answer that comes after the program ran is not shown: the title says that the pane waits, and when the
// answer is dropped there are no rows.
func TestVariablesStaleAnswerIsDropped(t *testing.T) {
	d := variablesNewDebuggee(t, dap.Capabilities{})
	variablesScript(d)
	h := variablesApp(t, d, tui.Config{}, 120, 40)
	h.AllowInFlight = true
	gate := h.Session.Gate("Query")

	variablesStop(h)
	require.Equal(t, int64(1), h.App.Outstanding(), "the scopes are on their way")
	require.Contains(t, h.Frame(), "2 Variables …")

	h.Session.Run()
	h.Settle()
	h.Release(gate)
	require.Equal(t, int64(0), h.App.Outstanding())
	require.Equal(t, int64(1), h.App.StaleDropped())
	require.Equal(t, []string{" the program is running"}, variablesShown(h))
	require.NotContains(t, h.Frame(), "Variables …")
}

// Ctrl-C ends the request for the children of a node: the row says that it was cancelled, and Enter on it asks
// again. A failure of the debuggee is the row as well, with the first line of what it said.
func TestVariablesErrorRows(t *testing.T) {
	h, d := variablesNewApp(t, tui.Config{})
	h.AllowInFlight = true
	variablesStop(h)

	gate := h.Session.Gate("Query")
	h.Key("4", "G", "enter")
	require.Equal(t, "       … loading", variablesLines(h)[4])
	h.Key("ctrl+c")
	h.Release(gate)
	require.Equal(t, "       ! cancelled", variablesLines(h)[4])
	require.Equal(t, int64(0), h.App.Outstanding())

	d.failChildren(variablesRefWords, "the reference is stale\nand where it was made")
	h.Key("j", "enter")
	require.Equal(t, "       ! the reference is stale", variablesLines(h)[4])
	d.failChildren(variablesRefWords, "")
	h.Key("enter")
	require.Equal(t, "       [0]   0", variablesLines(h)[4])
	require.Contains(t, h.Status(), "Ln 5/", "the cursor is on the first of the elements that took the place of the error")
}

// The edit of a value: the prompt has the value in it, and the text that the user enters is a Bag3l expression
// that goes to setVariable, with the reference of the container and the name of the variable; the tree is read
// again, so that it shows what the debuggee made of it. The debuggee refuses what it cannot take, and the error
// is on the status bar; and what is read-only is not offered.
func TestVariablesEditIssuesSetVariable(t *testing.T) {
	h, d := variablesNewApp(t, tui.Config{})
	variablesStop(h)
	variablesStep(h)

	h.Key("3", "G", "e")
	require.Contains(t, h.Frame(), "set n = 0", "the prompt starts from the value")
	h.Key("backspace")
	h.Type("42")
	h.Key("enter")
	require.Equal(t, []dap.SetVariableArguments{{VariablesReference: variablesRefLocals, Name: "n", Value: "42"}}, d.setRequests())
	require.Equal(t, "*    n      42", variablesLines(h)[2], "read again, and it is not what it was at the stop before")
	require.Contains(t, h.Status(), "Ln 3/", "the cursor is where it was")

	d.rejectValue("oops", "1:1: undefined: oops")
	h.Key("2", "G", "e")
	h.Key(slices.Repeat([]string{"backspace"}, 11)...)
	h.Type("oops")
	h.Key("enter")
	require.Len(t, d.setRequests(), 2)
	require.Contains(t, h.Status(), "path: 1:1: undefined: oops")
	require.Equal(t, `     path   "notes.txt"`, variablesLines(h)[1], "it is as it was")

	h.Key("9", "G", "enter", "j", "e")
	require.Contains(t, h.Status(), "ip is read-only")
	require.Len(t, d.setRequests(), 2)
}

// What the keys of the pane do with the variable under the cursor: copy the value, print it and watch it (both
// by its evaluate name), and set a data breakpoint on it. What the watchpoint costs is not the pane's to say:
// it posts nothing to the console (see TestWatchpointCostIsSaidOnceByTheConsole).
func TestVariablesKeysOfTheVariable(t *testing.T) {
	var echoed []string
	console := &variablesEchoPane{lines: &echoed}
	h, d := variablesNewApp(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneConsole: func(*tui.Env) tui.Pane { return console }}})
	variablesStop(h)
	h.Executor.On("print", nil, nil)

	h.Key("2", "G", "y")
	require.Equal(t, []string{`"notes.txt"`}, h.Clipboard)
	require.Contains(t, h.Status(), "copied 11 bytes")

	h.Key("3", "G", "p")
	require.Equal(t, "print n", h.Executor.Executed()[0].Raw)
	h.Key("w")
	require.Equal(t, [][]any{{"n"}}, variablesArgs(h.Session.CallsOf("AddWatch")))
	h.Key("7", "G", "p")
	require.Contains(t, h.Status(), "no variable to print", "a scope is not a variable")

	// A data breakpoint: the debuggee names the location.
	d.setInfo("n", dap.DataBreakpointInfoResponseBody{DataId: "d1", Description: "n (local of count)"})
	d.setInfo("path", dap.DataBreakpointInfoResponseBody{Description: "a parameter that nothing assigns"})
	h.Key("3", "G", "W")
	require.Equal(t, [][]any{{client.DataBreakpointRequest{Expr: "n", DataID: "d1", Description: "n (local of count)"}}},
		variablesArgs(h.Session.CallsOf("AddDataBreakpoint")))
	require.Contains(t, h.Status(), "watchpoint 1: n (local of count)")
	h.Key("W")
	require.Len(t, h.Session.CallsOf("AddDataBreakpoint"), 2)
	require.Empty(t, echoed, "the pane posts nothing to the console")

	h.Key("2", "G", "W")
	require.Contains(t, h.Status(), "cannot watch path: a parameter that nothing assigns")
	require.Len(t, h.Session.CallsOf("AddDataBreakpoint"), 2)
}

// That the program runs slower while a watchpoint is enabled is said once, by the console, which sees the
// list of breakpoints change whoever changed it: with the Variables pane and the Console pane both in the
// application the user reads it once, when the first watchpoint is set, and not again for the second.
func TestWatchpointCostIsSaidOnceByTheConsole(t *testing.T) {
	console := map[tui.PaneID]tui.PaneFactory{tui.PaneConsole: tui.DefaultPanes()[tui.PaneConsole]}
	h, d := variablesNewApp(t, tui.Config{Panes: console})
	variablesStop(h)
	d.setInfo("n", dap.DataBreakpointInfoResponseBody{DataId: "d1", Description: "n (local of count)"})
	const notice = "runs several times slower"

	h.Key("3", "G", "W")
	require.Contains(t, h.Status(), "watchpoint 1: n (local of count)")
	require.Equal(t, 1, strings.Count(h.Frame(), notice))
	h.Key("W")
	require.Len(t, h.Session.CallsOf("AddDataBreakpoint"), 2)
	require.Equal(t, 1, strings.Count(h.Frame(), notice), "it is told when the first becomes active, and not again")
}

// A debuggee that has no data breakpoints says so, and sets none.
func TestVariablesDataBreakpointUnsupported(t *testing.T) {
	d := variablesNewDebuggee(t, dap.Capabilities{})
	variablesScript(d)
	h := variablesApp(t, d, tui.Config{}, 120, 40)
	h.Key("ctrl+w", "2")
	variablesStop(h)
	h.Key("3", "G", "W")
	require.Contains(t, h.Status(), "the debuggee does not support data breakpoints")
	require.Empty(t, h.Session.CallsOf("AddDataBreakpoint"))
}

// The mouse: a click on the arrow of a node opens or closes it, a click on a row puts the cursor there (and
// focuses the pane), and the wheel scrolls the pane under the pointer without moving the focus.
func TestVariablesMouse(t *testing.T) {
	h, _ := variablesNewApp(t, tui.Config{})
	variablesStop(h)
	h.Key("ctrl+w", "1")
	require.Equal(t, tui.PaneSource, h.App.Focus())

	h.Click(76, 8) // The arrow of Globals: the pane is at (75, 1), and the first cell of a row is the gutter.
	require.Equal(t, tui.PaneVariables, h.App.Focus())
	require.Equal(t, []string{" ▾ Globals", "     limit  10", " ▸ Registers"}, variablesShown(h)[7:])
	h.Click(76, 8)
	require.Equal(t, []string{" ▸ Globals", " ▸ Registers"}, variablesShown(h)[7:])

	h.Click(85, 5) // The name of cfg: the cursor goes there, and nothing opens.
	require.Contains(t, h.Status(), "Ln 5/9")
	require.Equal(t, `   ▸ cfg    map(2) {limit: 10, mode: "fast"}`, variablesLines(h)[4])

	h.Key("4", "G", "enter", "ctrl+w", "1")
	h.WheelDown(85, 5)
	require.Equal(t, tui.PaneSource, h.App.Focus())
	require.Equal(t, "   ▾ words  list(5000) [0, 1, 4, 9, 16]", variablesLines(h)[0])
}

// What the debuggee says of a variable is its own text, and it must not be able to change the terminal: the
// escape sequences in a name, a value or a type are gone from the rows, the prompt, and what is copied.
func TestVariablesHostileText(t *testing.T) {
	h, d := variablesNewApp(t, tui.Config{})
	d.setChild(variablesRefLocals, dap.Variable{
		Name: "a\x1b[2Jb", Value: "\x1b]0;pwned\x07\"v\"\r\n2", Type: "str\x1b[31m", EvaluateName: "a",
	})
	variablesStop(h)
	require.Contains(t, variablesShown(h), `     ab     "v"2  str`)
	for _, text := range []string{h.Styled(), h.Frame()} {
		require.NotContains(t, text, "\x1b[2J")
		require.NotContains(t, text, "\x1b]0;")
		require.NotContains(t, text, "pwned")
	}
	h.Key("7", "G", "e")
	require.NotContains(t, h.Styled(), "\x1b]0;")
	h.Key("esc", "y")
	require.Equal(t, []string{`"v"2`}, h.Clipboard)
}

// The pane asks only while it is visible: at a size where the layout leaves it out nothing is asked for, and when
// the terminal grows it reads the stop that it missed.
func TestVariablesAsksOnlyWhileVisible(t *testing.T) {
	d := variablesNewDebuggee(t, dap.Capabilities{})
	variablesScript(d)
	h := variablesApp(t, d, tui.Config{}, 70, 18)
	variablesStop(h)
	require.Empty(t, h.Session.CallsOf("Query"))
	require.Empty(t, d.variableRequests(variablesRefLocals))

	h.Resize(120, 40)
	require.NotEmpty(t, h.Session.CallsOf("Query"))
	require.Equal(t, " ▾ Locals", variablesLines(h)[0])
}

// The frames of the pane, as plain text: a stop after a step with a changed value and a map that is open, a
// list with the row of "more", an error under a node, and the state of a program that runs.
func TestVariablesFrames(t *testing.T) {
	t.Run("stopped_120x40", func(t *testing.T) {
		h, d := variablesNewApp(t, tui.Config{})
		variablesStop(h)
		h.Key("5", "G", "enter")
		d.setValue(variablesRefLocals, "n", "1")
		variablesStep(h)
		tuitest.RequireGolden(t, h.Frame())
	})
	t.Run("paging_120x40", func(t *testing.T) {
		h, _ := variablesNewApp(t, tui.Config{})
		variablesStop(h)
		h.Key("4", "G", "enter", "1", "0", "5", "G")
		tuitest.RequireGolden(t, h.Frame())
	})
	t.Run("error_120x40", func(t *testing.T) {
		h, d := variablesNewApp(t, tui.Config{})
		variablesStop(h)
		d.failChildren(variablesRefCfg, "the reference is stale")
		h.Key("5", "G", "enter")
		tuitest.RequireGolden(t, h.Frame())
	})
	t.Run("running_120x40", func(t *testing.T) {
		h, _ := variablesNewApp(t, tui.Config{})
		variablesStop(h)
		h.Session.Run()
		h.Settle()
		tuitest.RequireGolden(t, h.Frame())
	})
}

// variablesEchoPane is a console that keeps the lines that the other panes post to it.
type variablesEchoPane struct{ lines *[]string }

func (p *variablesEchoPane) ID() tui.PaneID                    { return tui.PaneConsole }
func (p *variablesEchoPane) Title() string                     { return "Console" }
func (p *variablesEchoPane) SetSize(int, int)                  {}
func (p *variablesEchoPane) SetFocused(bool)                   {}
func (p *variablesEchoPane) Handle(tui.Action) (bool, tea.Cmd) { return false, nil }
func (p *variablesEchoPane) View() string                      { return "" }
func (p *variablesEchoPane) Update(msg tea.Msg) tea.Cmd {
	echo, ok := msg.(tui.EchoMsg)
	if ok {
		*p.lines = append(*p.lines, echo.Text)
	}
	return nil
}

// variablesArgs returns the arguments of the calls that were made to the fake session.
func variablesArgs(calls []tuitest.Call) [][]any {
	var out [][]any
	for _, c := range calls {
		out = append(out, c.Args)
	}
	return out
}
