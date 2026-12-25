package viewer

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// listRowsOf returns a row of plain text for each text. One that starts with "-"
// cannot be selected, and the "-" is not part of it.
func listRowsOf(texts ...string) []listRow {
	rows := make([]listRow, len(texts))
	for i, text := range texts {
		rest, fixed := strings.CutPrefix(text, "-")
		rows[i] = listRow{Line: pageTextLine(rest), Selectable: !fixed}
	}
	return rows
}

// listOf returns a list of h rows, wide enough for every test, with the rows of
// listRowsOf.
func listOf(h int, texts ...string) *rowList {
	l := newRowList(newTheme(false))
	l.SetSize(20, h)
	l.SetRows(listRowsOf(texts...))
	return l
}

// listOfWidth returns a list of w by len(texts) cells with the rows of
// listRowsOf.
func listOfWidth(w int, texts ...string) *rowList {
	l := newRowList(newTheme(false))
	l.SetRows(listRowsOf(texts...))
	l.SetSize(w, len(texts))
	return l
}

// listMixed returns the list of h rows that most of the tests move in: a label,
// two rows, a blank row and a label, and three rows.
func listMixed(h int) *rowList {
	return listOf(h, "-ONE", "a", "b", "-", "-TWO", "c", "d", "e")
}

// listViewOf returns the text of the rows that l draws.
func listViewOf(l *rowList) []string {
	rows := l.Draw()
	for i, row := range rows {
		rows[i] = strings.TrimRight(ansi.Strip(row), " ")
	}
	return rows
}

// requireListAt fails when the selection or the rows in view are not the expected
// ones.
func requireListAt(t *testing.T, l *rowList, selected int, view ...string) {
	t.Helper()
	require.Equal(t, selected, l.Selected(), "selected")
	require.Equal(t, view, listViewOf(l), "view")
}

func TestRowListNew(t *testing.T) {
	l := newRowList(newTheme(false))

	require.Equal(t, -1, l.Selected())
	require.Empty(t, l.Draw())
	require.Equal(t, -1, l.RowAt(0))

	l.SetSize(3, 2)
	require.Equal(t, []string{"   ", "   "}, l.Draw())
	require.Equal(t, -1, l.RowAt(0))
}

func TestRowListSetRows(t *testing.T) {
	l := listMixed(4)
	requireListAt(t, l, 1, "ONE", "a", "b", "")

	l.Move(10)
	l.SetRows(listRowsOf("-X", "y", "z", "w", "v", "u"))

	requireListAt(t, l, 1, "X", "y", "z", "w")
}

func TestRowListSetRowsKeepsItsOwn(t *testing.T) {
	rows := listRowsOf("a", "b")
	l := newRowList(newTheme(false))
	l.SetRows(rows)

	rows[1].Selectable = false
	l.Move(1)

	require.Equal(t, 1, l.Selected())
}

func TestRowListFirstRowIsFarDown(t *testing.T) {
	l := listOf(3, "-1", "-2", "-3", "-4", "a", "b")

	requireListAt(t, l, 4, "3", "4", "a")

	l.Move(1)
	requireListAt(t, l, 5, "4", "a", "b")
	l.Move(-1)
	requireListAt(t, l, 4, "3", "4", "a")

	l.SetSize(20, 6)
	requireListAt(t, l, 4, "1", "2", "3", "4", "a", "b")
}

func TestRowListMove(t *testing.T) {
	l := listMixed(3)
	requireListAt(t, l, 1, "ONE", "a", "b")

	l.Move(1)
	requireListAt(t, l, 2, "ONE", "a", "b")
	l.Move(1)
	requireListAt(t, l, 5, "", "TWO", "c")
	l.Move(2)
	requireListAt(t, l, 7, "c", "d", "e")
	l.Move(1)
	requireListAt(t, l, 7, "c", "d", "e")

	l.Move(-1)
	requireListAt(t, l, 6, "c", "d", "e")
	l.Move(-2)
	requireListAt(t, l, 2, "b", "", "TWO")
	l.Move(-1)
	requireListAt(t, l, 1, "ONE", "a", "b")
	l.Move(-1)
	requireListAt(t, l, 1, "ONE", "a", "b")

	l.Move(math.MaxInt)
	requireListAt(t, l, 7, "c", "d", "e")
	l.Move(math.MinInt)
	requireListAt(t, l, 1, "ONE", "a", "b")

	l.Move(3)
	l.Move(0)
	requireListAt(t, l, 6, "TWO", "c", "d")
}

