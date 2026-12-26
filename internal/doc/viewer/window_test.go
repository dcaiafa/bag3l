package viewer

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// windowOf returns a window of w by h cells on a page of lines of plain text.
func windowOf(w, h int, texts ...string) *window {
	return newWindow(pageOfTexts(texts...), w, h)
}

// windowPageOfLength returns a page of n lines, each with its number.
func windowPageOfLength(n int) *page {
	texts := make([]string, n)
	for i := range texts {
		texts[i] = "line " + strconv.Itoa(i)
	}
	return pageOfTexts(texts...)
}

// requireWindowAt fails when the cursor or the first line in view is not the
// expected one.
func requireWindowAt(t *testing.T, n *window, cursor cellPos, top int) {
	t.Helper()
	require.Equal(t, cursor, n.Cursor(), "cursor")
	require.Equal(t, top, n.Top(), "top")
}

func TestWindowNew(t *testing.T) {
	p := windowPageOfLength(20)
	n := newWindow(p, 80, 10)

	require.Same(t, p, n.Page())
	require.Zero(t, n.Left())
	requireWindowAt(t, n, cellPos{}, 0)
}

func TestWindowSizeIsAtLeastOne(t *testing.T) {
	n := newWindow(windowPageOfLength(3), 0, -4)
	n.MoveTo(cellPos{Line: 2, Col: 3})
	require.Equal(t, 3, n.Left())
	requireWindowAt(t, n, cellPos{Line: 2, Col: 3}, 2)

	n.SetSize(-1, 0)
	require.Equal(t, 3, n.Left())
	n.Down(-1)
	requireWindowAt(t, n, cellPos{Line: 1, Col: 3}, 1)
}

func TestWindowDownKeepsTheColumn(t *testing.T) {
	n := windowOf(80, 10, "abcdef", "ab", "", "abcdefgh")
	n.MoveTo(cellPos{Line: 0, Col: 4})

	steps := []struct {
		lines int
		want  cellPos
	}{
		{1, cellPos{Line: 1, Col: 1}},
		{1, cellPos{Line: 2, Col: 0}},
		{1, cellPos{Line: 3, Col: 4}},
		{1, cellPos{Line: 3, Col: 4}},
		{0, cellPos{Line: 3, Col: 4}},
		{-2, cellPos{Line: 1, Col: 1}},
		{-9, cellPos{Line: 0, Col: 4}},
		{9, cellPos{Line: 3, Col: 4}},
	}
	for i, step := range steps {
		n.Down(step.lines)
		require.Equal(t, step.want, n.Cursor(), "step %d", i)
	}
}

func TestWindowDownOnAWideCharacter(t *testing.T) {
	n := windowOf(80, 10, "abcd", "a漢b", "abcd")
	n.MoveTo(cellPos{Line: 0, Col: 2})

	n.Down(1)
	require.Equal(t, cellPos{Line: 1, Col: 1}, n.Cursor())
	n.Down(1)
	require.Equal(t, cellPos{Line: 2, Col: 2}, n.Cursor())
}

func TestWindowDownScrolls(t *testing.T) {
	n := newWindow(windowPageOfLength(10), 80, 3)

	n.Down(2)
	requireWindowAt(t, n, cellPos{Line: 2}, 0)
	n.Down(1)
	requireWindowAt(t, n, cellPos{Line: 3}, 1)
	n.Down(20)
	requireWindowAt(t, n, cellPos{Line: 9}, 7)
	n.Down(-2)
	requireWindowAt(t, n, cellPos{Line: 7}, 7)
	n.Down(-1)
	requireWindowAt(t, n, cellPos{Line: 6}, 6)
}

func TestWindowRight(t *testing.T) {
	// The glyphs start at the columns 0, 1, 3 and 7.
	n := windowOf(80, 10, "a漢\tb")

	steps := []struct {
		cells, want int
	}{
		{1, 1},
		{1, 3},
		{1, 7},
		{1, 7},
		{-1, 3},
		{-1, 1},
		{-1, 0},
		{-1, 0},
		{2, 3},
		{0, 3},
		{10, 7},
		{-10, 0},
	}
	for i, step := range steps {
		n.Right(step.cells)
		require.Equal(t, cellPos{Col: step.want}, n.Cursor(), "step %d", i)
	}
}

