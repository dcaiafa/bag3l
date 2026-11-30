package tui_test

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// The Output pane is tested in the zoomed screen, where it has the room, and in the layout of the spec,
// where it has a few rows. The program writes through the fake session (Emit), as the real one does, and
// a piece of output that is made to be cut where the real ones are not goes to the pane as it is
// (Harness.Send), which is how the bytes of a character that a write split reach it.

// outputRig is the application with the real Output pane, which the test keeps to ask what it says at
// the right of the status bar: the status bar shows a message in its place while there is one.
type outputRig struct {
	*tuitest.Harness
	Pane *tui.OutputPane
}

// Hint is what the pane says at the right of the status bar while it has the focus.
func (r *outputRig) Hint() string { return r.Pane.StatusHint() }

// newOutputRig makes the application at the size, with the theme with colors unless cfg has one. The
// other panes only draw their titles.
func newOutputRig(t testing.TB, cfg tui.Config, w, h int) *outputRig {
	t.Helper()
	r := &outputRig{}
	if cfg.Theme == nil {
		cfg.Theme = tui.NewTheme(true)
	}
	cfg.Panes = tuitest.TitlePanes(tui.PaneOutput)
	cfg.Panes[tui.PaneOutput] = func(env *tui.Env) tui.Pane {
		r.Pane = tui.NewOutputPane(env)
		return r.Pane
	}
	r.Harness = tuitest.New(t, cfg, w, h)
	return r
}

// focusOutput gives the focus to the Output pane, which brings it in front of the console, and zooms its
// slot if zoomed, so that it has the whole screen.
func (r *outputRig) focusOutput(t testing.TB, w, h int, zoomed bool) {
	t.Helper()
	scr, err := tui.Arrange(tui.LayoutDefault, w, h)
	require.NoError(t, err)
	r.Key("ctrl+w", strconv.Itoa(scr.Number(tui.PaneOutput)))
	require.Equal(t, tui.PaneOutput, r.App.Focus())
	if zoomed {
		r.Key("ctrl+w", "z")
	}
}

// outputFocused makes the application at 120x40, for a program that the debugger launched, with the
// Output pane focused and zoomed.
func outputFocused(t testing.TB) *outputRig {
	t.Helper()
	r := newOutputRig(t, tui.Config{Launched: true}, 120, 40)
	r.focusOutput(t, 120, 40, true)
	return r
}

// outputArea returns the rows of the Output pane on the screen at 120x40: the content of its slot less
// the console line, which is the last row of it.
func outputArea(t testing.TB, zoomed bool) tui.Rect {
	t.Helper()
	scr, err := tui.Arrange(tui.LayoutDefault, 120, 40)
	require.NoError(t, err)
	i, ok := scr.SlotOf(tui.PaneOutput)
	require.True(t, ok)
	if zoomed {
		scr, i = scr.Zoom(i), 0
	}
	c := scr.Slots()[i].Content()
	c.H--
	return c
}

// outputLines returns the rows of the area as the frame draws them, without the spaces at the end.
func outputLines(h *outputRig, area tui.Rect) []string {
	var lines []string
	for y := area.Y; y < area.Y+area.H; y++ {
		lines = append(lines, strings.TrimRight(ansi.Cut(h.Line(y), area.X, area.X+area.W), " "))
	}
	return lines
}

// outputShown is outputLines without the blank rows at the end, which are what an area has that the
// pane has fewer rows than.
func outputShown(h *outputRig, area tui.Rect) []string {
	lines := outputLines(h, area)
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// outputWrite makes the program write the text to a stream: the notification reaches the pane as it
// does in a program, after the bridge has sanitized it.
func outputWrite(h *outputRig, category, text string) {
	h.TB.Helper()
	h.Session.Emit(client.Output{Category: category, Text: text})
	h.Settle()
}

// outputNumbered returns the lines "<prefix> 00005\n" for the numbers from..to.
func outputNumbered(prefix string, from, to int) string {
	var sb strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&sb, "%s %05d\n", prefix, i)
	}
	return sb.String()
}

