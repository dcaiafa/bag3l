package tui_test

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The tests of the Source pane: the application with the real pane and the others as titles, on the
// fake session, which is stopped in count, at line 8 of sourcePath.

const sourcePath = "examples/wc.b3"

// sourceText is the program that the tests look at: the one of the mock of spec 16.1, with a shebang and a
// comment before it. Its line 8 is the for of count, and its line 15 calls count from main.
const sourceText = `#!/usr/bin/env bag3l
// wc counts the words of the files it is given.
import "file"
import "str"

func count(path) {
  var n = 0
  for line in file.lines(path) {
    n += len(str.fields(line))
  }
  return n
}

func main(args) {
  var totals = args | map(count)
  print(f"total: {sum(totals)}") // done
  return totals
}
`

// sourceFrames is the stack of a stop in count at the line: the lambda that map calls, which is at line
// 15, map itself, which is native and has no source, and main, at line 15.
func sourceFrames(line int) []dap.StackFrame {
	src := &dap.Source{Name: "wc.b3", Path: sourcePath}
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: line, Source: src},
		{Id: 2, Name: "<lambda>", Line: 15, Source: src},
		{Id: 3, Name: "map", PresentationHint: "subtle"},
		{Id: 4, Name: "main", Line: 15, Source: src},
	}
}

// sourceConfig is the config of the tests: the real Source pane, and a theme that has colors whatever
// NO_COLOR says.
func sourceConfig() tui.Config {
	return tui.Config{Addr: "127.0.0.1:4711", Theme: tui.NewTheme(true), Panes: tuitest.TitlePanes(tui.PaneSource)}
}

// sourceStop stops the program in count at the line.
func sourceStop(h *tuitest.Harness, line int) {
	h.Session.SetStack(sourceFrames(line)...)
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
}

// sourceNew makes the application, with the program stopped in count at the line of the file that has the
// text, and the first reading of it done.
func sourceNew(t *testing.T, w, h int, text string, line int) *tuitest.Harness {
	t.Helper()
	hn := tuitest.New(t, sourceConfig(), w, h)
	hn.Session.SetSource(sourcePath, text)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	sourceStop(hn, line)
	return hn
}

// sourceContent returns the content area of the Source pane on a screen of the default layout.
func sourceContent(t *testing.T, w, h int) tui.Rect {
	t.Helper()
	scr, err := tui.Arrange(tui.LayoutDefault, w, h)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneSource)
	require.True(t, ok)
	return scr.Slots()[i].Content()
}

// sourceRow returns the line of the screen that shows line n of the file.
func sourceRow(t *testing.T, h *tuitest.Harness, n int) string {
	t.Helper()
	re := regexp.MustCompile(`^│.{3} *` + strconv.Itoa(n) + `  `)
	for _, line := range strings.Split(h.Frame(), "\n") {
		if re.MatchString(line) {
			return line
		}
	}
	require.Failf(t, "no such line", "the screen does not show line %d:\n%s", n, h.Frame())
	return ""
}

// sourceGutter returns the three cells that the gutter of line n has before its number: the first space, the
// mark, and the space after it.
func sourceGutter(t *testing.T, h *tuitest.Harness, n int) string {
	t.Helper()
	return string([]rune(sourceRow(t, h, n))[1:4])
}

// sourceLn returns the line that the status bar says the cursor is on, and how many lines the file has.
func sourceLn(t *testing.T, h *tuitest.Harness) (line, total int) {
	t.Helper()
	m := regexp.MustCompile(`Ln (\d+)/(\d+)`).FindStringSubmatch(h.Status())
	require.NotNil(t, m, h.Status())
	line, _ = strconv.Atoi(m[1])
	total, _ = strconv.Atoi(m[2])
	return line, total
}