func TestWindowRightStaysInItsLine(t *testing.T) {
	n := windowOf(80, 10, "ab", "", "cd")
	n.Down(1)
	n.Right(1)
	require.Equal(t, cellPos{Line: 1}, n.Cursor())
	n.Right(-1)
	require.Equal(t, cellPos{Line: 1}, n.Cursor())
}

func TestWindowLineStartAndEnd(t *testing.T) {
	n := windowOf(80, 10, "    ab漢", "a", "", "abcdefghij")

	n.LineEnd()
	require.Equal(t, cellPos{Line: 0, Col: 6}, n.Cursor())
	n.Down(1)
	require.Equal(t, cellPos{Line: 1, Col: 0}, n.Cursor())
	n.Down(1)
	require.Equal(t, cellPos{Line: 2, Col: 0}, n.Cursor())
	n.Down(1)
	require.Equal(t, cellPos{Line: 3, Col: 9}, n.Cursor())

	n.LineStart()
	require.Equal(t, cellPos{Line: 3, Col: 0}, n.Cursor())
	n.Down(-3)
	require.Equal(t, cellPos{Line: 0, Col: 0}, n.Cursor())
}

func TestWindowWantedColumn(t *testing.T) {
	// Each call follows a LineEnd on the line 1, and is followed by moves to the
	// last line, which is longer than the others.
	tests := []struct {
		name string
		call func(n *window)
		want int // The column on the last line.
	}{
		{"MoveTo", func(n *window) { n.MoveTo(cellPos{Line: 1, Col: 2}) }, 2},
		{"JumpTo", func(n *window) { n.JumpTo(cellPos{Line: 1, Col: 2}) }, 2},
		{"ShowAtTop", func(n *window) { n.ShowAtTop(1) }, 0},
		{"Restore", func(n *window) { n.Restore(cellPos{Line: 1, Col: 2}, 0) }, 2},
		{"Right", func(n *window) { n.Right(-1) }, 2},
		{"Right that the end stops", func(n *window) { n.Right(1) }, 3},
		{"LineStart", func(n *window) { n.LineStart() }, 0},
		{"ToTop", func(n *window) { n.ToTop() }, 0},
		{"ToBottom", func(n *window) { n.ToBottom() }, 0},
		{"Right(0)", func(n *window) { n.Right(0) }, 9},
		{"Down(0)", func(n *window) { n.Down(0) }, 9},
		{"Down", func(n *window) { n.Down(-1) }, 9},
		{"SetSize", func(n *window) { n.SetSize(40, 3) }, 9},
		{"Center", func(n *window) { n.Center() }, 9},
		{"HalfPage", func(n *window) { n.HalfPage(-1) }, 9},
		{"FullPage", func(n *window) { n.FullPage(-1) }, 9},
		{"Scroll", func(n *window) { n.Scroll(2) }, 9},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := windowOf(80, 2, "abcd", "abcd", "ab", "abcdefghij")
			n.Down(1)
			n.LineEnd()
			tc.call(n)
			n.Down(10)
			require.Equal(t, cellPos{Line: 3, Col: tc.want}, n.Cursor())
		})
	}
}

func TestWindowMoveTo(t *testing.T) {
	n := newWindow(windowPageOfLength(30), 80, 10)

	n.MoveTo(cellPos{Line: 9, Col: 2})
	requireWindowAt(t, n, cellPos{Line: 9, Col: 2}, 0)
	n.MoveTo(cellPos{Line: 20, Col: 2})
	requireWindowAt(t, n, cellPos{Line: 20, Col: 2}, 11)
	n.MoveTo(cellPos{Line: 5})
	requireWindowAt(t, n, cellPos{Line: 5}, 5)
	n.MoveTo(cellPos{Line: 99, Col: 99})
	requireWindowAt(t, n, cellPos{Line: 29, Col: 6}, 20)
	n.MoveTo(cellPos{Line: -3, Col: -3})
	requireWindowAt(t, n, cellPos{}, 0)
}

