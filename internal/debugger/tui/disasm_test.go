package tui_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the Disassembly pane stop the program of the spec (16.1) in the function count of wc.b3, at the
// instruction 0017 of line 13, and look at the pane in the il layout at 120x40. The debuggee is the fake
// executor, which answers disassemble with the listings of the functions below, and the fake session, which
// has the text of wc.b3.

const disasmWC = "examples/wc.b3"

// disasmSourceText is wc.b3: count is lines 10 to 16 of it, and the function of the lambda is on line 21.
var disasmSourceText = strings.Repeat("\n", 9) + strings.Join([]string{
	"func count(path) {",
	"  var n = 0",
	"  for line in file.lines(path) {",
	"    n += len(str.fields(line))",
	"  }",
	"  return n",
	"}",
}, "\n") + strings.Repeat("\n", 5) + "  var totals = map(lines, count)\n"

// disasmIns is an instruction of a function of the tests: its text, as the debuggee writes it, and the
// statement that starts at it, if one does.
type disasmIns struct {
	text      string
	line, col int
}

// disasmFn is a function of the tests. The address of its instruction n is base+n.
type disasmFn struct {
	name  string
	call  string // How a command names it.
	base  uint64
	code  []disasmIns
	extra int // How many instructions it has that the listing does not.
}

var (
	disasmCount = disasmFn{name: "main.count", call: "count", base: 0x1000000, code: []disasmIns{
		{"NewInt 0", 11, 3}, {"InitLocal 0 ; n", 0, 0}, {"Nil", 0, 0},
		{"LoadLiteral 0, 1 ; file.lines", 12, 3}, {"LoadArg 0 ; path", 0, 0}, {"Call 1, 1", 0, 0}, {"MakeIter", 0, 0},
		{"StoreLocal 1 ; $local1", 0, 0}, {"LoadLocal 1 ; $local1", 0, 0}, {"Call 0, 2", 0, 0}, {"StoreLocal 2 ; line", 0, 0},
		{"StoreLocal 3 ; $local3", 0, 0}, {"LoadLocal 3 ; $local3", 0, 0}, {"JumpIfFalse -> 001d", 0, 0}, {"Nil", 0, 0},
		{"LoadLocal 1 ; $local1", 0, 0}, {"Call 0, 2", 0, 0}, {"StoreLocal 2 ; line", 0, 0}, {"Nil", 0, 0}, {"Pop 1", 0, 0},
		{"LoadLocal 0 ; n", 13, 5}, {"LoadLiteral 3, 2 ; len", 0, 0}, {"LoadLiteral 7, 4 ; str.fields", 0, 0},
		{"LoadLocal 2 ; line", 0, 0}, {"Call 1, 1", 0, 0}, {"Call 1, 1", 0, 0}, {"EvalBinOp Add", 0, 0},
		{"StoreLocal 0 ; n", 0, 0}, {"Jump -> 0007", 0, 0},
		{"LoadLocal 0 ; n", 15, 3}, {"Ret 1", 0, 0}, {"Nil", 0, 0},
	}}
	disasmLambda = disasmFn{name: "main.$anon", call: "$anon", base: 0x2000000, extra: 1, code: []disasmIns{
		{"LoadLiteral 5, 1 ; count", 21, 3}, {"LoadArg 0 ; l", 0, 0}, {"Call 1, 1", 0, 0}, {"Ret 1", 0, 0},
	}}
	disasmHelper = disasmFn{name: "main.helper", call: "helper", base: 0x4000000, code: []disasmIns{
		{"Nil", 11, 3}, {"Pop 1", 11, 14}, {"Ret 1", 15, 3}, // Two statements on line 11.
	}}
)

// disasmAddr is the address of an instruction, as the protocol writes it.
func disasmAddr(base uint64, ip int) string { return fmt.Sprintf("0x%016x", base+uint64(ip)) }

