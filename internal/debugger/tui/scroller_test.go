package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// scrPane is a pane over a Scroller, as the pane tasks write theirs: it embeds the *Scroller, which
// gives it the methods of Pane and StatusHinter that are not its own.
type scrPane struct {
	*tui.Scroller
	rows []string
}

var (
	_ tui.Pane         = (*scrPane)(nil)
	_ tui.StatusHinter = (*scrPane)(nil)
)

func (p *scrPane) ID() tui.PaneID         { return tui.PaneSource }
func (p *scrPane) Title() string          { return "Rows" }
func (p *scrPane) Update(tea.Msg) tea.Cmd { return nil }

// newScrPane makes the application with a scrPane of the rows in the place of the Source pane, which
// has the focus at the start; the Env that a Scroller needs is the one that the application gives it.
// cfg, if there is one, changes the config of the Scroller.
func newScrPane(t *testing.T, rows []string, cfg func(*tui.ScrollerConfig)) (*tuitest.Harness, *scrPane) {
	t.Helper()
	p := &scrPane{rows: rows}
	panes := tuitest.TitlePanes(tui.PaneSource)
	panes[tui.PaneSource] = func(env *tui.Env) tui.Pane {
		c := tui.ScrollerConfig{
			Env:  env,
			Row:  func(i, w int) string { return p.rows[i] },
			Text: func(i int) string { return p.rows[i] },
		}
		if cfg != nil {
			cfg(&c)
		}
		p.Scroller = tui.NewScroller(c)
		return p
	}
	h := tuitest.New(t, tui.Config{Panes: panes}, 120, 40)
	p.SetRows(len(rows))
	return h, p
}

// scrRows returns n rows, "row 0001 xxxx...", 90 cells wide.
func scrRows(n int) []string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %04d %s", i+1, strings.Repeat("x", 80))
	}
	return rows
}

// scrPlace puts the cursor on a row, and the window at a first row, which has the row in it.
func scrPlace(p *scrPane, cursor, top int) {
	p.ScrollBy(-1 << 20)
	p.ScrollBy(top)
	p.SetCursor(cursor)
}

// scrShape fails the test unless the view is h lines of w cells, or is empty for a window with no area.
func scrShape(t *testing.T, view string, w, h int) {
	t.Helper()
	if w <= 0 || h <= 0 {
		require.Empty(t, view)
		return
	}
	lines := strings.Split(view, "\n")
	require.Len(t, lines, h)
	for _, line := range lines {
		require.Equal(t, w, ansi.StringWidth(line), "%q", line)
	}
}

// scrLines returns the lines of the view as plain text.
func scrLines(p *scrPane) []string { return strings.Split(ansi.Strip(p.View()), "\n") }