func TestWindowJumpTo(t *testing.T) {
	tests := []struct {
		name string
		line int
		top  int
	}{
		{"in view", 29, 20},
		{"first in view", 20, 20},
		{"just above", 19, 14},
		{"just below", 30, 25},
		{"far below", 60, 55},
		{"near the start", 2, 0},
		{"near the end", 98, 90},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := newWindow(windowPageOfLength(100), 80, 10)
			n.ShowAtTop(20)

			n.JumpTo(cellPos{Line: tc.line, Col: 1})
			requireWindowAt(t, n, cellPos{Line: tc.line, Col: 1}, tc.top)
		})
	}
}

func TestWindowShowAtTop(t *testing.T) {
	n := newWindow(windowPageOfLength(30), 80, 10)
	n.MoveTo(cellPos{Line: 3, Col: 4})

	n.ShowAtTop(12)
	requireWindowAt(t, n, cellPos{Line: 12}, 12)
	n.ShowAtTop(25)
	requireWindowAt(t, n, cellPos{Line: 25}, 20)
	n.ShowAtTop(99)
	requireWindowAt(t, n, cellPos{Line: 29}, 20)
	n.ShowAtTop(-1)
	requireWindowAt(t, n, cellPos{}, 0)
}

func TestWindowRestore(t *testing.T) {
	tests := []struct {
		name      string
		line, top int
		want      int // The first line in view.
	}{
		{"as given", 15, 10, 10},
		{"cursor below", 25, 10, 16},
		{"cursor above", 5, 10, 5},
		{"top after the end", 25, 99, 20},
		{"top before the start", 5, -7, 0},
		{"both", 5, 99, 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := newWindow(windowPageOfLength(30), 80, 10)

			n.Restore(cellPos{Line: tc.line, Col: 1}, tc.top)
			requireWindowAt(t, n, cellPos{Line: tc.line, Col: 1}, tc.want)
		})
	}

	t.Run("the wanted column", func(t *testing.T) {
		n := windowOf(80, 10, "abcdef", "ab", "abcdefgh")
		n.LineEnd()
		n.Restore(n.Cursor(), 0)
		n.Down(2)
		require.Equal(t, cellPos{Line: 2, Col: 7}, n.Cursor(), "the cursor has not moved")

		n.Restore(cellPos{Line: 0, Col: 5}, 0)
		n.Down(2)
		require.Equal(t, cellPos{Line: 2, Col: 5}, n.Cursor(), "the cursor has moved")
	})
}

func TestWindowHalfPage(t *testing.T) {
	n := newWindow(windowPageOfLength(20), 80, 8)
	n.MoveTo(cellPos{Line: 2})

	steps := []struct {
		dir, line, top int
	}{
		{1, 6, 4},
		{1, 10, 8},
		{1, 14, 12},
		{1, 18, 12},
		{1, 19, 12},
		{-1, 15, 8},
		{-1, 11, 4},
		{-1, 7, 0},
		{-1, 3, 0},
		{-1, 0, 0},
	}
	for i, step := range steps {
		n.HalfPage(step.dir)
		require.Equal(t, cellPos{Line: step.line}, n.Cursor(), "cursor at step %d", i)
		require.Equal(t, step.top, n.Top(), "top at step %d", i)
	}
}

func TestWindowHalfPageOfOneLine(t *testing.T) {
	n := newWindow(windowPageOfLength(5), 80, 1)
	n.HalfPage(1)
	requireWindowAt(t, n, cellPos{Line: 1}, 1)
}

func TestWindowFullPage(t *testing.T) {
	n := newWindow(windowPageOfLength(25), 80, 10)
	n.MoveTo(cellPos{Line: 3})

	steps := []struct {
		dir, line, top int
	}{
		{1, 13, 10},
		{1, 23, 15},
		{1, 24, 15},
		{-1, 14, 5},
		{-1, 4, 0},
		{-1, 0, 0},
	}
	for i, step := range steps {
		n.FullPage(step.dir)
		require.Equal(t, cellPos{Line: step.line}, n.Cursor(), "cursor at step %d", i)
		require.Equal(t, step.top, n.Top(), "top at step %d", i)
	}
}

func TestWindowToTopAndBottom(t *testing.T) {
	n := newWindow(windowPageOfLength(25), 80, 10)
	n.MoveTo(cellPos{Line: 3, Col: 3})

	n.ToBottom()
	requireWindowAt(t, n, cellPos{Line: 24}, 15)
	n.MoveTo(cellPos{Line: 20, Col: 3})
	n.ToTop()
	requireWindowAt(t, n, cellPos{}, 0)
}

