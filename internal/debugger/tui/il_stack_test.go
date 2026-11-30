package tui_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The references of the scopes that the tests of the IL Stack pane have: the IL stack of count, the one of its caller,
// the arguments of a native function, and a list that a slot holds.
const (
	ilstackRefCount  = 103
	ilstackRefMain   = 203
	ilstackRefNative = 300
	ilstackRefList   = 130
)

// ilstackFrames are the frames of the program that the tests debug: count, which is the frame of the stop, its caller,
// and a native function that count was called through.
func ilstackFrames() []dap.StackFrame {
	wc := &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: 12, Source: wc},
		{Id: 2, Name: "main", Line: 21, Source: wc},
		{Id: 3, Name: "map", PresentationHint: "subtle"},
	}
}

// ilstackSlots gives the debuggee the IL stack of a frame: a scope that says it has total slots, of which vars are
// what the debuggee gives (all of them, but for a test of what a page leaves out).
func ilstackSlots(d *watchDebuggee, frame, ref, total int, vars ...dap.Variable) {
	d.setScopes(frame,
		dap.Scope{Name: "Locals", VariablesReference: 100 * frame, NamedVariables: 2},
		dap.Scope{Name: "IL Stack", VariablesReference: ref, NamedVariables: total, Expensive: true},
		dap.Scope{Name: "Registers", VariablesReference: 104, NamedVariables: 2, Expensive: true},
	)
	d.setChildren(ref, vars...)
}

// ilstackScript gives the debuggee the IL stacks of the frames. The one of count is the mock-up of the spec (16.1), as the
// debuggee describes a slot (spec 10.1): the name has the index and the role, and the name of the variable if there is
// one, and the type starts with the role.
func ilstackScript(d *watchDebuggee) {
	ilstackSlots(d, 1, ilstackRefCount, 6,
		dap.Variable{Name: "5 tmp", Value: `"a b c"`, Type: "tmp str"},
		dap.Variable{Name: "4 tmp", Value: "func str.fields (native)", Type: "tmp Func"},
		dap.Variable{Name: "3 tmp", Value: "func len (native)", Type: "tmp Func"},
		dap.Variable{Name: "2 tmp", Value: "0", Type: "tmp Int"},
		dap.Variable{Name: "1 local n", Value: "0", Type: "local Int"},
		dap.Variable{Name: "0 arg path", Value: `"notes.txt"`, Type: "arg str"},
	)
	ilstackSlots(d, 2, ilstackRefMain, 2,
		dap.Variable{Name: "1 tmp", Value: "func count (wc.b3:10)", Type: "tmp Func"},
		dap.Variable{Name: "0 local files", Value: "list(1)", Type: "local list"},
	)
	d.setScopes(3, dap.Scope{Name: "Arguments", VariablesReference: ilstackRefNative, NamedVariables: 1})
}

// ilstackApp makes the application in the il layout with the real IL Stack pane (the others only draw their title) over
// a session that has a scripted debuggee behind it, and the focus on the pane. The program has not stopped yet.
func ilstackApp(t *testing.T, d *watchDebuggee, cfg tui.Config, w, h int) *tuitest.Harness {
	t.Helper()
	cfg.Addr = "127.0.0.1:4711"
	cfg.Layout = tui.LayoutIL
	if cfg.Theme == nil {
		cfg.Theme = tui.NewTheme(true)
	}
	cfg.Panes = tuitest.TitlePanes(tui.PaneILStack)
	hn := tuitest.New(t, cfg, w, h)
	hn.Session.SetConn(d.conn)
	hn.Session.SetMode(client.ModeIL)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	hn.Session.SetStack(ilstackFrames()...)
	return hn
}

// ilstackNewApp is ilstackApp for the common case: a new debuggee that has the script, and a terminal of 120 by 40, with the
// focus on the IL Stack pane, which is where the keys of the tests go.
func ilstackNewApp(t *testing.T) (*tuitest.Harness, *watchDebuggee) {
	t.Helper()
	d := watchNewDebuggee(t)
	ilstackScript(d)
	h := ilstackApp(t, d, tui.Config{}, 120, 40)
	h.Key("ctrl+w", "4")
	require.Equal(t, tui.PaneILStack, h.App.Focus())
	return h, d
}

// ilstackStop stops the program, and waits for the pane to read the stop.
func ilstackStop(h *tuitest.Harness) {
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
}

// ilstackArea returns the content area of the IL Stack pane in the il layout at 120 by 40.
func ilstackArea(t *testing.T) tui.Rect {
	t.Helper()
	scr, err := tui.Arrange(tui.LayoutIL, 120, 40)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneILStack)
	require.True(t, ok)
	return scr.Slots()[i].Content()
}