func TestRowListSelect(t *testing.T) {
	l := listMixed(3)

	l.Select(6)
	requireListAt(t, l, 6, "TWO", "c", "d")

	for _, i := range []int{0, 3, 4, -1, 8, 100} {
		l.Select(i)
		requireListAt(t, l, 6, "TWO", "c", "d")
	}

	l.Select(2)
	requireListAt(t, l, 2, "b", "", "TWO")
	l.Select(1)
	requireListAt(t, l, 1, "ONE", "a", "b")
}

func TestRowListPage(t *testing.T) {
	l := listMixed(4)
	requireListAt(t, l, 1, "ONE", "a", "b", "")

	l.Page(1)
	requireListAt(t, l, 5, "b", "", "TWO", "c") // Scrolls the least that shows it.
}

func TestRowListPageSteps(t *testing.T) {
	// The rows that can be selected are 1, 2, 5, 6 and 7.
	tests := []struct {
		name      string
		h         int
		from, dir int
		want      int
	}{
		{"farthest within the height", 4, 1, 1, 5},
		{"farthest within the height, up", 4, 7, -1, 5},
		{"a row at exactly the height", 3, 2, 1, 5},
		{"all are farther", 2, 2, 1, 5},
		{"all are farther, up", 2, 5, -1, 2},
		{"past the last one", 20, 1, 1, 7},
		{"past the first one", 20, 7, -1, 1},
		{"at the last one", 3, 7, 1, 7},
		{"at the first one", 3, 1, -1, 1},
		{"no height", 0, 1, 1, 2},
		{"no height, up", 0, 5, -1, 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := listMixed(tc.h)
			l.Select(tc.from)

			l.Page(tc.dir)

			require.Equal(t, tc.want, l.Selected())
		})
	}
}

func TestRowListPageBackToTheTop(t *testing.T) {
	l := listMixed(3)
	l.Move(10)

	l.Page(-1)
	l.Page(-1)
	l.Page(-1)

	requireListAt(t, l, 1, "ONE", "a", "b")
}

func TestRowListScroll(t *testing.T) {
	l := listMixed(3)

	l.Scroll(4)
	requireListAt(t, l, 1, "TWO", "c", "d")
	l.Scroll(100)
	requireListAt(t, l, 1, "c", "d", "e")

	l.Move(1)
	requireListAt(t, l, 2, "b", "", "TWO")

	l.Scroll(-100)
	requireListAt(t, l, 2, "ONE", "a", "b")
}

func TestRowListMoveComesBack(t *testing.T) {
	l := listMixed(3)

	// The first row that can be selected, with nowhere to go.
	l.Scroll(100)
	l.Move(-1)
	requireListAt(t, l, 1, "ONE", "a", "b")

	// The last one, with nowhere to go.
	l.Move(10)
	l.Scroll(-100)
	l.Move(1)
	requireListAt(t, l, 7, "c", "d", "e")

	l.Scroll(-100)
	l.Page(1)
	requireListAt(t, l, 7, "c", "d", "e")
}

func TestRowListNothingToSelect(t *testing.T) {
	l := listOf(2, "-a", "-b", "-c", "-d", "-e")
	requireListAt(t, l, -1, "a", "b")

	l.Move(1)
	requireListAt(t, l, -1, "b", "c")
	l.Page(1)
	requireListAt(t, l, -1, "d", "e")
	l.Move(5)
	requireListAt(t, l, -1, "d", "e")
	l.Page(-1)
	requireListAt(t, l, -1, "b", "c")
	l.Move(-5)
	requireListAt(t, l, -1, "a", "b")

	l.Select(0)
	l.SetSize(20, 3)
	requireListAt(t, l, -1, "a", "b", "c")
	require.Equal(t, []string{"a  ", "b  "}, listOfWidth(3, "-a", "-b").Draw(), "no row is in reverse video")
}

func TestRowListEmpty(t *testing.T) {
	l := listOf(2, "a")
	l.SetRows(nil)

	l.Move(1)
	l.Move(-1)
	l.Page(1)
	l.Page(-1)
	l.Scroll(3)
	l.Select(0)

	requireListAt(t, l, -1, "", "")
	require.Equal(t, -1, l.RowAt(0))
}