// result is the answer of disassemble for the function.
func (f disasmFn) result() cmds.Disassembly {
	d := cmds.Disassembly{Function: f.name, Position: cmds.Position{Address: disasmAddr(f.base, 0)}, Total: len(f.code) + f.extra}
	for i, ins := range f.code {
		in := cmds.Instruction{Position: cmds.Position{Address: disasmAddr(f.base, i)}, Text: ins.text}
		if ins.line > 0 {
			in.File, in.Line, in.Column = disasmWC, ins.line, ins.col
		}
		d.Instructions = append(d.Instructions, in)
	}
	return d
}

// disasmDebuggee answers disassemble as the debuggee does, for the function that has the address or the name.
func disasmDebuggee(fns ...disasmFn) func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
	return func(_ context.Context, cmd *cmdlang.Command, _ bool) (cmds.Result, error) {
		loc := cmd.Args.(cmdlang.DisassembleArgs).Loc
		for _, f := range fns {
			switch {
			case loc == nil:
			case loc.Kind == cmdlang.LocAddr && loc.AddrFunc == "" && loc.Addr>>24 == f.base>>24:
				return f.result(), nil
			case loc.Kind == cmdlang.LocFunc && loc.Func == f.call:
				return f.result(), nil
			}
		}
		return nil, &cmds.Error{Command: "disassemble", Err: fmt.Errorf("there is no function for %q", cmd.Raw)}
	}
}

// disasmFrames are the frames of the stack of the spec, innermost first, the first at the instruction ip of count.
func disasmFrames(ip int) []dap.StackFrame {
	wc := &dap.Source{Name: "wc.b3", Path: disasmWC}
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: 13, Source: wc, InstructionPointerReference: disasmAddr(disasmCount.base, ip)},
		{Id: 2, Name: "<lambda>", Line: 21, Source: wc, InstructionPointerReference: disasmAddr(disasmLambda.base, 2)},
		{Id: 3, Name: "map", PresentationHint: "subtle"},
		{Id: 4, Name: "main", Line: 21, Source: wc, InstructionPointerReference: disasmAddr(0x3000000, 7)},
	}
}

// disasmConfig has the real Disassembly pane, with the others only drawing their titles.
func disasmConfig() tui.Config {
	return tui.Config{Addr: "127.0.0.1:4711", Panes: tuitest.TitlePanes(tui.PaneDisassembly)}
}

// disasmNew makes the application on a debuggee that has the functions, in the source mode and not started.
func disasmNew(t testing.TB, cfg tui.Config) *tuitest.Harness {
	t.Helper()
	return disasmNewAt(t, cfg, 120, 40)
}

// disasmNewAt is disasmNew for a terminal of w by h cells.
func disasmNewAt(t testing.TB, cfg tui.Config, w, h int) *tuitest.Harness {
	t.Helper()
	hn := tuitest.New(t, cfg, w, h)
	hn.Executor.OnFunc("disassemble", disasmDebuggee(disasmCount, disasmLambda, disasmHelper))
	hn.Session.SetSource(disasmWC, disasmSourceText)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	return hn
}

// disasmStop stops the program with the frames of the spec, count at the instruction ip.
func disasmStop(h *tuitest.Harness, ip int) {
	h.Session.SetStack(disasmFrames(ip)...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
}

// disasmStopped makes the application, stops the program at the instruction 0017, and goes to the IL mode and to
// the Disassembly pane, so that the pane is on the screen and has the focus.
func disasmStopped(t testing.TB) *tuitest.Harness {
	t.Helper()
	h := disasmNew(t, disasmConfig())
	disasmStop(h, 0x17)
	h.Key("m", "ctrl+w", "3")
	require.Equal(t, tui.PaneDisassembly, h.App.Focus())
	return h
}

// disasmArea is the content area of the pane in the il layout.
func disasmArea(t testing.TB) tui.Rect {
	t.Helper()
	scr, err := tui.Arrange(tui.LayoutIL, 120, 40)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneDisassembly)
	require.True(t, ok)
	return scr.Slots()[i].Content()
}