// sourceCursor returns the line that the cursor is on, which is the one that is in reverse video.
func sourceCursor(t *testing.T, h *tuitest.Harness) int {
	t.Helper()
	re := regexp.MustCompile(`│\x1b\[m` + regexp.QuoteMeta(tui.NewTheme(true).Reverse.Open()) + `.{3} *(\d+)  `)
	for _, line := range strings.Split(h.Styled(), "\n") {
		m := re.FindStringSubmatch(line)
		if m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	require.Fail(t, "no cursor line", h.Styled())
	return 0
}

// sourceArgs returns the arguments of the calls.
func sourceArgs(calls []tuitest.Call) [][]any {
	var out [][]any
	for _, c := range calls {
		out = append(out, c.Args)
	}
	return out
}

// sourceSession is the fake session with a breakpoint list that is as a debuggee would have bound it:
// the fake binds every breakpoint where it was asked, and these tests need one that is not bound, and one
// that was moved to another line. A harness on it does not know the session: the test hands it the
// notifications (see sourceDeliver).
type sourceSession struct {
	*tuitest.Session
	Bound map[int]func(b *client.Breakpoint)
}

func (s *sourceSession) Breakpoints() []client.Breakpoint {
	list := s.Session.Breakpoints()
	for i := range list {
		bind := s.Bound[list[i].ID]
		if bind != nil {
			bind(&list[i])
		}
	}
	return list
}

// sourceDeliver gives the application the notifications that the fake session made.
func sourceDeliver(h *tuitest.Harness, s *sourceSession) {
	h.Send(tui.NotificationMsg{Notifications: s.TakeNotifications()})
}

// The gutter shows each breakpoint (enabled, disabled, not bound, bound to another line than the one
// that was asked for, and set at a column, which is marked inside the line too), the execution point, and
// the selected frame when it is another, with the breakpoint to the left of the arrow when a line has
// both; and the first row says that a native function is selected. The frames are the golden files.
func TestSourceGutter(t *testing.T) {
	ss := &sourceSession{Session: tuitest.NewSession(), Bound: make(map[int]func(*client.Breakpoint))}
	cfg := sourceConfig()
	cfg.Session, cfg.Subscribe = ss, ss.SubscribeManual
	h := tuitest.New(t, cfg, 100, 32)
	ss.SetSource(sourcePath, sourceText)
	ss.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	ss.SetStack(sourceFrames(8)...)

	ctx := context.Background()
	for _, at := range []struct{ line, col int }{{7, 0}, {8, 0}, {11, 0}, {16, 0}, {13, 0}, {9, 5}} {
		_, err := ss.AddSourceBreakpoint(ctx, sourcePath, at.line, at.col)
		require.NoError(t, err)
	}
	// The breakpoint of line 11 is disabled, the one of line 16 could not be bound, and the one that was
	// asked for at line 13, which is blank, was bound to line 14.
	require.NoError(t, ss.DisableBreakpoints(ctx, 3))
	ss.Bound[4] = func(b *client.Breakpoint) {
		b.Verified, b.Bound, b.Message = false, client.Location{}, "no statement there"
	}
	ss.Bound[5] = func(b *client.Breakpoint) { b.Bound.Line = 14 }
	ss.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{2}})
	sourceDeliver(h, ss)

	t.Run("stopped", func(t *testing.T) {
		tuitest.RequireGolden(t, h.Frame())
		for line, want := range map[int]string{7: " ● ", 8: "●▶ ", 9: " ● ", 11: " ○ ", 13: "   ", 14: " ● ", 16: " ◌ "} {
			require.Equal(t, want, sourceGutter(t, h, line), "line %d", line)
		}
	})
	t.Run("selected_frame", func(t *testing.T) {
		h.Key("K")
		sourceDeliver(h, ss)
		require.Equal(t, " ▷ ", sourceGutter(t, h, 15))
		require.Equal(t, "●▶ ", sourceGutter(t, h, 8), "the execution point stays")
		tuitest.RequireGolden(t, h.Frame())
	})
	t.Run("native_frame", func(t *testing.T) {
		h.Key("K")
		sourceDeliver(h, ss)
		require.True(t, strings.HasPrefix(h.Line(1), "│no source: native function map "), h.Line(1))
		require.Equal(t, "   ", sourceGutter(t, h, 15), "the frame has no line")
		tuitest.RequireGolden(t, h.Frame())
	})
	t.Run("bound_elsewhere", func(t *testing.T) {
		// The breakpoint that was asked for at line 13 is shown at line 14, and "b" at either removes it.
		h.Key("1", "3", "G", "b")
		require.Equal(t, [][]any{{[]int{5}}}, sourceArgs(ss.CallsOf("DeleteBreakpoints")))
		sourceDeliver(h, ss)
		require.Equal(t, "   ", sourceGutter(t, h, 14))
	})
}