// A program writes in pieces that end anywhere: in the middle of a line, which waits for its newline;
// of two streams, each of which has its own line, so that a line is never made of both, and the rows
// are in the order that the lines end.
func TestOutputJoinsThePiecesOfLines(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	require.Empty(t, outputShown(h, area), "no output yet")

	outputWrite(h, "stdout", "hel")
	require.Equal(t, []string{"  hel"}, outputShown(h, area), "a line that has not ended is shown as it grows")
	outputWrite(h, "stdout", "lo\nwor")
	require.Equal(t, []string{"  hello", "  wor"}, outputShown(h, area))
	outputWrite(h, "stdout", "ld\n")
	require.Equal(t, []string{"  hello", "  world"}, outputShown(h, area))

	// Two streams write at the same time: the lines that have not ended are below the rows, in the order
	// of the streams, and a row is made when its line ends: the rows are in the order that the lines end.
	outputWrite(h, "stdout", "ab")
	outputWrite(h, "stderr", "XY")
	require.Equal(t, []string{"  hello", "  world", "  ab", "! XY"}, outputShown(h, area))
	outputWrite(h, "stderr", "Z\n")
	require.Equal(t, []string{"  hello", "  world", "! XYZ", "  ab"}, outputShown(h, area))
	outputWrite(h, "stdout", "cd\n")
	require.Equal(t, []string{"  hello", "  world", "! XYZ", "  abcd"}, outputShown(h, area))

	// The notices of the debuggee are a stream of their own, and so is any other category.
	outputWrite(h, "stdout", "one")
	outputWrite(h, "console", "coroutine \"w\" ended with an error: boom\n")
	outputWrite(h, "telemetry", "tm\n")
	outputWrite(h, "stdout", "two\n")
	want := []string{
		"  hello", "  world", "! XYZ", "  abcd",
		"  coroutine \"w\" ended with an error: boom", "  tm", "  onetwo",
	}
	require.Equal(t, want, outputShown(h, area))

	// Empty lines are rows.
	outputWrite(h, "stdout", "\n\nlast\n")
	require.Equal(t, append(want, "", "", "  last"), outputShown(h, area))
}

// The pieces of a character are joined: the bytes of one that a write split are not two bad ones.
func TestOutputJoinsTheBytesOfACharacter(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)

	// A character of two bytes, of three and of four, each cut in the middle, and one cut at every byte.
	for _, piece := range []string{"caf\xc3", "\xa9 \xe2\x82", "\xac \xf0\x9f", "\x98\x80 \xf0", "\x9f", "\x98", "\x80\n"} {
		h.Send(client.Output{Category: "stdout", Text: piece})
	}
	require.Equal(t, []string{"  café € 😀 😀"}, outputShown(h, area))

	// What is not a character at all is replaced, and the rest of the line is not lost.
	h.Send(client.Output{Category: "stdout", Text: "bad \xff\xfe end\n"})
	require.Equal(t, "  bad �� end", outputShown(h, area)[1])
}

// The line is sanitized when it is whole (spec 16.4), and not each piece alone: an escape sequence that
// was cut in two is removed as it would have been whole. A tab is four spaces, the carriage of a line that
// ends in CR LF is gone, and so are the other controls and the characters that reorder the text.
func TestOutputSanitizesTheWholeLine(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)

	h.Send(client.Output{Category: "stdout", Text: "\x1b[3"})
	h.Send(client.Output{Category: "stdout", Text: "1mred\x1b[0m\n"})
	h.Send(client.Output{Category: "stdout", Text: "a\tb\r\n\x07bell ‮evil‬\x1b]0;title\x07 \x1b[2J!\n"})
	require.Equal(t, []string{"  red", "  a    b", "  bell evil !"}, outputShown(h, area))
	require.NotContains(t, h.Styled(), "\x1b[2J")
	require.NotContains(t, h.Styled(), "title")
}