// disasmLines returns the rows of the pane as the frame draws them, without the spaces at the end.
func disasmLines(t testing.TB, h *tuitest.Harness) []string {
	t.Helper()
	area := disasmArea(t)
	var lines []string
	for y := area.Y; y < area.Y+area.H; y++ {
		lines = append(lines, strings.TrimRight(ansi.Cut(h.Line(y), area.X, area.X+area.W), " "))
	}
	return lines
}

// disasmRow returns the row of the pane that is the instruction ip, and the screen row that it is on.
func disasmRow(t testing.TB, h *tuitest.Harness, ip int) (string, int) {
	t.Helper()
	want := fmt.Sprintf("%04x  ", ip)
	for i, line := range disasmLines(t, h) {
		if strings.HasPrefix(ansi.Cut(line, disasmGutter, 200), want) {
			return line, disasmArea(t).Y + i
		}
	}
	require.Failf(t, "no such row", "the pane has no row for the ip %04x:\n%s", ip, strings.Join(disasmLines(t, h), "\n"))
	return "", 0
}

// disasmGutter is the width of the gutter of the pane.
const disasmGutter = 3

// disasmListed returns the commands disassemble that the executor ran, as they were written.
func disasmListed(h *tuitest.Harness) []string {
	var out []string
	for _, e := range h.Executor.Executed() {
		if e.Name == "disassemble" {
			out = append(out, e.Raw)
		}
	}
	return out
}

// disasmTitle returns the title of the pane in the frame.
func disasmTitle(t testing.TB, h *tuitest.Harness) string {
	t.Helper()
	return h.Line(disasmArea(t).Y - 1)
}

// The frame of the il layout (spec 16.1) with the pane: the function in the title, the lines of source before
// the statements, the instructions with their operands and what they stand for, the mark of the execution
// point on 0017, and the marks of two breakpoints, one on and one off.
func TestDisasmFrame(t *testing.T) {
	h := disasmStopped(t)
	ctx := context.Background()
	_, err := h.Session.AddInstructionBreakpoint(ctx, disasmAddr(disasmCount.base, 0x15))
	require.NoError(t, err)
	b, err := h.Session.AddInstructionBreakpoint(ctx, disasmAddr(disasmCount.base, 0x1a))
	require.NoError(t, err)
	require.NoError(t, h.Session.DisableBreakpoints(ctx, b.ID))
	h.Settle()
	t.Run("il_120x40", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
	})
}

// The pane follows the selected frame, and lists a function only when it is another: a step within the
// function asks for nothing and moves the mark, another frame is another function, with the mark of a
// frame that is not the innermost, and a frame of a native function has no instructions.
func TestDisasmFollowsTheFrame(t *testing.T) {
	h := disasmStopped(t)
	require.Equal(t, []string{"disassemble *" + disasmAddr(disasmCount.base, 0x17)}, disasmListed(h))
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  count ")
	row, _ := disasmRow(t, h, 0x17)
	require.Equal(t, " ▶ 0017  LoadLocal     2        ; line", row)
	require.Contains(t, h.Status(), "Ln 27/36", "the cursor is on the execution point")

	h.Session.Run()
	h.Settle()
	row, _ = disasmRow(t, h, 0x17)
	require.Equal(t, "   0017  LoadLocal     2        ; line", row, "the program runs: no execution point")
	disasmStop(h, 0x18)
	row, _ = disasmRow(t, h, 0x18)
	require.Equal(t, " ▶ 0018  Call          1, 1", row)
	require.Len(t, disasmListed(h), 1, "the function is the one that the pane has")

	h.Key("K")
	require.Equal(t, "disassemble *"+disasmAddr(disasmLambda.base, 2), disasmListed(h)[1])
	row, _ = disasmRow(t, h, 2)
	require.Equal(t, " ▷ 0002  Call          1, 1", row, "a frame that is not the innermost has the other mark")
	lines := disasmLines(t, h)
	require.Contains(t, lines, "   … 1 more instructions")
	require.Contains(t, lines, "   wc.b3:21  var totals = map(lines, count)")
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  $anon ")

	h.Key("K")
	require.Equal(t, "   no instructions: native function map", disasmLines(t, h)[0])
	require.Contains(t, disasmTitle(t, h), "3 Disassembly ─", "no function in the title")
	h.Key("J", "J")
	row, _ = disasmRow(t, h, 0x18)
	require.Equal(t, " ▶ 0018  Call          1, 1", row)
	require.Len(t, disasmListed(h), 3, "the lambda was listed once, and count again")
}