// The keys of a pane that has 5,000 rows are the Scroller's: the pane gives it the rows and the size, and the
// cursor, the window and the status bar follow the navigation of spec 16.3 on a file that is read once.
func TestSourceNavigation(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 5000; i++ {
		fmt.Fprintf(&sb, "var v%d = %d // line %d\n", i, i, i)
	}
	h := sourceNew(t, 120, 40, sb.String(), 2500)
	content := sourceContent(t, 120, 40)
	half, page := content.H/2, content.H-2

	cursor := func() int {
		line, total := sourceLn(t, h)
		require.Equal(t, 5000, total)
		return line
	}
	require.Equal(t, 2500, cursor(), "the frame is where the cursor is")
	require.Len(t, h.Session.CallsOf("SourceText"), 1)

	for _, step := range []struct {
		keys []string
		want int
	}{
		{[]string{"G"}, 5000},
		{[]string{"g", "g"}, 1},
		{[]string{"1", "2", "G"}, 12},
		{[]string{"ctrl+d"}, 12 + half},
		{[]string{"5", "j"}, 12 + half + 5},
		{[]string{"ctrl+f"}, 12 + half + 5 + page},
		{[]string{"ctrl+u"}, 12 + 5 + page},
		{[]string{"k"}, 12 + 4 + page},
		{[]string{"4", "g", "g"}, 4},
		{[]string{"."}, 2500}, // Back to the execution point.
	} {
		h.Key(step.keys...)
		require.Equal(t, step.want, cursor(), "%v", step.keys)
		require.Contains(t, sourceRow(t, h, step.want), fmt.Sprintf("var v%d = %d", step.want, step.want), "the cursor line is in view")
	}
	h.Key("G")
	require.Contains(t, h.Line(content.Y+content.H-1), "5000  var v5000", "the last line is at the bottom")
	require.Len(t, h.Session.CallsOf("SourceText"), 1, "the file was read once")

	// The wheel scrolls the window by WheelLines, and not the cursor, if the line stays in view.
	h.Key("g", "g")
	h.WheelDown(content.X+10, content.Y+3)
	require.Contains(t, h.Line(content.Y), fmt.Sprintf("%d  var v%d", 1+tui.WheelLines, 1+tui.WheelLines))
	require.Equal(t, 1+tui.WheelLines, cursor(), "the cursor is the first row of the window now")
	h.WheelUp(content.X+10, content.Y+3)
	require.Contains(t, h.Line(content.Y), "   1  var v1")
}