// A line that has not ended when the program exits, or the connection ends, is a row: its newline will
// not come. It is shown before, and is not a row until then (the position of the cursor has no more rows
// than there are). A program that is only stopped, or runs, has not ended its line.
func TestOutputEndsTheLinesWhenTheOutputEnds(t *testing.T) {
	for name, end := range map[string]func(h *outputRig){
		"exit":       func(h *outputRig) { h.Session.Exit(0) },
		"disconnect": func(h *outputRig) { h.Session.Disconnect(client.ErrClosed) },
	} {
		t.Run(name, func(t *testing.T) {
			h := outputFocused(t)
			area := outputArea(t, true)
			outputWrite(h, "stdout", "done\nno newline")
			outputWrite(h, "stderr", "no newline either")
			h.Send(client.Output{Category: "console", Text: "\x1b[0m"}) // Nothing once it is sanitized: not shown.
			want := []string{"  done", "  no newline", "! no newline either"}
			require.Equal(t, want, outputShown(h, area))
			require.Equal(t, "Ln 1/1", h.Hint(), "only the first line is a row")
			end(h)
			h.Settle()
			require.Equal(t, want, outputShown(h, area))
			require.Equal(t, "Ln 3/3", h.Hint(), "and now they all are")
		})
	}

	h := outputFocused(t)
	area := outputArea(t, true)
	outputWrite(h, "stdout", "Name: ")
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	require.Equal(t, []string{"  Name:"}, outputShown(h, area), "the prompt is on the screen when the program stops")
	h.Session.Run()
	h.Settle()
	outputWrite(h, "stdout", "Bob\n")
	require.Equal(t, []string{"  Name: Bob"}, outputShown(h, area))
}

// When the notifications were missed the rest of the lines that were not ended will not come: they are
// rows, and a row says where the output is lost. The ResyncMsg of the start of the program is not that.
func TestOutputMarksWhereOutputWasMissed(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	require.Empty(t, outputShown(h, area), "the resync of the start says nothing")

	outputWrite(h, "stdout", "before\nhalf a li")
	require.Equal(t, []string{"  before", "  half a li"}, outputShown(h, area))
	require.Equal(t, "Ln 1/1", h.Hint())
	h.Send(tui.ResyncMsg{})
	require.Equal(t, []string{"  before", "  half a li", "  -- some output was missed --"}, outputShown(h, area))
	require.Equal(t, "Ln 3/3", h.Hint(), "the line is a row, and so is the mark")
	outputWrite(h, "stdout", "ne\n")
	require.Equal(t, "  ne", outputShown(h, area)[3], "and what follows is a line of its own")
}

// A line that has not ended is on the screen as it grows, below the last row, with the gutter and the
// paint of its stream: a prompt that the program writes with no newline, and then waits for its stdin.
// It is no row (the position of the cursor does not count it), and when its newline comes it is the row,
// where the line was, and not a second one.
func TestOutputShowsALineThatHasNotEnded(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)

	outputWrite(h, "stdout", "Counting words\nin notes.txt\n")
	outputWrite(h, "stdout", "Name: ")
	require.Equal(t, []string{"  Counting words", "  in notes.txt", "  Name:"}, outputShown(h, area),
		"the prompt is shown at once, right below the rows")
	require.Equal(t, "Ln 2/2", h.Hint(), "and it is no row yet")

	outputWrite(h, "stdout", "Bo")
	require.Equal(t, []string{"  Counting words", "  in notes.txt", "  Name: Bo"}, outputShown(h, area), "it grows")
	outputWrite(h, "stdout", "b\n")
	require.Equal(t, []string{"  Counting words", "  in notes.txt", "  Name: Bob"}, outputShown(h, area),
		"and its newline makes it a row, which is not shown twice")
	require.Equal(t, "Ln 3/3", h.Hint())
	outputWrite(h, "stdout", "next\n")
	require.Equal(t, []string{"  Counting words", "  in notes.txt", "  Name: Bob", "  next"}, outputShown(h, area))

	// The same for stderr, which has its mark and its paint, and for both streams at once: the lines that
	// have not ended are in the order of the streams, and the row that is made first is above the other.
	theme := tui.NewTheme(true)
	outputWrite(h, "stderr", "warning: ")
	require.Equal(t, "! warning:", outputShown(h, area)[4])
	require.Contains(t, h.Styled(), theme.Stderr.Apply("warning: "))
	outputWrite(h, "stdout", "Age: ")
	require.Equal(t, []string{"  next", "  Age:", "! warning:"}, outputShown(h, area)[3:])
	outputWrite(h, "stderr", "low disk\n")
	require.Equal(t, []string{"  next", "! warning: low disk", "  Age:"}, outputShown(h, area)[3:])
	outputWrite(h, "stdout", "42\n")
	require.Equal(t, []string{"  next", "! warning: low disk", "  Age: 42"}, outputShown(h, area)[3:])
	require.Equal(t, "Ln 6/6", h.Hint())

	// A line that is nothing once it is sanitized has nothing to show.
	h.Send(client.Output{Category: "stdout", Text: "\x1b[0m"})
	require.Len(t, outputShown(h, area), 6)
	h.Send(client.Output{Category: "stdout", Text: "x\n"})
	require.Equal(t, "  x", outputShown(h, area)[6])
}