// The il layout shrinks with the terminal (spec 16.1): stacked below 90 columns, and with only the code and
// the console below 80 columns or 20 rows. The pane shows the execution point in each of them.
func TestDisasmAtTheSizesOfTheLayout(t *testing.T) {
	for _, size := range [][2]int{{85, 30}, {70, 18}, {30, 8}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			h := disasmNewAt(t, disasmConfig(), size[0], size[1])
			disasmStop(h, 0x17)
			h.Key("m")
			require.Contains(t, h.Frame(), " ▶ 0017  LoadLocal")
			require.Contains(t, h.Frame(), "Disassembly  count")
		})
	}
}

// The pane asks the debuggee for nothing while it is not on the screen, which is all the source mode, and
// reads the frame when it becomes visible.
func TestDisasmFetchesOnlyWhileVisible(t *testing.T) {
	h := disasmNew(t, disasmConfig())
	disasmStop(h, 0x17)
	require.Empty(t, disasmListed(h), "a stop in the source mode costs the pane nothing")
	require.Empty(t, h.Session.CallsOf("SourceText"))

	h.Key("m")
	require.Equal(t, []string{"disassemble *" + disasmAddr(disasmCount.base, 0x17)}, disasmListed(h))
	row, _ := disasmRow(t, h, 0x17)
	require.Equal(t, " ▶ 0017  LoadLocal     2        ; line", row)

	h.Key("m")
	h.Session.Run()
	h.Settle()
	h.Session.SetStack(dap.StackFrame{Id: 9, Name: "<lambda>", Line: 21, Source: &dap.Source{Name: "wc.b3", Path: disasmWC}, InstructionPointerReference: disasmAddr(disasmLambda.base, 1)})
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Len(t, disasmListed(h), 1, "a step into another function in the source mode costs nothing either")

	h.Key("m")
	require.Equal(t, "disassemble *"+disasmAddr(disasmLambda.base, 1), disasmListed(h)[1])
	row, _ = disasmRow(t, h, 1)
	require.Equal(t, " ▶ 0001  LoadArg       0        ; l", row)
}

// A listing that is asked for and arrives after the program has run again is for a stop that is gone: the
// root drops it, and the pane does not show it. The next stop asks again.
func TestDisasmStaleListingIsNotShown(t *testing.T) {
	h := disasmNew(t, disasmConfig())
	h.AllowInFlight = true
	gate := h.Session.Gate("SourceText") // The listing is made when the lines of source are here.
	h.Key("m")
	disasmStop(h, 0x17)
	require.Equal(t, int64(1), h.App.Outstanding(), "the request waits")
	require.Equal(t, "   reading the function…", disasmLines(t, h)[0])

	h.Session.Run()
	h.Settle()
	h.Release(gate)
	require.Equal(t, int64(1), h.App.StaleDropped())
	require.Zero(t, h.App.Outstanding())
	require.Equal(t, "   running", disasmLines(t, h)[0], "the listing of the stop that is gone is not shown")
	require.NotContains(t, h.Frame(), "LoadLocal")

	disasmStop(h, 0x18)
	row, _ := disasmRow(t, h, 0x18)
	require.Equal(t, " ▶ 0018  Call          1, 1", row)
}