// Every navigation action moves the cursor and the window as spec 16.3 says, with and without a count,
// on 5,000 rows in a window of 20: half a page is 10 rows and a page 18. The cursor is always in the
// window.
func TestScrollerNavigation(t *testing.T) {
	_, p := newScrPane(t, scrRows(5000), nil)
	p.SetSize(40, 20)

	tests := []struct {
		name                string
		cursor, top         int // Where the cursor and the window start.
		act                 tui.ActionID
		count               int
		wantCursor, wantTop int
	}{
		{"down", 0, 0, tui.ActNavDown, 0, 1, 0},
		{"down with a count", 0, 0, tui.ActNavDown, 5, 5, 0},
		{"down past the window", 0, 0, tui.ActNavDown, 25, 25, 6},
		{"down far away centers", 0, 0, tui.ActNavDown, 300, 300, 290},
		{"down stops at the last row", 4990, 4980, tui.ActNavDown, 100, 4999, 4980},
		{"up", 100, 90, tui.ActNavUp, 0, 99, 90},
		{"up with a count", 100, 90, tui.ActNavUp, 5, 95, 90},
		{"up past the window", 100, 90, tui.ActNavUp, 15, 85, 85},
		{"up stops at the first row", 3, 0, tui.ActNavUp, 100, 0, 0},
		{"half page down", 0, 0, tui.ActNavHalfDown, 0, 10, 10},
		{"half page down ignores a count", 0, 0, tui.ActNavHalfDown, 7, 10, 10},
		{"half page up", 100, 90, tui.ActNavHalfUp, 0, 90, 80},
		{"half page down at the end", 4999, 4980, tui.ActNavHalfDown, 0, 4999, 4980},
		{"page down", 0, 0, tui.ActNavPageDown, 0, 18, 18},
		{"page up", 100, 90, tui.ActNavPageUp, 0, 82, 72},
		{"page up at the start", 5, 0, tui.ActNavPageUp, 0, 0, 0},
		{"top", 100, 90, tui.ActNavTop, 0, 0, 0},
		{"top with a count is a line", 100, 90, tui.ActNavTop, 3, 2, 0},
		{"bottom", 100, 90, tui.ActNavBottom, 0, 4999, 4980},
		{"bottom with a count is a line", 100, 90, tui.ActNavBottom, 12, 11, 1},
		{"bottom with a count past the end", 100, 90, tui.ActNavBottom, 99999, 4999, 4980},
		{"center", 100, 81, tui.ActNavCenter, 0, 100, 90},
		{"center near the start", 3, 0, tui.ActNavCenter, 0, 3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scrPlace(p, tt.cursor, tt.top)
			lo, _ := p.Visible()
			require.Equal(t, []int{tt.cursor, tt.top}, []int{p.Cursor(), lo}, "the start")

			handled, _ := p.Handle(tui.Action{ID: tt.act, Count: tt.count})
			require.True(t, handled)
			lo, hi := p.Visible()
			require.Equal(t, []int{tt.wantCursor, tt.wantTop}, []int{p.Cursor(), lo})
			require.Equal(t, 20, hi-lo)
			require.True(t, lo <= p.Cursor() && p.Cursor() < hi, "the cursor is in the window")
		})
	}

	// Sideways: by Count cells, 1 without one, and not past the end of the widest row in view (90
	// cells, in a window of 40) nor before the first cell.
	t.Run("sideways", func(t *testing.T) {
		scrPlace(p, 0, 0)
		first := func() string { return scrLines(p)[0] }
		require.True(t, strings.HasPrefix(first(), "row 0001 x"))
		p.Handle(tui.Action{ID: tui.ActNavRight})
		require.True(t, strings.HasPrefix(first(), "ow 0001 xx"))
		p.Handle(tui.Action{ID: tui.ActNavRight, Count: 3})
		require.True(t, strings.HasPrefix(first(), "0001 xxxx"))
		p.Handle(tui.Action{ID: tui.ActNavLeft})
		require.True(t, strings.HasPrefix(first(), " 0001 xxx"))
		p.Handle(tui.Action{ID: tui.ActNavRight, Count: 1000})
		require.Equal(t, strings.Repeat("x", 40), first())
		p.Handle(tui.Action{ID: tui.ActNavLeft, Count: 1000})
		require.True(t, strings.HasPrefix(first(), "row 0001 x"))
		p.SetGutter(4) // The first cells of the row stay where they are.
		p.Handle(tui.Action{ID: tui.ActNavRight, Count: 6})
		require.True(t, strings.HasPrefix(first(), "row xxxx"))
		p.SetGutter(0)
		p.Handle(tui.Action{ID: tui.ActNavLeft, Count: 1000})
	})

	// With NoHScroll the pane has left and right: they are declined, and nothing scrolls.
	t.Run("a pane that keeps left and right", func(t *testing.T) {
		_, tree := newScrPane(t, scrRows(10), func(c *tui.ScrollerConfig) { c.NoHScroll = true })
		tree.SetSize(40, 5)
		for _, id := range []tui.ActionID{tui.ActNavLeft, tui.ActNavRight} {
			handled, _ := tree.Handle(tui.Action{ID: id, Count: 4})
			require.False(t, handled)
		}
		require.True(t, strings.HasPrefix(scrLines(tree)[0], "row 0001 x"))
	})

	// The wheel scrolls the window and leaves the cursor on its row while the row is in the window; when
	// the window leaves it behind it goes to the nearest row that is in the window.
	t.Run("wheel", func(t *testing.T) {
		scrPlace(p, 10, 0)
		p.ScrollBy(3)
		lo, _ := p.Visible()
		require.Equal(t, []int{3, 10}, []int{lo, p.Cursor()})
		p.ScrollBy(10)
		lo, _ = p.Visible()
		require.Equal(t, []int{13, 13}, []int{lo, p.Cursor()}, "the cursor stays in the window")
		p.ScrollBy(-100)
		lo, _ = p.Visible()
		require.Equal(t, []int{0, 13}, []int{lo, p.Cursor()}, "the window stops at the first row")
		scrPlace(p, 119, 100)
		p.ScrollBy(-30)
		lo, _ = p.Visible()
		require.Equal(t, []int{70, 89}, []int{lo, p.Cursor()}, "the cursor goes to the last row of the window")
		p.ScrollBy(1 << 20)
		lo, _ = p.Visible()
		require.Equal(t, []int{4980, 4980}, []int{lo, p.Cursor()}, "the window stops at the last row")
	})
}