// With a line that has not ended the pane goes on following the tail, which is above it, and stops when the
// user scrolls up, where the line is not shown and the view does not move; the scrollback keeps its 10,000
// rows, and the line is not one of them.
func TestOutputFollowsAndKeepsTheRingWithALineThatHasNotEnded(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	var all []string // Every row there was, as it is drawn.
	stdout := func(from, to int) {
		h.Session.Emit(client.Output{Category: "stdout", Text: outputNumbered("line", from, to)})
		for i := from; i <= to; i++ {
			all = append(all, fmt.Sprintf("  line %05d", i))
		}
		h.Settle()
	}
	// tail is what the pane shows at the end: the last rows, and below them the line that has not ended.
	tail := func(live string) []string {
		return slices.Concat(all[len(all)-(area.H-1):], []string{live})
	}

	outputWrite(h, "stderr", "working")
	stdout(1, 100)
	require.Equal(t, tail("! working"), outputLines(h, area))
	stdout(101, 101)
	require.Equal(t, tail("! working"), outputLines(h, area), "it follows")

	// Its newline makes it a row, in the place of the line: nothing moves, and nothing is shown twice.
	outputWrite(h, "stderr", " 50%\n")
	all = append(all, "! working 50%")
	require.Equal(t, all[len(all)-area.H:], outputLines(h, area))
	require.Equal(t, "Ln 102/102", h.Hint())

	// Scrolled up, the line is not shown, and what comes does not move the view.
	outputWrite(h, "stderr", "again")
	h.Key("k")
	view := outputLines(h, area)
	require.NotContains(t, view, "! again")
	stdout(102, 110)
	require.Equal(t, view, outputLines(h, area))
	h.Key("G")
	require.Equal(t, tail("! again"), outputLines(h, area), "G follows again, and the line is back")
	h.WheelUp(area.X+4, area.Y+3)
	view = outputLines(h, area)
	require.NotContains(t, view, "! again", "so does the wheel")
	for range 10 {
		h.WheelDown(area.X+4, area.Y+3)
	}
	require.Equal(t, tail("! again"), outputLines(h, area))

	// The scrollback is full: it keeps the last 10,000 rows, with the line below them.
	stdout(111, 10_200)
	kept := all[len(all)-10_000:]
	require.Equal(t, tail("! again"), outputLines(h, area))
	require.Equal(t, "Ln 10000/10000", h.Hint(), "the line is not a row")
	h.Key("g", "g")
	require.Equal(t, kept[:area.H], outputLines(h, area))
	require.Equal(t, "Ln 1/10000", h.Hint())
	h.Key("G")
	require.Equal(t, tail("! again"), outputLines(h, area))

	// Its newline, with the scrollback full: the oldest row is given up for it.
	outputWrite(h, "stderr", " 3\n")
	all = append(all, "! again 3")
	require.Equal(t, all[len(all)-area.H:], outputLines(h, area))
	h.Key("g", "g")
	require.Equal(t, all[len(all)-10_000:][:area.H], outputLines(h, area))
}