// b sets an instruction breakpoint at the address of the instruction that the cursor is on, or of the first
// instruction of the statement that its row says the place of, and deletes the ones that are there; B
// disables them and enables them. The gutter says how each is, and a request that fails is shown.
func TestDisasmBreakpointKeys(t *testing.T) {
	h := disasmStopped(t)
	calls := func(op string) [][]any {
		var out [][]any
		for _, c := range h.Session.CallsOf(op) {
			out = append(out, c.Args)
		}
		return out
	}
	gutterOf := func(ip int) string {
		row, _ := disasmRow(t, h, ip)
		return ansi.Cut(row, 0, disasmGutter)
	}

	h.Key("j", "b") // 0018.
	require.Equal(t, [][]any{{disasmAddr(disasmCount.base, 0x18)}}, calls("AddInstructionBreakpoint"))
	require.Equal(t, " ● ", gutterOf(0x18))
	h.Key("B")
	require.Equal(t, [][]any{{[]int{1}}}, calls("DisableBreakpoints"))
	require.Equal(t, " ○ ", gutterOf(0x18))
	h.Key("B")
	require.Equal(t, [][]any{{[]int{1}}}, calls("EnableBreakpoints"))
	require.Equal(t, " ● ", gutterOf(0x18))
	h.Key("b")
	require.Equal(t, [][]any{{[]int{1}}}, calls("DeleteBreakpoints"))
	require.Equal(t, "   ", gutterOf(0x18))

	// The row of the line of source is at the first instruction of its statement.
	h.Key("k", "k", "k", "k", "k")
	require.Contains(t, h.Status(), "Ln 23/36")
	h.Key("b")
	require.Equal(t, [][]any{{disasmAddr(disasmCount.base, 0x18)}, {disasmAddr(disasmCount.base, 0x14)}}, calls("AddInstructionBreakpoint"))
	require.Equal(t, " ● ", gutterOf(0x14))

	// B where there is none.
	h.Key("j", "j", "B")
	require.Contains(t, h.Status(), "no instruction breakpoint at "+disasmAddr(disasmCount.base, 0x15))

	h.Session.Fail("AddInstructionBreakpoint", errors.New("the debuggee is gone"))
	h.Key("b")
	require.Contains(t, h.Status(), "set breakpoint at "+disasmAddr(disasmCount.base, 0x15)+": the debuggee is gone")
	h.Session.Fail("AddInstructionBreakpoint", nil)

	// From a pane that is not for the cursor of the code, the key goes to the code pane of the IL mode.
	h.Key("ctrl+w", "2")
	require.Equal(t, tui.PaneVariables, h.App.Focus())
	h.Key("b")
	require.Equal(t, " ● ", gutterOf(0x15))
}

// The search looks in the text of the rows: the instructions, what they stand for, and the lines of source.
func TestDisasmSearch(t *testing.T) {
	h := disasmStopped(t)
	h.Key("g", "g", "/")
	h.Type("str.fields")
	h.Key("enter")
	require.Contains(t, h.Status(), "/str.fields [1/2]")
	h.Key("n")
	require.Contains(t, h.Status(), "/str.fields [2/2]")
	h.Key("esc")
	require.Contains(t, h.Status(), "Ln 26/36", "the cursor stays on the match, the instruction")
	row, _ := disasmRow(t, h, 0x16)
	require.Contains(t, row, "str.fields")

	h.Key("g", "g", "/")
	h.Type("str.fields")
	h.Key("enter", "esc")
	require.Contains(t, h.Status(), "Ln 23/36", "the first match is the line of source")
}

// When the program ends the pane keeps the function, and nothing is at the execution point; a debuggee that
// starts again may number its functions another way, and the pane forgets it.
func TestDisasmAfterTheProgramEnds(t *testing.T) {
	h := disasmStopped(t)
	h.Session.Exit(0)
	h.Settle()
	row, _ := disasmRow(t, h, 0x17)
	require.Equal(t, "   0017  LoadLocal     2        ; line", row)
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  count ")

	h.Session.Emit(client.StateChanged{State: client.RunState{Kind: client.StateNotStarted}})
	h.Settle()
	require.Equal(t, "   not started", disasmLines(t, h)[0])
	require.Contains(t, disasmTitle(t, h), "3 Disassembly ─")
}