// A search finds the first row after the cursor, "n" and "N" go to the next and the previous match and
// wrap around, and with no search "n" is declined and steps over; Esc ends the search, and is declined
// after that.
func TestScrollerSearch(t *testing.T) {
	rows := make([]string, 30)
	for i := range rows {
		rows[i] = fmt.Sprintf("line %02d", i)
	}
	for _, i := range []int{4, 12, 25} {
		rows[i] += " needle"
	}
	h, p := newScrPane(t, rows, nil)
	p.SetSize(40, 10)
	h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	h.Session.SetStack(dap.StackFrame{Id: 1, Name: "main", Line: 1, Source: &dap.Source{Name: "a.b3", Path: "a.b3"}})
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	search := func(pattern string) {
		h.Key("/")
		h.Type(pattern)
		h.Key("enter")
	}
	steps := func() int { return len(h.Session.CallsOf("Next")) }
	stop := func() { // A step runs the program, so that it has to stop again for the next one.
		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
	}

	// With no search, search.next, search.prev and cancel are declined, and "n" is a step over.
	for _, id := range []tui.ActionID{tui.ActSearchNext, tui.ActSearchPrev, tui.ActCancel} {
		handled, _ := p.Handle(tui.Action{ID: id})
		require.False(t, handled, id)
	}
	require.Equal(t, "Ln 1/30", p.StatusHint())
	h.Key("n")
	require.Equal(t, 1, steps())
	stop()

	// The search starts after the cursor, and does not change the case unless the pattern has a capital.
	search("needle")
	require.Equal(t, 4, p.Cursor())
	require.Equal(t, "/needle [1/3]", p.StatusHint())
	require.Contains(t, h.Status(), "/needle [1/3]")
	th := tui.DefaultTheme()
	require.Contains(t, p.View(), th.Match.Apply("needle"), "the matches have the match paint")
	h.Key("n")
	require.Equal(t, 12, p.Cursor())
	h.Key("n")
	require.Equal(t, 25, p.Cursor())
	require.Equal(t, "/needle [3/3]", p.StatusHint())
	h.Key("n")
	require.Equal(t, 4, p.Cursor(), "wraps to the first match")
	require.Contains(t, h.Status(), "search hit the bottom")
	h.Key("N")
	require.Equal(t, 25, p.Cursor(), "wraps to the last match")
	require.Contains(t, h.Status(), "search hit the top")
	h.Key("N")
	require.Equal(t, 12, p.Cursor())
	h.Key("2", "n")
	require.Equal(t, 4, p.Cursor(), "a count is how many matches")
	require.Equal(t, 1, steps(), "while a search is active n is not a step")

	// A move of the cursor is a move: the hint counts the matches at or before it.
	h.Key("G")
	require.Equal(t, "/needle [3/3]", p.StatusHint())
	h.Key("g", "g")
	require.Equal(t, "/needle [0/3]", p.StatusHint())

	// Esc ends it: the position is what the hint says, and Esc and "n" are declined.
	h.Key("esc")
	require.Equal(t, "Ln 1/30", p.StatusHint())
	require.NotContains(t, p.View(), th.Match.Apply("needle"))
	for _, id := range []tui.ActionID{tui.ActSearchNext, tui.ActCancel} {
		handled, _ := p.Handle(tui.Action{ID: id})
		require.False(t, handled, id)
	}
	h.Key("n")
	require.Equal(t, 2, steps(), "with no search n steps over again")
	stop()

	// A pattern with a capital is exact; one that matches nothing says so and keeps the cursor, and
	// "n" does not step over while it is active, since the user is searching.
	search("NEEDLE")
	require.Equal(t, 0, p.Cursor())
	require.Contains(t, h.Status(), "no match: NEEDLE")
	h.Key("n")
	require.Equal(t, 2, steps())
	h.Key("esc")

	// Esc in the prompt puts the cursor, and the search that there was, back; the cursor follows the text.
	search("line 2")
	require.Equal(t, 20, p.Cursor())
	h.Key("/")
	h.Type("needle")
	require.Equal(t, 25, p.Cursor(), "the match is shown as the user types")
	h.Key("esc")
	require.Equal(t, 20, p.Cursor())
	require.Equal(t, "/line 2 [1/10]", p.StatusHint())

	// Rows that are added are searched, and so are rows that replace the others.
	p.rows = append(p.rows, "line 2 more")
	p.Grow(1)
	require.Equal(t, "/line 2 [1/11]", p.StatusHint())
	p.rows = []string{"nothing", "line 2"}
	p.SetRows(2)
	require.Equal(t, "/line 2 [1/1]", p.StatusHint())
}

// The cursor row is in reverse video only while the pane has the focus.
func TestScrollerCursorPaint(t *testing.T) {
	_, p := newScrPane(t, []string{"one", "two"}, nil)
	p.SetSize(10, 2)
	reverse := tui.DefaultTheme().Reverse.Open()
	p.SetFocused(true)
	require.Contains(t, p.View(), reverse)
	p.SetFocused(false)
	require.NotContains(t, p.View(), reverse)
}