// "b" adds a breakpoint at the cursor line and removes the ones that are there; with a count it is at
// that column, which is marked inside the line; "B" disables and enables; the click in the gutter is "b",
// and the click on the text puts the cursor there. Each is a call of the session with the file and line.
func TestSourceToggleBreakpoint(t *testing.T) {
	h := sourceNew(t, 100, 32, sourceText, 8)
	content := sourceContent(t, 100, 32)
	require.GreaterOrEqual(t, content.H, 18, "the screen shows the whole file")
	adds := func() [][]any { return sourceArgs(h.Session.CallsOf("AddSourceBreakpoint")) }
	deletes := func() [][]any { return sourceArgs(h.Session.CallsOf("DeleteBreakpoints")) }
	require.Equal(t, " ▶ ", sourceGutter(t, h, 8))

	h.Key("b")
	require.Equal(t, [][]any{{sourcePath, 8, 0}}, adds())
	require.Equal(t, "●▶ ", sourceGutter(t, h, 8), "the breakpoint is shown beside the arrow")
	h.Key("b")
	require.Equal(t, [][]any{{[]int{1}}}, deletes())
	require.Equal(t, " ▶ ", sourceGutter(t, h, 8))

	// A count is a column: the debuggee's, in which the n of line 9 is the fifth.
	h.Key("j", "5", "b")
	require.Equal(t, [][]any{{sourcePath, 8, 0}, {sourcePath, 9, 5}}, adds())
	require.Equal(t, " ● ", sourceGutter(t, h, 9))
	require.Contains(t, sourceRow(t, h, 9), "    ●n += len(str.fields(line))", "the mark is inside the line")
	h.Key("5", "b")
	require.Equal(t, [][]any{{[]int{1}}, {[]int{2}}}, deletes(), "the breakpoint at that column is removed")
	require.NotContains(t, sourceRow(t, h, 9), "●")

	// F9 is "b" too. "B" disables the breakpoint of the line, and enables it again.
	h.Key("f9")
	require.Equal(t, [][]any{{sourcePath, 8, 0}, {sourcePath, 9, 5}, {sourcePath, 9, 0}}, adds())
	h.Key("B")
	require.Equal(t, [][]any{{[]int{3}}}, sourceArgs(h.Session.CallsOf("DisableBreakpoints")))
	require.Equal(t, " ○ ", sourceGutter(t, h, 9))
	h.Key("B")
	require.Equal(t, [][]any{{[]int{3}}}, sourceArgs(h.Session.CallsOf("EnableBreakpoints")))
	require.Equal(t, " ● ", sourceGutter(t, h, 9))

	// The mouse: a click in the gutter toggles the line, and one on the text puts the cursor on it.
	h.Click(content.X+1, content.Y+10) // Line 11.
	require.Equal(t, [][]any{{sourcePath, 8, 0}, {sourcePath, 9, 5}, {sourcePath, 9, 0}, {sourcePath, 11, 0}}, adds())
	require.Equal(t, " ● ", sourceGutter(t, h, 11))
	line, _ := sourceLn(t, h)
	require.Equal(t, 9, line, "the click in the gutter did not move the cursor")
	h.Click(content.X+20, content.Y+12) // Line 13.
	line, _ = sourceLn(t, h)
	require.Equal(t, 13, line)
	require.Len(t, adds(), 4)
	h.Key("B")
	require.Contains(t, h.Status(), "no breakpoint on line 13")
}

// A search starts after the cursor and finds the lines that have the text, "n" and "N" go on and back and
// wrap around at the end of the file, and what is found is painted; with no search "n" steps over.
func TestSourceSearch(t *testing.T) {
	h := sourceNew(t, 100, 32, sourceText, 8)
	line := func() int { return sourceCursor(t, h) }
	h.Key("/")
	h.Type("count")
	h.Key("enter")
	require.Equal(t, 15, line(), "the first line after the cursor that has it")
	require.Contains(t, h.Status(), "/count [3/3]")
	require.Contains(t, h.Styled(), tui.NewTheme(true).Match.Apply("count"), "what is found is painted")

	h.Key("n")
	require.Equal(t, 2, line(), "n wraps around to the top")
	require.Contains(t, h.Status(), "search hit the bottom")
	h.Key("n")
	require.Equal(t, 6, line())
	h.Key("N", "N")
	require.Equal(t, 15, line(), "N wraps around to the bottom")
	require.Contains(t, h.Status(), "search hit the top")
	require.Empty(t, h.Session.CallsOf("Next"), "n is not a step while a search is active")

	h.Key("esc")
	h.Key("n")
	require.Len(t, h.Session.CallsOf("Next"), 1, "and it is one when there is no search")
}

// The pane follows the selected frame of the session and nothing else: a stop, and another frame, move the
// cursor to the line of the frame; moving the cursor does not change the frame, and "." goes back to it;
// and when the program runs the marks are gone and the file stays.
func TestSourceFollowsTheFrame(t *testing.T) {
	h := sourceNew(t, 100, 32, sourceText, 8)
	line := func() int { return sourceCursor(t, h) }
	require.Equal(t, 8, line())
	require.Contains(t, h.Line(0), "1 Source  "+sourcePath+" ", "the title has the file")

	h.Key("G")
	require.Equal(t, 18, line())
	require.Contains(t, h.Status(), "wc.b3:8", "scrolling away does not change the frame")
	h.Key(".")
	require.Equal(t, 8, line())

	h.Key("K") // The lambda, which map calls from line 15.
	require.Equal(t, 15, line())
	require.Equal(t, " ▷ ", sourceGutter(t, h, 15))
	h.Key("J")
	require.Equal(t, 8, line())
	require.Equal(t, "   ", sourceGutter(t, h, 15))

	// A new stop follows, wherever the cursor was.
	h.Key("G")
	h.Session.Run()
	h.Settle()
	require.Equal(t, "   ", sourceGutter(t, h, 8), "the execution point is gone while the program runs")
	require.Equal(t, 18, line(), "and the cursor is where it was")
	h.Key(".")
	require.Contains(t, h.Status(), "the program is not stopped")
	sourceStop(h, 9)
	require.Equal(t, 9, line())
	require.Equal(t, " ▶ ", sourceGutter(t, h, 9))
	require.Len(t, h.Session.CallsOf("SourceText"), 1, "the file is not read again for the same version")
}