// The scrollback keeps the last 10,000 lines, in a flood as well: the oldest are given up. It is compared
// with a list that keeps them all, after pieces of a few lines, a flood of many notifications that the
// program receives in one message, and a piece of output that is more than the scrollback holds.
func TestOutputKeepsTheLastTenThousandLines(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	var all []string // Every row there was, as it is drawn.
	stdout := func(prefix string, from, to int) {
		h.Session.Emit(client.Output{Category: "stdout", Text: outputNumbered(prefix, from, to)})
		for i := from; i <= to; i++ {
			all = append(all, fmt.Sprintf("  %s %05d", prefix, i))
		}
	}
	// check compares the first and the last rows of the pane with the last 10,000 rows there were.
	check := func() {
		t.Helper()
		h.Settle()
		kept := all[max(len(all)-10_000, 0):]
		h.Key("g", "g")
		require.Equal(t, kept[:area.H], outputLines(h, area))
		require.Equal(t, fmt.Sprintf("Ln 1/%d", len(kept)), h.Hint())
		h.Key("G")
		require.Equal(t, kept[len(kept)-area.H:], outputLines(h, area))
		require.Equal(t, fmt.Sprintf("Ln %d/%d", len(kept), len(kept)), h.Hint())
	}

	stdout("line", 1, 10_000)
	check()
	h.Key("g", "g")
	require.Equal(t, "  line 00001", outputLines(h, area)[0], "the 10,000th line is kept with the first")

	stdout("line", 10_001, 10_001)
	check()
	h.Key("g", "g")
	require.Equal(t, "  line 00002", outputLines(h, area)[0], "and the next one gives up the oldest")

	// A flood: a few thousand lines in many notifications, of both streams, which arrive in one message.
	for from := 10_002; from <= 30_000; from += 500 {
		stdout("line", from, min(from+499, 30_000))
		h.Session.Emit(client.Output{Category: "stderr", Text: "oops\n"})
		all = append(all, "! oops")
	}
	check()

	// One piece of output that is more than the scrollback holds.
	stdout("big", 1, 25_000)
	check()
	h.Key("g", "g")
	require.Equal(t, "  big 15001", outputLines(h, area)[0])
}

// A line that is longer than a row can be is split into rows, at a character, so that the memory of the
// pane is bounded by its rows. One that has not ended is not waited for when it is that long.
func TestOutputSplitsLongLines(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)

	outputWrite(h, "stdout", strings.Repeat("x", 20_000)+"\n")
	require.Equal(t, "Ln 3/3", h.Hint())
	outputWrite(h, "stdout", strings.Repeat("y", 8191)+"é\n") // The character is cut by the end of the row.
	require.Equal(t, "Ln 5/5", h.Hint())
	require.Equal(t, "  é", outputShown(h, area)[4], "the character is whole, in the next row")

	outputWrite(h, "stderr", strings.Repeat("z", 20_000)) // No newline.
	require.Equal(t, "Ln 7/7", h.Hint(), "the first two rows of it are rows already")
	require.True(t, strings.HasPrefix(outputShown(h, area)[7], "! zzzz"), "and the rest of it is shown")
	outputWrite(h, "stderr", "end\n")
	require.Equal(t, "Ln 8/8", h.Hint())
	h.Key("/")
	h.Type("zend") // The end of the line that was joined: only the row that it ends is a match.
	h.Key("enter")
	require.Equal(t, "/zend [1/1]", h.Hint())
}

// While the view is at the end it follows the new rows, and when the user moves up, with the keys or
// with the wheel, it stays where it is, until the cursor is at the last row again.
func TestOutputFollowsTheTailUntilItIsScrolledUp(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	last := func() string { return outputShown(h, area)[area.H-1] }

	outputWrite(h, "stdout", outputNumbered("line", 1, 100))
	require.Equal(t, "  line 00100", last())
	outputWrite(h, "stdout", outputNumbered("line", 101, 101))
	require.Equal(t, "  line 00101", last(), "it follows")

	h.Key("k")
	view := outputLines(h, area)
	outputWrite(h, "stdout", outputNumbered("line", 102, 110))
	require.Equal(t, view, outputLines(h, area), "it stopped when the cursor moved up")
	require.Equal(t, "Ln 100/110", h.Hint())

	h.Key("G")
	require.Equal(t, "  line 00110", last())
	outputWrite(h, "stdout", outputNumbered("line", 111, 111))
	require.Equal(t, "  line 00111", last(), "G starts it again")

	h.WheelUp(area.X+4, area.Y+3)
	view = outputLines(h, area)
	outputWrite(h, "stdout", outputNumbered("line", 112, 120))
	require.Equal(t, view, outputLines(h, area), "the wheel up stopped it")

	for range 10 {
		h.WheelDown(area.X+4, area.Y+3)
	}
	require.Equal(t, "  line 00120", last())
	outputWrite(h, "stdout", outputNumbered("line", 121, 121))
	require.Equal(t, "  line 00121", last(), "and the wheel down to the end starts it again")
}