func TestWindowCenter(t *testing.T) {
	n := newWindow(windowPageOfLength(30), 80, 9)

	n.MoveTo(cellPos{Line: 15, Col: 2})
	n.Center()
	requireWindowAt(t, n, cellPos{Line: 15, Col: 2}, 11)

	n.MoveTo(cellPos{Line: 1})
	n.Center()
	requireWindowAt(t, n, cellPos{Line: 1}, 0)

	n.MoveTo(cellPos{Line: 28})
	n.Center()
	requireWindowAt(t, n, cellPos{Line: 28}, 21)
}

func TestWindowScroll(t *testing.T) {
	texts := make([]string, 20)
	for i := range texts {
		texts[i] = "abcdefgh"
	}
	texts[8] = "ab"
	n := windowOf(80, 5, texts...)
	n.MoveTo(cellPos{Line: 3, Col: 5})

	n.Scroll(3)
	requireWindowAt(t, n, cellPos{Line: 3, Col: 5}, 3)
	n.Scroll(5)
	requireWindowAt(t, n, cellPos{Line: 8, Col: 1}, 8)
	n.Scroll(1)
	requireWindowAt(t, n, cellPos{Line: 9, Col: 5}, 9)
	n.Scroll(99)
	requireWindowAt(t, n, cellPos{Line: 15, Col: 5}, 15)
	n.Scroll(-3)
	requireWindowAt(t, n, cellPos{Line: 15, Col: 5}, 12)
	n.Scroll(-9)
	requireWindowAt(t, n, cellPos{Line: 7, Col: 5}, 3)
	n.Scroll(-99)
	requireWindowAt(t, n, cellPos{Line: 4, Col: 5}, 0)
}

func TestWindowSetSize(t *testing.T) {
	n := newWindow(windowPageOfLength(30), 80, 10)
	n.Restore(cellPos{Line: 18, Col: 2}, 10)

	n.SetSize(80, 15)
	requireWindowAt(t, n, cellPos{Line: 18, Col: 2}, 10)

	n.SetSize(80, 5)
	requireWindowAt(t, n, cellPos{Line: 18, Col: 2}, 14)

	n.SetSize(80, 25)
	requireWindowAt(t, n, cellPos{Line: 18, Col: 2}, 5)

	n.SetSize(80, 40)
	requireWindowAt(t, n, cellPos{Line: 18, Col: 2}, 0)
}

func TestWindowLeft(t *testing.T) {
	tests := []struct {
		name string
		text string
		col  int
		want int
	}{
		{"start", "abcdefghij", 0, 0},
		{"last column in view", "abcdefghij", 4, 0},
		{"one past", "abcdefghij", 5, 1},
		{"end", "abcdefghij", 9, 5},
		{"wide character across the edge", "abcd漢e", 4, 1},
		{"tab across the edge", "abc\te", 3, 2},
		{"wide character at the end", "abcdefgh漢", 8, 5},
		{"empty line", "", 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := windowOf(5, 10, tc.text)

			n.MoveTo(cellPos{Col: tc.col})
			require.Equal(t, tc.want, n.Left())
		})
	}
}

func TestWindowLeftFollowsTheCursor(t *testing.T) {
	n := windowOf(5, 10, "abcdefghij", "ab")
	n.LineEnd()
	require.Equal(t, 5, n.Left())

	n.SetSize(8, 10)
	require.Equal(t, 2, n.Left())

	n.Down(1)
	require.Zero(t, n.Left())
}

func TestWindowPlace(t *testing.T) {
	tests := []struct {
		name        string
		length, top int
		want        string
	}{
		{"shorter than the window", 3, 0, "All"},
		{"as long as the window", 10, 0, "All"},
		{"start", 11, 0, "Top"},
		{"end", 11, 1, "Bot"},
		{"a third", 40, 10, "33%"},
		{"almost the end", 40, 29, "96%"},
		{"almost the start", 1010, 1, "0%"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n := newWindow(windowPageOfLength(tc.length), 80, 10)

			n.ShowAtTop(tc.top)
			require.Equal(t, tc.top, n.Top())
			require.Equal(t, tc.want, n.Place())
		})
	}
}