// What the debuggee sends is shown safely (spec 16.4): the escape sequences of a line, its tabs and its
// carriage returns do not reach the screen, a tab is four spaces, and the gutter of every line is where it
// was. The file still has colors.
func TestSourceSanitizesText(t *testing.T) {
	text := "func main() {\n\tvar s = \"\x1b[31mred\x1b[0m\" // \x1b]0;pwned\x07\x1b[2Jtab\there\n\treturn s\r\n}\n"
	h := sourceNew(t, 100, 20, text, 2)

	for n, want := range map[int]string{
		1: "│   1  func main() {",
		2: `│ ▶ 2      var s = "red" // tab    here`,
		3: "│   3      return s ",
		4: "│   4  }",
	} {
		require.True(t, strings.HasPrefix(sourceRow(t, h, n), want), "line %d: %q", n, sourceRow(t, h, n))
	}
	styled := h.Styled()
	for _, hostile := range []string{"\x1b]", "\x1b[2J", "\x07", "\r", "\t", "\x1b[31mred", "pwned"} {
		require.NotContains(t, styled, hostile)
	}
	require.Contains(t, styled, tui.NewTheme(true).Keyword.Apply("func"), "it was lexed")
}

// A file that does not lex (here a character that is not of the language) is shown as plain text: all of
// it, and with no colors, while the same file without the mistake has them.
func TestSourceLexFailureIsPlainText(t *testing.T) {
	th := tui.NewTheme(true)
	lexes := "var n = 0 // one\nreturn n\n"
	h := sourceNew(t, 100, 20, lexes, 2) // The cursor line has no colors: look at the other.
	require.Contains(t, h.Styled(), th.Keyword.Apply("var"))
	require.Contains(t, h.Styled(), th.Comment.Apply("// one"))

	h = sourceNew(t, 100, 20, "var n = 0 // one\nvar m = $n\nreturn n\n", 3)
	require.Contains(t, h.Frame(), "var m = $n", "the text is there")
	require.Contains(t, h.Frame(), "return n")
	for _, paint := range []tui.Paint{th.Keyword, th.Comment, th.Number} {
		require.NotContains(t, h.Styled(), paint.Open())
	}
}

// "p" and "w" run print and display on a name of the cursor line, as a column of the count says; "gf" and "gd"
// say that they are not implemented, and a line with no name is said.
func TestSourceNames(t *testing.T) {
	h := sourceNew(t, 100, 32, sourceText, 8) // for line in file.lines(path) {
	executed := func() []string {
		var out []string
		for _, e := range h.Executor.Executed() {
			out = append(out, e.Raw)
		}
		return out
	}

	h.Key("p")
	h.Key("w")
	h.Key("2", "0", "p") // Column 20 is in "lines": the name is the expression that it ends.
	h.Key("2", "6", "w")
	require.Equal(t, []string{"print line", "display line", "print file.lines", "display path"}, executed())

	h.Key("2", "j", "p") // Line 10 has only a brace.
	require.Contains(t, h.Status(), "no identifier on line 10")
	require.Len(t, executed(), 4)

	h.Key("g", "f")
	require.Contains(t, h.Status(), "not implemented")
	h.Key("g", "d")
	require.Contains(t, h.Status(), "not implemented")
}

