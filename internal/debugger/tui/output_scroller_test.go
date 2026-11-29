package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// outputRowsPane is a pane over a Scroller whose rows the test keeps, as the Output pane keeps its own:
// it is how the Scroller.DropHead that the Output pane needs is tested alone.
type outputRowsPane struct {
	*tui.Scroller
	rows []string
}

func (p *outputRowsPane) ID() tui.PaneID         { return tui.PaneSource }
func (p *outputRowsPane) Title() string          { return "Rows" }
func (p *outputRowsPane) Update(tea.Msg) tea.Cmd { return nil }

// outputRowsOf makes the application with a pane of n rows in the place of the Source pane, which has the
// focus; the rows are "row 0", "row 1" and so on, and a window of 10 rows is its size.
func outputRowsOf(t *testing.T, n int, follow bool) (*tuitest.Harness, *outputRowsPane) {
	t.Helper()
	p := &outputRowsPane{}
	for i := range n {
		p.rows = append(p.rows, fmt.Sprintf("row %d", i))
	}
	panes := tuitest.TitlePanes(tui.PaneSource)
	panes[tui.PaneSource] = func(env *tui.Env) tui.Pane {
		p.Scroller = tui.NewScroller(tui.ScrollerConfig{
			Env:    env,
			Row:    func(i, w int) string { return p.rows[i] },
			Text:   func(i int) string { return p.rows[i] },
			Follow: follow,
		})
		return p
	}
	h := tuitest.New(t, tui.Config{Panes: panes}, 120, 40)
	p.SetRows(n)
	p.SetSize(40, 10)
	return h, p
}

// drop removes the first k rows, as the pane that owns them does, and tells the Scroller.
func (p *outputRowsPane) drop(k int) {
	p.rows = p.rows[k:]
	p.DropHead(k)
}

// grow adds rows at the end, as the pane that owns them does, and tells the Scroller.
func (p *outputRowsPane) grow(rows ...string) {
	p.rows = append(p.rows, rows...)
	p.Grow(len(rows))
}

// shown returns the text of the rows in the window, and the row that the cursor is on.
func (p *outputRowsPane) shown() (rows []string, cursor string) {
	lo, hi := p.Visible()
	return append([]string(nil), p.rows[lo:hi]...), p.rows[p.Cursor()]
}

// Dropping rows at the head moves the window and the cursor up with their rows, so that the same rows
// stay in view: what the reader looks at does not change.
func TestScrollerDropHeadKeepsTheRowsInView(t *testing.T) {
	_, p := outputRowsOf(t, 100, false)
	p.ScrollBy(45)
	p.SetCursor(50)
	lo, hi := p.Visible()
	require.Equal(t, []int{45, 55, 50}, []int{lo, hi, p.Cursor()})
	rows, cursor := p.shown()

	p.drop(30)
	lo, hi = p.Visible()
	require.Equal(t, []int{15, 25, 20}, []int{lo, hi, p.Cursor()}, "the window and the cursor are 30 rows up")
	gotRows, gotCursor := p.shown()
	require.Equal(t, rows, gotRows, "the same rows")
	require.Equal(t, cursor, gotCursor, "and the cursor is on the same one")
	require.Equal(t, 70, len(p.rows))
	require.Equal(t, "Ln 21/70", p.StatusHint())
}

// A window, or a cursor, that has rows that were dropped is at the first row: the window is as near to what
// it showed as the first row allows, and the cursor is in it.
func TestScrollerDropHeadPastTheWindow(t *testing.T) {
	_, p := outputRowsOf(t, 100, false)
	p.ScrollBy(5)
	p.SetCursor(12)
	lo, _ := p.Visible()
	require.Equal(t, 5, lo)

	p.drop(8) // Three rows of the window and not the cursor's row.
	lo, hi := p.Visible()
	require.Equal(t, []int{0, 10, 4}, []int{lo, hi, p.Cursor()})
	require.Equal(t, "row 12", p.rows[p.Cursor()])

	p.drop(6) // The cursor's row.
	lo, hi = p.Visible()
	require.Equal(t, []int{0, 10, 0}, []int{lo, hi, p.Cursor()})

	p.rows = nil // All the rows, and more than there were.
	p.DropHead(1000)
	lo, hi = p.Visible()
	require.Equal(t, []int{0, 0, 0}, []int{lo, hi, p.Cursor()})
	require.Equal(t, "Ln 0/0", p.StatusHint())
	p.grow("a", "b")
	lo, hi = p.Visible()
	require.Equal(t, []int{0, 2}, []int{lo, hi})
}

// Dropping nothing, or less than nothing, changes nothing.
func TestScrollerDropHeadOfNothing(t *testing.T) {
	_, p := outputRowsOf(t, 20, false)
	p.SetCursor(15)
	before := []int{p.Cursor()}
	lo, hi := p.Visible()
	before = append(before, lo, hi)
	p.DropHead(0)
	p.DropHead(-3)
	lo, hi = p.Visible()
	require.Equal(t, before, []int{p.Cursor(), lo, hi})
	require.Equal(t, "Ln 16/20", p.StatusHint())
}