func TestRowListRowAt(t *testing.T) {
	l := listMixed(3)
	l.Scroll(2)

	require.Equal(t, -1, l.RowAt(-1))
	require.Equal(t, 2, l.RowAt(0))
	require.Equal(t, 3, l.RowAt(1), "a row that cannot be selected")
	require.Equal(t, 4, l.RowAt(2))
	require.Equal(t, -1, l.RowAt(3), "under the list")

	short := listOf(4, "a", "b")
	require.Equal(t, 1, short.RowAt(1))
	require.Equal(t, -1, short.RowAt(2), "after the last row")
}

func TestRowListResize(t *testing.T) {
	l := listMixed(8)
	l.Select(6)

	l.SetSize(20, 2)
	requireListAt(t, l, 6, "c", "d")
	l.SetSize(20, 4)
	requireListAt(t, l, 6, "TWO", "c", "d", "e")
	l.SetSize(20, 8)
	requireListAt(t, l, 6, "ONE", "a", "b", "", "TWO", "c", "d", "e")

	// The selection comes back into view.
	l.SetSize(20, 2)
	l.Scroll(-100)
	l.SetSize(20, 3)
	requireListAt(t, l, 6, "TWO", "c", "d")

	// So do the rows above the first one.
	l.Select(1)
	l.SetSize(20, 1)
	requireListAt(t, l, 1, "a")
	l.SetSize(20, 3)
	requireListAt(t, l, 1, "ONE", "a", "b")
}

func TestRowListNoRoom(t *testing.T) {
	for _, h := range []int{0, -3} {
		l := listMixed(h)

		require.Equal(t, 1, l.Selected())
		require.Empty(t, l.Draw())
		require.Equal(t, -1, l.RowAt(0))

		l.Move(3)
		require.Equal(t, 6, l.Selected())
		l.Page(1)
		require.Equal(t, 7, l.Selected())
		l.Scroll(2)
		l.Select(5)
		require.Equal(t, 5, l.Selected())

		l.SetSize(20, 3)
		require.Equal(t, 5, l.Selected())
		require.Contains(t, listViewOf(l), "c")
	}

	for _, w := range []int{0, -3} {
		l := listMixed(2)
		l.SetSize(w, 2)

		require.Equal(t, []string{"", ""}, l.Draw())
		require.Equal(t, 1, l.RowAt(1))
	}
}

func TestRowListDraw(t *testing.T) {
	l := newRowList(newTheme(true))
	l.SetSize(6, 4)
	l.SetRows([]listRow{
		{Line: pageLineOf(drawStyledOf("TWO", render.Bold, nil))},
		{Line: pageTextLine("ab"), Selectable: true},
		{Line: pageTextLine("cdefgh"), Selectable: true},
	})

	require.Equal(t, []string{
		"\x1b[1mTWO\x1b[m   ",
		"\x1b[7mab    \x1b[m",
		"cdefgh",
		"      ",
	}, l.Draw())
}

func TestRowListCut(t *testing.T) {
	tests := []struct {
		name string
		text string
		w    int
		want string
	}{
		{"short", "abc", 5, "abc  "},
		{"exact", "abcde", 5, "abcde"},
		{"long", "abcdef", 5, "abcd…"},
		{"one cell", "abc", 1, "…"},
		{"one cell, one character", "a", 1, "a"},
		{"wide character that does not fit", "abc漢字", 5, "abc… "},
		{"wide character that fits", "ab漢字", 5, "ab漢…"},
		{"wide character in one cell", "漢", 1, "…"},
		{"wide characters of exactly the width", "漢字", 4, "漢字"},
		{"tab", "a\tbcdef", 7, "a    b…"},
		{"cut tab", "a\tb", 4, "a…  "},
		{"combining accent", "e\u0301xyz", 3, "e\u0301x…"},
		{"keycap", "ab1\ufe0f\u20e3x", 4, "ab… "},
		{"blank", "", 3, "   "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := listOfWidth(tc.w, "-"+tc.text).Draw()

			require.Equal(t, []string{tc.want}, got)
			require.Equal(t, tc.w, ansi.StringWidth(got[0]), "drawn %q", got[0])
		})
	}
}