// A GotoMsg shows a place of the code: the file, which is read if it is not the one that is shown, and the
// line. The end of a path is enough, as it is for a breakpoint, and "." goes back to the frame.
func TestSourceGoto(t *testing.T) {
	h := sourceNew(t, 100, 32, sourceText, 8)
	h.Session.SetSource("lib/util.b3", "func twice(x) {\n  return x * 2\n}\n")

	h.Send(tui.GotoMsg{File: "util.b3", Line: 2})
	require.Contains(t, h.Line(0), "Source  lib/util.b3")
	require.Equal(t, 2, sourceCursor(t, h))
	require.Contains(t, sourceRow(t, h, 2), "return x * 2")
	require.Equal(t, "   ", sourceGutter(t, h, 2), "the frame is in another file")

	h.Send(tui.GotoMsg{Line: 3}) // No file: another line of this one.
	require.Equal(t, 3, sourceCursor(t, h))
	h.Send(tui.GotoMsg{File: "nothing.b3", Line: 1})
	require.Contains(t, h.Status(), "no source file nothing.b3")
	require.Contains(t, h.Line(0), "Source  lib/util.b3", "and the file that was shown stays")

	h.Key(".")
	require.Contains(t, h.Line(0), "Source  "+sourcePath)
	require.Equal(t, 8, sourceCursor(t, h))
	require.Equal(t, " ▶ ", sourceGutter(t, h, 8))
}

// The pane tells the executor what it shows (the commands of the console that leave the file to "what is being
// viewed" are about it): the file and the line of the cursor, at a stop and as the cursor moves, the file that
// was gone to, and the frame again when the pane goes back to it. A pane that shows no file tells nothing.
func TestSourceTellsTheExecutorWhatItShows(t *testing.T) {
	h := tuitest.New(t, sourceConfig(), 100, 32)
	view := func() cmds.View {
		t.Helper()
		v, err := h.Executor.Current()
		require.NoError(t, err)
		return v
	}
	_, err := h.Executor.Current()
	require.Error(t, err, "nothing is shown yet")

	h.Session.SetSource(sourcePath, sourceText)
	h.Session.SetSource("lib/util.b3", "func twice(x) {\n  return x * 2\n}\n")
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	sourceStop(h, 8)
	require.Equal(t, cmds.View{File: sourcePath, Line: 8}, view(), "the frame, which the pane follows")

	h.Key("j", "j")
	require.Equal(t, cmds.View{File: sourcePath, Line: 10}, view(), "the cursor moved away from the execution point")
	h.Key("1", "5", "G")
	require.Equal(t, cmds.View{File: sourcePath, Line: 15}, view())
	content := sourceContent(t, 100, 32)
	h.Click(content.X+20, content.Y+11) // The mouse puts the cursor on line 12.
	require.Equal(t, cmds.View{File: sourcePath, Line: 12}, view())

	h.Send(tui.GotoMsg{File: "util.b3", Line: 2})
	require.Equal(t, cmds.View{File: "lib/util.b3", Line: 2}, view(), "another file, which break and list are about now")
	h.Key(".")
	require.Equal(t, cmds.View{File: sourcePath, Line: 8}, view(), "the frame again")

	// The program runs: the executor goes back to the frame, and the pane tells it where it is at the next stop.
	h.Key("n")
	_, err = h.Executor.Current()
	require.Error(t, err)
	sourceStop(h, 9)
	require.Equal(t, cmds.View{File: sourcePath, Line: 9}, view())
}

// The pane reads the session only while it is visible, and when it becomes visible: in IL mode on a small
// terminal the Disassembly pane has the room, and a stop that comes then costs the Source pane nothing.
func TestSourceReadsWhileVisible(t *testing.T) {
	h := tuitest.New(t, sourceConfig(), 70, 18)
	h.Session.SetMode(client.ModeIL)
	h.Settle()
	h.Session.SetSource(sourcePath, sourceText)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	sourceStop(h, 8)
	require.NotContains(t, h.Frame(), "Source")
	require.Empty(t, h.Session.CallsOf("SourceText"))

	h.Key("m") // The source mode shows the Source pane: now it reads.
	require.Len(t, h.Session.CallsOf("SourceText"), 1)
	require.Equal(t, " ▶ ", sourceGutter(t, h, 8))
}