// The wheel scrolls the pane under the pointer, by three lines, and the focus stays where it was; the
// output that comes while the pane is not focused is kept, and does not move the view.
func TestOutputWheelScrollsWithoutTheFocus(t *testing.T) {
	h := newOutputRig(t, tui.Config{}, 120, 40)
	h.focusOutput(t, 120, 40, false)
	area := outputArea(t, false)
	require.GreaterOrEqual(t, area.H, 3)
	h.Key("ctrl+w", "1")
	require.Equal(t, tui.PaneSource, h.App.Focus())
	require.Equal(t, tui.PaneOutput, h.App.Front(tui.PaneConsole), "it stays in front of the console")

	outputWrite(h, "stdout", outputNumbered("line", 1, 50))
	require.Equal(t, "  line 00050", outputShown(h, area)[area.H-1])

	h.WheelUp(area.X+4, area.Y+1)
	require.Equal(t, tui.PaneSource, h.App.Focus(), "the wheel does not move the focus")
	require.Equal(t, fmt.Sprintf("  line %05d", 50-3), outputShown(h, area)[area.H-1])
	outputWrite(h, "stdout", outputNumbered("line", 51, 60))
	require.Equal(t, fmt.Sprintf("  line %05d", 50-3), outputShown(h, area)[area.H-1], "it does not follow")
}

// Output that comes while the pane is behind the console is kept, and is there when it is brought forward.
func TestOutputKeepsTheLinesWhileItIsHidden(t *testing.T) {
	h := newOutputRig(t, tui.Config{}, 120, 40)
	require.Equal(t, tui.PaneConsole, h.App.Front(tui.PaneOutput))
	outputWrite(h, "stdout", "while you were away\n")
	outputWrite(h, "stderr", "and this\n")

	h.focusOutput(t, 120, 40, false)
	require.Equal(t, []string{"  while you were away", "! and this"}, outputShown(h, outputArea(t, false)))
}

// The rows of stderr are tinted and have a mark in the gutter, so that they are told apart with no color too.
func TestOutputMarksStderr(t *testing.T) {
	for name, colors := range map[string]bool{"with colors": true, "no color": false} {
		t.Run(name, func(t *testing.T) {
			theme := tui.NewTheme(colors)
			h := newOutputRig(t, tui.Config{Theme: theme}, 120, 40)
			h.focusOutput(t, 120, 40, true)
			outputWrite(h, "stdout", "to stdout\n")
			outputWrite(h, "stderr", "to stderr\n")
			outputWrite(h, "console", "a notice\n") // The last row is the cursor's, which has no paint of its own.

			require.Equal(t, []string{"  to stdout", "! to stderr", "  a notice"}, outputShown(h, outputArea(t, true)))
			styled := h.Styled()
			require.NotEmpty(t, theme.Stderr.Open(), "stderr has a paint, with or without colors")
			require.Contains(t, styled, theme.Stderr.Apply("to stderr"))
			require.Contains(t, styled, theme.Stderr.Apply("!"))
			require.NotContains(t, styled, theme.Stderr.Apply("to stdout"))
			require.NotContains(t, styled, theme.Stderr.Apply("a notice"))
		})
	}
}

// "i" asks for a line on the console line, and sends it to the stdin of the debuggee: the command is run
// as the console would run it, and what the executor answers is the answer.
func TestOutputStdinSendsALine(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	h.Executor.On("stdin", cmds.StdinSent{Bytes: 6}, nil)

	h.Key("i")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	require.Contains(t, h.Line(area.Y+area.H), "stdin: ", "the console line asks for it")
	h.Type("hello")
	h.Key("enter")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Equal(t, []tuitest.Executed{{Name: "stdin", Raw: "stdin hello"}}, h.Executor.Executed())
	require.NotContains(t, h.Status(), "launch mode")

	// The line is sent as it is: its blanks, and what the command language reads elsewhere.
	h.Key("i")
	h.Type("  a; b # c ")
	h.Key("enter")
	require.Equal(t, "stdin   a; b # c ", h.Executor.Executed()[1].Raw)

	// An empty line is a line, which a program that waits for Enter wants.
	h.Key("i", "enter")
	require.Len(t, h.Executor.Executed(), 3)
	require.Equal(t, "stdin", h.Executor.Executed()[2].Name)

	// Esc sends nothing.
	h.Key("i")
	h.Type("never")
	h.Key("esc")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Len(t, h.Executor.Executed(), 3)
}