// With Follow the end of the rows stays in view while the cursor is on the last row, stops when the
// user moves up or scrolls up, and starts again when the cursor is back on the last row.
func TestScrollerFollow(t *testing.T) {
	_, p := newScrPane(t, scrRows(100), func(c *tui.ScrollerConfig) { c.Follow = true })
	p.SetSize(40, 10)
	grow := func(k int) {
		p.rows = append(p.rows, make([]string, k)...)
		p.Grow(k)
	}
	state := func() []int {
		lo, hi := p.Visible()
		return []int{p.Cursor(), lo, hi}
	}
	require.Equal(t, []int{99, 90, 100}, state(), "it starts at the end")

	grow(5)
	require.Equal(t, []int{104, 95, 105}, state(), "it follows")

	p.Handle(tui.Action{ID: tui.ActNavUp})
	grow(5)
	require.Equal(t, []int{103, 95, 105}, state(), "it stopped when the cursor moved up")

	p.Handle(tui.Action{ID: tui.ActNavBottom})
	grow(1)
	require.Equal(t, []int{110, 101, 111}, state(), "and G starts it again")

	p.ScrollBy(-3) // The wheel up.
	grow(2)
	require.Equal(t, []int{107, 98, 108}, state(), "the wheel up stopped it")

	p.ScrollBy(3)
	grow(1)
	require.Equal(t, []int{107, 101, 111}, state(), "and scrolling down to the middle did not start it")
	p.ScrollBy(10)
	grow(1)
	require.Equal(t, []int{114, 105, 115}, state(), "scrolling down to the end does")

	p.SetRows(20) // The rows are replaced by fewer: the cursor is on the last of them, as it was.
	require.Equal(t, []int{19, 10, 20}, state())
}

// A window of no area, or of one cell, and no rows at all, are allowed: nothing panics, the cursor and
// the window stay in range, and the view is the shape of the window.
func TestScrollerTinyWindows(t *testing.T) {
	ids := []tui.ActionID{
		tui.ActNavDown, tui.ActNavUp, tui.ActNavLeft, tui.ActNavRight, tui.ActNavHalfDown, tui.ActNavHalfUp,
		tui.ActNavPageDown, tui.ActNavPageUp, tui.ActNavTop, tui.ActNavBottom, tui.ActNavCenter,
		tui.ActSearch, tui.ActSearchNext, tui.ActSearchPrev, tui.ActCancel,
	}
	for _, n := range []int{0, 1, 100} {
		_, p := newScrPane(t, scrRows(n), nil)
		for _, size := range [][2]int{{0, 0}, {1, 1}, {0, 5}, {5, 0}, {1, 5}, {5, 1}, {10, 3}} {
			t.Run(fmt.Sprintf("%d rows in %dx%d", n, size[0], size[1]), func(t *testing.T) {
				p.SetSize(size[0], size[1])
				scrShape(t, p.View(), size[0], size[1])
				check := func() {
					t.Helper()
					lo, hi := p.Visible()
					require.LessOrEqual(t, 0, lo)
					require.LessOrEqual(t, lo, hi)
					require.LessOrEqual(t, hi, n)
					require.LessOrEqual(t, hi-lo, max(size[1], 0))
					require.LessOrEqual(t, p.Cursor(), max(n-1, 0))
					if hi > lo {
						require.True(t, lo <= p.Cursor() && p.Cursor() < hi)
					}
					require.NotEmpty(t, p.StatusHint())
					scrShape(t, p.View(), size[0], size[1])
				}
				for _, id := range ids {
					p.Handle(tui.Action{ID: id})
					check()
					p.Handle(tui.Action{ID: id, Count: 3})
					check()
				}
				p.ScrollBy(5)
				p.ScrollBy(-50)
				p.Center(7)
				p.EnsureVisible(70)
				p.SetCursor(1 << 20)
				check()
			})
		}
	}
}

// A row of wide characters is cut to the width of the window: a character that does not fit is left
// out, and when the row is scrolled sideways the cell of the right half of one that is cut is a blank,
// so that the cells after it stay in their columns.
func TestScrollerWideCharacters(t *testing.T) {
	_, p := newScrPane(t, []string{"日本語日本語", "ascii text"}, nil)
	for w := 1; w <= 13; w++ {
		p.SetSize(w, 2)
		scrShape(t, p.View(), w, 2)
	}
	p.SetSize(5, 2)
	require.Equal(t, []string{"日本 ", "ascii"}, scrLines(p))
	p.Handle(tui.Action{ID: tui.ActNavRight})
	require.Equal(t, []string{" 本語", "scii "}, scrLines(p))
	p.Handle(tui.Action{ID: tui.ActNavRight})
	require.Equal(t, []string{"本語 ", "cii t"}, scrLines(p))
	scrShape(t, p.View(), 5, 2)
}