// With Follow a cursor on the last row stays on it when rows are dropped at the head and added at the end,
// in either order, and one that is not on it does not start to follow.
func TestScrollerDropHeadWithFollow(t *testing.T) {
	_, p := outputRowsOf(t, 100, true)
	require.Equal(t, 99, p.Cursor())
	more := []string{"x", "y", "z"}
	p.grow(more...)
	p.drop(3)
	require.Equal(t, "Ln 100/100", p.StatusHint(), "it follows")
	require.Equal(t, "z", p.rows[p.Cursor()])
	lo, hi := p.Visible()
	require.Equal(t, 100, hi)
	require.Equal(t, 90, lo)

	p.drop(5)
	p.grow("q")
	require.Equal(t, "q", p.rows[p.Cursor()], "dropping first and growing then does the same")

	p.SetCursor(40)
	p.grow(more...)
	p.drop(3)
	require.Equal(t, "Ln 38/96", p.StatusHint())
	rows, _ := p.shown()
	require.NotContains(t, rows, "z", "it does not follow")
}

// The search keeps the matches of the rows that are left, moved up with them, and forgets the others; it
// looks at the new rows only and never again at the rows that it had looked at.
func TestScrollerDropHeadKeepsTheSearch(t *testing.T) {
	h, p := outputRowsOf(t, 100, false)
	for _, i := range []int{20, 60, 80} {
		p.rows[i] += " hit"
	}
	p.SetRows(100)
	h.Key("/")
	h.Type("hit")
	h.Key("enter")
	require.Equal(t, "/hit [1/3]", p.StatusHint(), "from the first row the first match after it is row 20")
	require.Equal(t, "row 20 hit", p.rows[p.Cursor()])

	p.drop(10)
	require.Equal(t, "/hit [1/3]", p.StatusHint())
	require.Equal(t, "row 20 hit", p.rows[p.Cursor()], "the cursor is on its row, and the match is in it")

	h.Key("n")
	require.Equal(t, "row 60 hit", p.rows[p.Cursor()])
	require.Equal(t, "/hit [2/3]", p.StatusHint())

	p.drop(30) // The match at row 20 goes, and the cursor's row too.
	require.Equal(t, "/hit [1/2]", p.StatusHint())
	require.Equal(t, "row 60 hit", p.rows[p.Cursor()])

	p.drop(25) // Row 60 goes too, which has the cursor: it is the first row.
	require.Equal(t, 0, p.Cursor())
	require.Equal(t, "/hit [0/1]", p.StatusHint())
	h.Key("n")
	require.Equal(t, "row 80 hit", p.rows[p.Cursor()])

	// The rows that come are looked at, the ones that were looked at are not: the matches that
	// were found are kept, and are the same after rows were dropped and added.
	p.grow("new", "new hit")
	require.Equal(t, "/hit [1/2]", p.StatusHint())
	p.drop(1)
	require.Equal(t, "/hit [1/2]", p.StatusHint())
	h.Key("n")
	require.Equal(t, "new hit", p.rows[p.Cursor()])

	p.drop(len(p.rows)) // All of them: nothing is left to match.
	require.Equal(t, "/hit [0/0]", p.StatusHint())
	p.grow("hit again")
	require.Equal(t, "/hit [1/1]", p.StatusHint(), "the cursor is on the row, the only one")
}

// Rows that are dropped and added again and again before the search is used again are taken in once, and
// the search says what it would have if each had been taken in as it came: the rows are counted
// from the rows themselves.
func TestScrollerDropHeadManyTimesBeforeTheSearchIsUsed(t *testing.T) {
	h, p := outputRowsOf(t, 100, false)
	for _, i := range []int{20, 60, 80} {
		p.rows[i] += " hit"
	}
	p.SetRows(100)
	h.Key("/")
	h.Type("hit")
	h.Key("enter")
	require.Equal(t, "/hit [1/3]", p.StatusHint())

	// expected is what the search says with the rows that the pane has: how many match, and how many are at
	// or before the cursor.
	expected := func() string {
		hits, before := 0, 0
		for i, row := range p.rows {
			if strings.HasSuffix(row, " hit") {
				hits++
				if i <= p.Cursor() {
					before++
				}
			}
		}
		return fmt.Sprintf("/hit [%d/%d]", before, hits)
	}
	for i, step := range []func(){
		func() { p.drop(7) },
		func() { p.grow("a", "b hit", "c") },
		func() { p.drop(9) },
		func() { p.drop(5) }, // The match at row 20 is gone now.
		func() { p.grow("d hit") },
		func() { p.drop(12) },
		func() { p.grow("e", "f") },
		func() { p.drop(30) }, // The match at row 60 is gone too.
		func() { p.grow("g hit") },
		func() { p.drop(len(p.rows) - 2) }, // All but the last two rows.
	} {
		step()
		if i%3 == 2 || i == 9 { // Read it only now and then.
			require.Equal(t, expected(), p.StatusHint(), "after step %d", i)
		}
	}
	require.Equal(t, []string{"g hit"}, p.rows[len(p.rows)-1:])
	h.Key("N")
	require.Equal(t, "g hit", p.rows[p.Cursor()])
}