// Attached to a program that the debugger did not start there is no stdin to send to: "i" says so on the
// status bar, in words, and does not open the prompt, so that nobody types a line that cannot go anywhere.
// The commands that the console runs are the executor's, which has its own answer for them.
func TestOutputStdinIsRefusedInTheAttachMode(t *testing.T) {
	h := newOutputRig(t, tui.Config{}, 120, 40)
	h.focusOutput(t, 120, 40, true)

	h.Key("i")
	require.Equal(t, tui.InputNormal, h.App.Input(), "no prompt was opened")
	require.Contains(t, h.Status(), "stdin: only in launch mode (the debugger did not start this program)")
	require.Empty(t, h.Executor.Executed(), "and nothing was asked of the executor")
	h.Key("j")
	require.NotContains(t, h.Status(), "launch mode", "the message goes with the next key")

	// The program that the debugger launched has it, in the same layout and with the same keys.
	h = newOutputRig(t, tui.Config{Launched: true}, 120, 40)
	h.focusOutput(t, 120, 40, true)
	h.Key("i")
	require.Equal(t, tui.InputPrompt, h.App.Input())
}

// The executor says why a stdin failed, when the debugger was told that it launched the program and the
// executor knows it did not: the status bar says so, in words, since the console that shows the result of a
// command is behind this pane. Any other failure is said as well, and a stdin that was typed at the console
// is the console's to report.
func TestOutputStdinSaysWhyItFailed(t *testing.T) {
	h := outputFocused(t)
	h.Executor.On("stdin", nil, &cmds.Error{Command: "stdin", Err: cmds.ErrLaunchOnly})
	h.Key("i")
	h.Type("hello")
	h.Key("enter")
	require.Equal(t, []tuitest.Executed{{Name: "stdin", Raw: "stdin hello"}}, h.Executor.Executed())
	require.Contains(t, h.Status(), "stdin: only in launch mode (the debugger did not start this program)")
	h.Key("j")
	require.NotContains(t, h.Status(), "launch mode", "the message goes with the next key")

	h.Executor.On("stdin", nil, &cmds.Error{Command: "stdin", Err: errors.New("the pipe is closed")})
	h.Key("i")
	h.Type("again")
	h.Key("enter")
	require.Contains(t, h.Status(), "stdin: the pipe is closed")

	h.Key("j")
	h.Key(":")
	h.Type("stdin typed")
	h.Key("enter")
	require.Len(t, h.Executor.Executed(), 3)
	require.NotContains(t, h.Status(), "the pipe is closed")
}

// The search looks in the text of the rows and not in their gutter, in the stderr rows as well, and goes
// on looking at the rows that come.
func TestOutputSearch(t *testing.T) {
	h := outputFocused(t)
	outputWrite(h, "stdout", "alpha\nneedle one\nbeta\n")
	outputWrite(h, "stderr", "needle two\n")
	outputWrite(h, "stdout", "gamma\n")

	h.Key("/")
	h.Type("needle")
	h.Key("enter")
	require.Equal(t, "/needle [1/2]", h.Hint())
	h.Key("n")
	require.Equal(t, "/needle [2/2]", h.Hint())
	h.Key("n")
	require.Equal(t, "/needle [1/2]", h.Hint(), "it wraps")
	require.Contains(t, h.Styled(), tui.NewTheme(true).Match.Apply("needle"), "the matches are painted")

	outputWrite(h, "stdout", "a needle three\n")
	require.Equal(t, "/needle [1/3]", h.Hint())
	h.Key("N")
	require.Equal(t, "/needle [3/3]", h.Hint())

	h.Key("esc")
	h.Key("/")
	h.Type("!")
	h.Key("enter")
	require.Contains(t, h.Status(), "no match: !", "the mark of stderr is not text")
}