// disasmScript is the fake session with the breakpoint list that the test writes: the fake binds every
// breakpoint that it is given, and the pane draws more than that.
type disasmScript struct {
	*tuitest.Session
	bps []client.Breakpoint
}

func (s *disasmScript) Breakpoints() []client.Breakpoint { return slices.Clone(s.bps) }

// A breakpoint is marked at the address that the debuggee bound it to, whatever its kind: ● on, ○ off, ◌ one that
// is not bound (an instruction breakpoint, at the address that it asked for), the strongest if there are
// several, and none for a data breakpoint. The mark of the execution point has the middle cell, and the mark of
// a breakpoint that is at it is beside it.
func TestDisasmGutterMarksTheBreakpoints(t *testing.T) {
	fake := tuitest.NewSession()
	s := &disasmScript{Session: fake}
	cfg := disasmConfig()
	cfg.Session, cfg.Subscribe = s, fake.SubscribeManual
	h := tuitest.New(t, cfg, 120, 40)
	h.Executor.OnFunc("disassemble", disasmDebuggee(disasmCount))
	fake.SetSource(disasmWC, disasmSourceText)
	fake.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	fake.SetStack(disasmFrames(0x17)...)
	fake.Stop(client.StopInfo{Reason: "step"})
	h.Send(tui.NotificationMsg{Notifications: fake.TakeNotifications()})
	h.Key("m")
	h.Send(tui.NotificationMsg{Notifications: fake.TakeNotifications()}) // The change of the mode.

	at := func(ip int) string { return disasmAddr(disasmCount.base, ip) }
	bound := func(ip int) client.Location { return client.Location{Address: at(ip)} }
	s.bps = []client.Breakpoint{
		{ID: 1, Kind: client.SourceBreakpoint, Enabled: true, Verified: true, Bound: bound(0x14)},
		{ID: 2, Kind: client.FunctionBreakpoint, Enabled: false, Verified: true, Bound: bound(0x15)},
		{ID: 3, Kind: client.InstructionBreakpoint, Enabled: true, Address: at(0x16)},
		{ID: 4, Kind: client.InstructionBreakpoint, Enabled: true, Verified: true, Address: at(0x17), Bound: bound(0x17)},
		{ID: 5, Kind: client.InstructionBreakpoint, Enabled: false, Verified: true, Address: at(0x18), Bound: bound(0x18)},
		{ID: 6, Kind: client.InstructionBreakpoint, Enabled: true, Verified: true, Address: at(0x18), Bound: bound(0x18)},
		{ID: 7, Kind: client.DataBreakpoint, Enabled: true, Verified: true, Bound: bound(0x19)},
	}
	fake.Emit(client.BreakpointsChanged{})
	h.Send(tui.NotificationMsg{Notifications: fake.TakeNotifications()})
	var rows []string
	for ip := 0x14; ip <= 0x19; ip++ {
		row, _ := disasmRow(t, h, ip)
		rows = append(rows, row)
	}
	require.Equal(t, []string{
		" ● 0014  LoadLocal     0        ; n",
		" ○ 0015  LoadLiteral   3, 2     ; len",
		" ◌ 0016  LoadLiteral   7, 4     ; str.fields",
		"●▶ 0017  LoadLocal     2        ; line",
		" ● 0018  Call          1, 1",
		"   0019  Call          1, 1",
	}, rows)
}