func TestRowListCutLooks(t *testing.T) {
	const (
		reset   = "\x1b[m"
		webOpen = "\x1b]8;;https://bag3l.dev\a"
		webEnd  = "\x1b]8;;\a"
	)
	web := &render.Link{URL: "https://bag3l.dev"}

	tests := []struct {
		name       string
		line       render.Line
		selectable bool
		want       string
	}{
		{
			name: "the style of the last character that is kept",
			line: pageLineOf(pageSpanOf("a", nil), drawStyledOf("bcdef", render.Bold, nil)),
			want: "a\x1b[1mb…" + reset,
		},
		{
			name: "a span that ends at the cut",
			line: pageLineOf(drawStyledOf("ab", render.Bold, nil), pageSpanOf("cdef", nil)),
			want: "\x1b[1mab…" + reset,
		},
		{
			name: "no link",
			line: pageLineOf(pageSpanOf("abcdef", web)),
			want: webOpen + "\x1b[4;4mab" + reset + webEnd + "…",
		},
		{
			name:       "selected",
			line:       pageLineOf(pageSpanOf("abcdef", nil)),
			selectable: true,
			want:       "\x1b[7mab…" + reset,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := newRowList(newTheme(false))
			l.SetSize(3, 1)
			l.SetRows([]listRow{{Line: tc.line, Selectable: tc.selectable}})

			require.Equal(t, []string{tc.want}, l.Draw())
		})
	}
}

// listBoxTextOf returns the box that a theme draws, without its sequences.
func listBoxTextOf(title string, rows []string, w int) []string {
	out := newTheme(true).DrawBox(title, rows, w)
	for i, row := range out {
		out[i] = ansi.Strip(row)
	}
	return out
}

func TestDrawBox(t *testing.T) {
	tests := []struct {
		name  string
		title string
		w     int
		top   string
	}{
		{"wide", "Search", 80, "┌ Search " + strings.Repeat("─", 70) + "┐"},
		{"narrow", "Search", 20, "┌ Search ──────────┐"},
		{"title that just fits", "Search", 10, "┌ Search ┐"},
		{"title that is cut", "Search", 9, "┌ Sear… ┐"},
		{"one cell for the title", "Search", 5, "┌ … ┐"},
		{"no cell for the title", "Search", 4, "┌──┐"},
		{"wide character that does not fit", "漢字字", 8, "┌ 漢…  ┐"},
		{"no title", "", 8, "┌──────┐"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			row := strings.Repeat("x", tc.w-4)

			got := listBoxTextOf(tc.title, []string{row, row}, tc.w)

			side := "│ " + row + " │"
			bottom := "└" + strings.Repeat("─", tc.w-2) + "┘"
			require.Equal(t, []string{tc.top, side, side, bottom}, got)
			for _, r := range got {
				require.Equal(t, tc.w, ansi.StringWidth(r), "row %q", r)
			}
		})
	}
}

func TestDrawBoxLooks(t *testing.T) {
	const (
		dim   = "\x1b[2m"
		bold  = "\x1b[1m"
		reset = "\x1b[m"
	)
	row := "\x1b[7mab\x1b[m"
	side := dim + "│" + reset

	for _, colors := range []bool{true, false} {
		got := newTheme(colors).DrawBox("T", []string{row}, 6)

		require.Equal(t, []string{
			dim + "┌" + reset + " " + bold + "T" + reset + " " + dim + "─┐" + reset,
			side + " " + row + " " + side,
			dim + "└────┘" + reset,
		}, got, "colors %v", colors)
	}
}

func TestDrawBoxWithNoRows(t *testing.T) {
	require.Equal(t, []string{"┌ T ─┐", "└────┘"}, listBoxTextOf("T", nil, 6))
}

func TestDrawBoxTooSmall(t *testing.T) {
	for w := -1; w < 4; w++ {
		require.Empty(t, listBoxTextOf("Search", []string{"", ""}, w), "width %d", w)
	}
}

func TestDrawBoxAroundAList(t *testing.T) {
	l := listOfWidth(16, "-LABEL", "a row that is too long to fit")

	got := listBoxTextOf("Help", l.Draw(), 20)

	require.Equal(t, []string{
		"┌ Help ────────────┐",
		"│ LABEL            │",
		"│ a row that is t… │",
		"└──────────────────┘",
	}, got)
}