// With the scrollback full, new rows push the oldest out at the head and the view of a reader who is
// scrolled up does not move: the same lines are on the screen, and the cursor is on the same line. The
// search forgets the matches that were pushed out. A piece that is more than the scrollback holds, which
// takes all the rows of the reader away, leaves the view at the oldest row that is left, not following.
func TestOutputDroppingTheOldestKeepsTheView(t *testing.T) {
	h := outputFocused(t)
	area := outputArea(t, true)
	var sb strings.Builder
	for i := 1; i <= 10_000; i++ {
		fmt.Fprintf(&sb, "line %05d", i)
		if i == 60 || i == 9_000 {
			sb.WriteString(" needle")
		}
		sb.WriteString("\n")
	}
	outputWrite(h, "stdout", sb.String())

	h.Key("5", "0", "0", "0", "G")
	view := outputLines(h, area)
	require.Contains(t, view, "  line 05000")
	require.Equal(t, "Ln 5000/10000", h.Hint())
	reverse := tui.NewTheme(true).Reverse.Open()
	require.Contains(t, h.Styled(), reverse+"  line 05000", "the cursor is on it")

	outputWrite(h, "stdout", outputNumbered("new", 1, 50))
	require.Equal(t, view, outputLines(h, area), "the same lines stay on the screen")
	require.Equal(t, "Ln 4950/10000", h.Hint(), "the cursor is on its line, which is 50 rows up")
	require.Contains(t, h.Styled(), reverse+"  line 05000")

	h.Key("/")
	h.Type("needle")
	h.Key("enter")
	h.Key("5", "0", "0", "0", "G")
	require.Equal(t, "/needle [1/2]", h.Hint(), "the match at line 60 is before the cursor, and the one at line 9000 is after")
	view = outputLines(h, area)

	outputWrite(h, "stdout", outputNumbered("new", 51, 100))
	require.Equal(t, view, outputLines(h, area))
	require.Equal(t, "/needle [0/1]", h.Hint(), "line 60 was pushed out with its match; line 9000 is still there")
	h.Key("n")
	require.Equal(t, "/needle [1/1]", h.Hint())
	require.Contains(t, outputLines(h, area), "  line 09000 needle")

	// More than the scrollback holds comes at once: every row of the reader is gone with the oldest.
	h.Key("esc")
	h.Key("5", "0", "0", "0", "G")
	outputWrite(h, "stdout", outputNumbered("flood", 1, 12_000))
	require.Equal(t, "Ln 1/10000", h.Hint(), "the view is at the oldest row that is left")
	require.Equal(t, "  flood 02001", outputLines(h, area)[0])
	outputWrite(h, "stdout", outputNumbered("flood", 12_001, 12_001))
	require.Equal(t, "  flood 02002", outputLines(h, area)[0], "and it does not follow")

	// A reader who is at the end follows, through the same drops.
	h.Key("G")
	outputWrite(h, "stdout", outputNumbered("flood", 12_002, 12_100))
	require.Equal(t, "  flood 12100", outputLines(h, area)[area.H-1])
	require.Equal(t, "Ln 10000/10000", h.Hint())
}

// The Output pane at the size of the plan, with some output of both streams.
func TestOutputFrame(t *testing.T) {
	h := newOutputRig(t, tui.Config{}, 120, 40)
	h.focusOutput(t, 120, 40, false)
	outputWrite(h, "stdout", "Counting words in notes.txt\nfile: notes.txt (12 lines)\n")
	outputWrite(h, "stderr", "warning: line 7 is longer than 80 columns\n")
	outputWrite(h, "stdout", "n = 3\n")
	tuitest.RequireGolden(t, h.Frame())
}

// The pane takes output and its size at any size of the terminal, the smallest ones included, where it
// has no rows at all; what it has been given is there when the terminal grows, and so is the line that has
// not ended.
func TestOutputAtTinySizes(t *testing.T) {
	h := newOutputRig(t, tui.Config{}, 30, 8)
	outputWrite(h, "stdout", outputNumbered("line", 1, 30))
	outputWrite(h, "stderr", "Name: ") // A line that has not ended, which stays through all the sizes.
	for _, size := range [][2]int{{29, 7}, {20, 5}, {45, 12}, {30, 8}} {
		h.Resize(size[0], size[1])
		outputWrite(h, "stdout", "more\n")
	}
	h.Resize(120, 40)
	h.focusOutput(t, 120, 40, false)
	area := outputArea(t, false)
	lines := outputShown(h, area)
	require.Equal(t, []string{"  more", "  more", "! Name:"}, lines[len(lines)-3:])
	require.Equal(t, "Ln 34/34", h.Hint())
	outputWrite(h, "stderr", "x\n")
	lines = outputShown(h, area)
	require.Equal(t, []string{"  more", "! Name: x"}, lines[len(lines)-2:])
	require.Equal(t, "Ln 35/35", h.Hint())
}