// . goes back to the execution point from wherever the cursor is. A GotoMsg with an address shows the
// function that has it, with the cursor on the instruction, until the program stops or another frame
// is selected; one with no address is not for the pane.
func TestDisasmGotoAndTheExecutionPoint(t *testing.T) {
	h := disasmStopped(t)
	h.Key("g", "g")
	require.Contains(t, h.Status(), "Ln 1/36")
	h.Key(".")
	require.Contains(t, h.Status(), "Ln 27/36")

	h.Send(tui.GotoMsg{File: disasmWC, Line: 13})
	require.Len(t, disasmListed(h), 1)

	h.Send(tui.GotoMsg{File: disasmWC, Line: 21, Address: disasmAddr(disasmLambda.base, 3)})
	require.Equal(t, "disassemble *"+disasmAddr(disasmLambda.base, 3), disasmListed(h)[1])
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  $anon  (browsing) ")
	require.Contains(t, h.Status(), "Ln 5/6", "the cursor is on the instruction")
	require.NotContains(t, strings.Join(disasmLines(t, h), "\n"), "▶", "the frame is not in this function")

	h.Key(".")
	require.Len(t, disasmListed(h), 3)
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  count ")
	require.Contains(t, h.Status(), "Ln 27/36")

	// A stop ends what was asked for.
	h.Send(tui.GotoMsg{Address: disasmAddr(disasmLambda.base, 3)})
	h.Session.Run()
	h.Settle()
	disasmStop(h, 0x17)
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  count ")
	h.Session.Run()
	h.Settle()
	h.Key(".")
	require.Contains(t, h.Status(), "no execution point")
}

// DisasmActionBrowse asks for a function with a prompt, and shows what it is given, which is any location that
// disassemble takes, with the cursor at the top, until the program stops. A function that is not there is
// told, and the pane is as it was. A disassemble that was run at the console is shown too, and so is one
// that the pane was told of while it was hidden, when it becomes visible.
func TestDisasmBrowse(t *testing.T) {
	bindings := append(tui.DefaultBindings(), tui.Binding{Group: tui.GroupPane, Panes: []tui.PaneID{tui.PaneDisassembly}, Keys: []string{"g d"}, Action: tui.DisasmActionBrowse, Help: "Show another function"})
	km, err := tui.NewKeyMap(bindings)
	require.NoError(t, err)
	require.Empty(t, km.Validate(), "the key does not clash with another")
	cfg := disasmConfig()
	cfg.KeyMap = km
	h := disasmNew(t, cfg)
	disasmStop(h, 0x17)
	h.Key("m", "ctrl+w", "3")

	h.Key("g", "d")
	require.Contains(t, h.Frame(), "disassemble ", "the prompt is on the console line")
	h.Type("helper")
	h.Key("enter")
	require.Equal(t, "disassemble helper", disasmListed(h)[1])
	require.Equal(t, []string{
		"   wc.b3:11  var n = 0",
		"   0000  Nil",
		"   0001  Pop           1",
		"   wc.b3:15  return n",
		"   0002  Ret           1",
	}, disasmLines(t, h)[:5], "statements on a line have one row of source")
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  helper  (browsing) ")
	require.Contains(t, h.Status(), "Ln 1/5")

	h.Key("g", "d")
	h.Type("nosuch")
	h.Key("enter")
	require.Contains(t, h.Status(), `there is no function for "disassemble nosuch"`)
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  helper  (browsing) ", "the pane stays as it was")
	h.Key("g", "d")
	h.Key("esc")
	require.Len(t, disasmListed(h), 3)

	// The answer of a disassemble of the console.
	h.Send(tui.CommandResultMsg{Line: "disassemble count", Result: disasmCount.result()})
	require.Len(t, disasmListed(h), 4)
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  count ")
	require.Contains(t, h.Status(), "Ln 27/36", "the cursor is on the execution point, which the function has")
	h.Send(tui.CommandResultMsg{Line: "disassemble", Err: errors.New("failed")})
	h.Send(tui.CommandResultMsg{Line: "print n", Result: cmds.Printed{}})
	require.Len(t, disasmListed(h), 4, "what is not a listing is not for the pane")

	// Hidden, in the source mode: the function is shown when the pane is on the screen.
	h.Key("m")
	h.Send(tui.CommandResultMsg{Line: "disassemble helper", Result: disasmHelper.result()})
	require.Len(t, disasmListed(h), 4)
	h.Key("m")
	require.Equal(t, "disassemble *"+disasmAddr(disasmHelper.base, 0), disasmListed(h)[4])
	require.Contains(t, disasmTitle(t, h), "3 Disassembly  helper  (browsing) ")
}