// ilstackRows returns the rows of the IL Stack pane of the il layout at 120 by 40 as plain text, without the spaces at
// the right of each, up to the last that has anything in it.
func ilstackRows(t *testing.T, h *tuitest.Harness) []string {
	t.Helper()
	area := ilstackArea(t)
	var rows []string
	for y := area.Y; y < area.Y+area.H; y++ {
		rows = append(rows, strings.TrimRight(ansi.Cut(h.Line(y), area.X, area.X+area.W), " "))
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// The pane shows the operand stack of the selected frame, the top first: the index of the slot, its role, the name of
// the variable that it holds if it has one, and the value, as the mock-up of the spec has them; another frame has
// its own, and a native frame has none.
func TestILStackShowsTheSlotsTopFirst(t *testing.T) {
	h, d := ilstackNewApp(t)
	require.Equal(t, []string{" the program has not started"}, ilstackRows(t, h))

	ilstackStop(h)
	require.Equal(t, []string{
		`   5 tmp         "a b c"`,
		"   4 tmp         func str.fields (native)",
		"   3 tmp         func len (native)",
		"   2 tmp         0",
		"   1 local n     0",
		`   0 arg   path  "notes.txt"`,
	}, ilstackRows(t, h))
	require.Equal(t, [][2]int{{0, 0}}, d.pagesOf(ilstackRefCount), "the stack of the frame is read once")

	h.Key("K")
	require.Equal(t, []string{"   1 tmp          func count (wc.b3:10)", "   0 local files  list(1)"}, ilstackRows(t, h))
	h.Key("K")
	require.Equal(t, []string{" a native frame has no IL stack"}, ilstackRows(t, h))
	h.Key("J", "J")
	require.Len(t, ilstackRows(t, h), 6)
}

// A slot that holds a value that has parts opens like a variable, and the value of a slot or of a part of one is
// assigned with the name that the debuggee gave it and the reference of its container, the scope or the value; a slot
// that holds a box is refused before the debuggee is asked, and what the debuggee refuses is on the status bar. The
// arrow of a row is a click.
func TestILStackExpandsAndEdits(t *testing.T) {
	d := watchNewDebuggee(t)
	readOnly := &dap.VariablePresentationHint{Attributes: []string{"readOnly"}}
	ilstackSlots(d, 1, ilstackRefCount, 4,
		dap.Variable{Name: "3 tmp", Value: "list(3) [1, 2, 3]", Type: "tmp list", VariablesReference: ilstackRefList, IndexedVariables: 3},
		dap.Variable{Name: "2 local total", Value: "box(0)", Type: "local &Int", PresentationHint: readOnly},
		dap.Variable{Name: "1 local n", Value: "0", Type: "local Int"},
		dap.Variable{Name: "0 arg path", Value: `"notes.txt"`, Type: "arg str"},
	)
	d.setChildren(ilstackRefList,
		dap.Variable{Name: "[0]", Value: "1", Type: "Int"}, dap.Variable{Name: "[1]", Value: "2", Type: "Int"}, dap.Variable{Name: "[2]", Value: "3", Type: "Int"})
	h := ilstackApp(t, d, tui.Config{}, 120, 40)
	h.Key("ctrl+w", "4")
	ilstackStop(h)
	require.Equal(t, []string{
		" ▸ 3 tmp          list(3) [1, 2, 3]",
		"   2 local total  box(0)  &Int",
		"   1 local n      0",
		`   0 arg   path   "notes.txt"`,
	}, ilstackRows(t, h))

	h.Key("enter")
	require.Equal(t, []string{"     [0]  1", "     [1]  2", "     [2]  3"}, ilstackRows(t, h)[1:4])
	require.Equal(t, [][2]int{{0, 100}}, d.pagesOf(ilstackRefList))

	h.Key("3", "G", "e")
	require.Contains(t, h.Frame(), "set [1] = 2")
	h.Key("backspace")
	h.Type("20")
	h.Key("enter")
	require.Equal(t, []dap.SetVariableArguments{{VariablesReference: ilstackRefList, Name: "[1]", Value: "20"}}, d.assigned())
	require.Equal(t, "     [1]  20", ilstackRows(t, h)[2], "read again, and it is open still")

	h.Key("6", "G", "e")
	require.Contains(t, h.Frame(), "set 1 local n = 0")
	h.Key("backspace")
	h.Type("42")
	h.Key("enter")
	require.Equal(t, dap.SetVariableArguments{VariablesReference: ilstackRefCount, Name: "1 local n", Value: "42"}, d.assigned()[1])
	require.Equal(t, "   1 local n      42", ilstackRows(t, h)[5])

	h.Key("5", "G", "e")
	require.Contains(t, h.Status(), "2 local total is read-only")
	require.Len(t, d.assigned(), 2)

	d.rejectValue("oops", "1:1: undefined: oops")
	h.Key("7", "G", "e")
	h.Key(slices.Repeat([]string{"backspace"}, 11)...)
	h.Type("oops")
	h.Key("enter")
	require.Len(t, d.assigned(), 3)
	require.Contains(t, h.Status(), "0 arg path: 1:1: undefined: oops")

	area := ilstackArea(t)
	h.Click(area.X+1, area.Y) // The arrow of the list closes it.
	require.Len(t, ilstackRows(t, h), 4)
}

// The stack is read while the pane is visible and when it becomes visible, and not for a stop that came while it was
// hidden: in source mode the layout has no IL Stack pane, and a stop costs it nothing.
func TestILStackAsksOnlyWhileVisible(t *testing.T) {
	d := watchNewDebuggee(t)
	ilstackScript(d)
	h := tuitest.New(t, tui.Config{Panes: tuitest.TitlePanes(tui.PaneILStack)}, 120, 40)
	h.Session.SetConn(d.conn)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	h.Session.SetStack(ilstackFrames()...)
	ilstackStop(h)
	require.Empty(t, h.Session.CallsOf("Query"))

	h.Key("m") // IL mode, which has the pane.
	require.Equal(t, tui.LayoutIL, h.App.LayoutName())
	require.Len(t, h.Session.CallsOf("Query"), 1)
	require.Len(t, ilstackRows(t, h), 6)
}

// The pane says why it has no rows: the program runs, the stack is empty; and when the debuggee gives a page of it, how many
// slots are left out.
func TestILStackSaysWhyItHasNoRows(t *testing.T) {
	h, d := ilstackNewApp(t)
	ilstackStop(h)
	h.Session.Run()
	h.Settle()
	require.Equal(t, []string{" the program is running"}, ilstackRows(t, h))

	ilstackSlots(d, 1, ilstackRefCount, 0)
	h.Session.SetStack(ilstackFrames()...)
	ilstackStop(h)
	require.Equal(t, []string{" the IL stack of the frame is empty"}, ilstackRows(t, h))

	ilstackSlots(d, 1, ilstackRefCount, 8,
		dap.Variable{Name: "7 tmp", Value: "1", Type: "tmp Int"}, dap.Variable{Name: "6 tmp", Value: "2", Type: "tmp Int"})
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(ilstackFrames()...)
	ilstackStop(h)
	require.Equal(t, []string{"   7 tmp  1", "   6 tmp  2", "   …      6 lower slots are not shown"}, ilstackRows(t, h))
	h.Key("G", "e")
	require.Contains(t, h.Status(), "no slot to edit")
}

// What the debuggee says is its own text, and it must not be able to change the terminal: the escape sequences in the
// name of a slot, its value and its type are gone from the rows and the prompt, and a name that is not that of a slot is
// shown as it is.
func TestILStackHostileText(t *testing.T) {
	d := watchNewDebuggee(t)
	ilstackSlots(d, 1, ilstackRefCount, 2,
		dap.Variable{Name: "1 local a\x1b[2Jb", Value: "\x1b]0;pwned\x07\"v\"\r\n2", Type: "local str\x1b[31m"},
		dap.Variable{Name: "\x1b]0;pwned\x07other", Value: "1", Type: "Int"},
	)
	h := ilstackApp(t, d, tui.Config{}, 120, 40)
	h.Key("ctrl+w", "4")
	ilstackStop(h)
	require.Equal(t, []string{`   1 local ab  "v"2  str`, "   other       1"}, ilstackRows(t, h))
	h.Key("e")
	for _, text := range []string{h.Styled(), h.Frame()} {
		require.NotContains(t, text, "\x1b[2J")
		require.NotContains(t, text, "\x1b]0;")
		require.NotContains(t, text, "pwned")
	}
}

// The frame of the pane in the il layout at the size of the plan, after a step in which a slot changed.
func TestILStackFrames(t *testing.T) {
	h, d := ilstackNewApp(t)
	ilstackStop(h)
	d.setChildren(ilstackRefCount,
		dap.Variable{Name: "5 tmp", Value: `"a b c"`, Type: "tmp str"},
		dap.Variable{Name: "4 tmp", Value: "func str.fields (native)", Type: "tmp Func"},
		dap.Variable{Name: "3 tmp", Value: "func len (native)", Type: "tmp Func"},
		dap.Variable{Name: "2 tmp", Value: "3", Type: "tmp Int"},
		dap.Variable{Name: "1 local n", Value: "3", Type: "local Int"},
		dap.Variable{Name: "0 arg path", Value: `"notes.txt"`, Type: "arg str"},
	)
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(ilstackFrames()...)
	ilstackStop(h)
	t.Run("stopped_il_120x40", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
	})
}