func TestWindowOnAPageOfNoLines(t *testing.T) {
	n := newWindow(newPage("", 80, nil), 80, 10)

	n.MoveTo(cellPos{Line: 3, Col: 3})
	n.JumpTo(cellPos{Line: -3})
	n.ShowAtTop(4)
	n.Restore(cellPos{Line: 1, Col: 1}, 5)
	n.Down(1)
	n.Down(-1)
	n.Right(2)
	n.Right(-2)
	n.LineStart()
	n.LineEnd()
	n.HalfPage(1)
	n.FullPage(-1)
	n.ToTop()
	n.ToBottom()
	n.Center()
	n.Scroll(3)
	n.SetSize(1, 1)

	requireWindowAt(t, n, cellPos{}, 0)
	require.Zero(t, n.Left())
	require.Equal(t, "All", n.Place())
}

func TestWindowRandomCalls(t *testing.T) {
	texts := []string{
		"", "a", "    indented text", "a漢\tb漢漢", "e\u0301 and more", "\t\t",
		strings.Repeat("long line ", 12),
	}
	random := rand.New(rand.NewPCG(1, 2))
	// around returns a number from -limit to limit.
	around := func(limit int) int { return random.IntN(2*limit+1) - limit }

	for _, length := range []int{0, 1, 5, 100} {
		lines := make([]string, length)
		for i := range lines {
			lines[i] = texts[random.IntN(len(texts))]
		}
		p := pageOfTexts(lines...)
		height := 4
		n := newWindow(p, 20, height)
		anyPos := func() cellPos { return cellPos{Line: around(length + 3), Col: around(130)} }

		calls := []func() string{
			func() string {
				w, h := random.IntN(100), random.IntN(length+5)
				n.SetSize(w, h)
				height = max(h, 1)
				return fmt.Sprintf("SetSize(%d, %d)", w, h)
			},
			func() string {
				pos := anyPos()
				n.MoveTo(pos)
				return fmt.Sprintf("MoveTo(%v)", pos)
			},
			func() string {
				pos := anyPos()
				n.JumpTo(pos)
				return fmt.Sprintf("JumpTo(%v)", pos)
			},
			func() string {
				line := around(length + 3)
				n.ShowAtTop(line)
				return fmt.Sprintf("ShowAtTop(%d)", line)
			},
			func() string {
				pos, top := anyPos(), around(length+3)
				n.Restore(pos, top)
				return fmt.Sprintf("Restore(%v, %d)", pos, top)
			},
			func() string {
				lines := around(7)
				n.Down(lines)
				return fmt.Sprintf("Down(%d)", lines)
			},
			func() string {
				cells := around(7)
				n.Right(cells)
				return fmt.Sprintf("Right(%d)", cells)
			},
			func() string {
				n.LineStart()
				return "LineStart()"
			},
			func() string {
				n.LineEnd()
				return "LineEnd()"
			},
			func() string {
				dir := 2*random.IntN(2) - 1
				n.HalfPage(dir)
				return fmt.Sprintf("HalfPage(%d)", dir)
			},
			func() string {
				dir := 2*random.IntN(2) - 1
				n.FullPage(dir)
				return fmt.Sprintf("FullPage(%d)", dir)
			},
			func() string {
				n.ToTop()
				return "ToTop()"
			},
			func() string {
				n.ToBottom()
				return "ToBottom()"
			},
			func() string {
				n.Center()
				return "Center()"
			},
			func() string {
				lines := around(7)
				n.Scroll(lines)
				return fmt.Sprintf("Scroll(%d)", lines)
			},
		}

		for i := range 2000 {
			call := calls[random.IntN(len(calls))]()
			msg := fmt.Sprintf("call %d, %s, on a page of %d lines", i, call, length)

			cursor, top := n.Cursor(), n.Top()
			require.Equal(t, p.Snap(cursor), cursor, "cursor not on a glyph: %s", msg)
			require.GreaterOrEqual(t, cursor.Line, top, "cursor above the window: %s", msg)
			require.Less(t, cursor.Line, top+height, "cursor below the window: %s", msg)
			require.GreaterOrEqual(t, top, 0, "top before the page: %s", msg)
			require.LessOrEqual(t, top, max(0, length-height), "top after the end: %s", msg)
			require.GreaterOrEqual(t, n.Left(), 0, "left before the line: %s", msg)
			require.NotEmpty(t, n.Place(), msg)
		}
	}
}