// A click in the gutter puts the cursor on the row and toggles the instruction breakpoint there, a click on
// the text puts the cursor on the row, and the wheel scrolls the rows without moving the cursor or the focus.
func TestDisasmMouse(t *testing.T) {
	h := disasmStopped(t)
	area := disasmArea(t)
	h.Key("ctrl+w", "1")
	require.Equal(t, tui.PaneSource, h.App.Focus())

	_, y := disasmRow(t, h, 0x16)
	h.Click(area.X+1, y)
	require.Equal(t, tui.PaneDisassembly, h.App.Focus())
	require.Equal(t, [][]any{{disasmAddr(disasmCount.base, 0x16)}}, func() [][]any {
		var out [][]any
		for _, c := range h.Session.CallsOf("AddInstructionBreakpoint") {
			out = append(out, c.Args)
		}
		return out
	}())
	row, _ := disasmRow(t, h, 0x16)
	require.Equal(t, " ● 0016  LoadLiteral   7, 4     ; str.fields", row)
	require.Contains(t, h.Status(), "Ln 26/36")

	_, y = disasmRow(t, h, 0x14)
	h.Click(area.X+10, y)
	require.Contains(t, h.Status(), "Ln 24/36")
	require.Len(t, h.Session.CallsOf("AddInstructionBreakpoint"), 1, "a click on the text sets nothing")

	first := disasmLines(t, h)[0]
	h.WheelUp(area.X+10, area.Y+3)
	require.NotEqual(t, first, disasmLines(t, h)[0])
	require.Contains(t, h.Status(), "Ln 24/36", "the cursor is where it was")
	require.Len(t, h.Session.CallsOf("AddInstructionBreakpoint"), 1)
	h.WheelDown(area.X+10, area.Y+3)
	require.Equal(t, first, disasmLines(t, h)[0])
}

// What the debuggee calls its functions and files, what its instructions say, and the lines of its source, cannot
// change the title or the colors of the terminal, or move its cursor (spec 16.4).
func TestDisasmHostileText(t *testing.T) {
	const evil = "x\x1b]0;pwned\x07\x1b[31my\x1b[2Jz\x1b[8;1;1t"
	h := tuitest.New(t, disasmConfig(), 120, 40)
	h.Session.SetSource(evil, "\n\n  "+evil+"\n")
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	h.Executor.OnFunc("disassemble", func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) {
		ins := func(i int, text string) cmds.Instruction {
			return cmds.Instruction{Position: cmds.Position{Address: disasmAddr(0x5000000, i)}, Text: text}
		}
		first := ins(0, "Load"+evil+" 1, 2 ; "+evil)
		first.File, first.Line, first.Column = evil, 3, 1
		return cmds.Disassembly{Function: "main." + evil, Position: cmds.Position{Address: disasmAddr(0x5000000, 0)}, Total: 2,
			Instructions: []cmds.Instruction{first, ins(1, "Nop")}}, nil
	})
	h.Session.SetStack(dap.StackFrame{Id: 1, Name: evil, Line: 3, Source: &dap.Source{Name: evil, Path: evil}, InstructionPointerReference: disasmAddr(0x5000000, 1)})
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Key("m")
	h.Settle()

	lines := strings.Join(disasmLines(t, h), "\n")
	require.Contains(t, lines, "0000  Loadxyz       1, 2     ; xyz")
	require.Contains(t, lines, "  xyz:3  xyz", "the place has the base name of the file")
	require.Contains(t, disasmTitle(t, h), "Disassembly  xyz ")
	for _, bad := range []string{"pwned", "\x1b]", "\x1b[31m", "\x1b[2J", "\x1b[8;"} {
		require.NotContains(t, h.Styled(), bad)
	}
}
