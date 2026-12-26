package viewer

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// searchSGR matches the sequence that sets the attributes of the cells after it.
var searchSGR = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// The rows of the list for "replace" in a room of 80 columns: the thing that is
// named so, and the one that has the word in its text only.
const (
	searchRowReplace = "func     str.replace  Returns s with the occurrences of old replaced by rep."
	searchRowGuide   = "topic    guide        Working with text"
)

// searchOf returns a harness of the home page with the search open on it, on a
// screen of w by h, and term typed in it.
func searchOf(t *testing.T, w, h int, term string) *harness {
	t.Helper()
	hn := viewerOf(t, "", w, h)
	hn.Press("s")
	hn.Type(term)
	return hn
}

// searchInside returns what the rows inside the frame of the overlay show,
// without the spaces at their ends.
func searchInside(h *harness) []string {
	h.TB.Helper()
	window := viewerWindow(h)
	require.True(h.TB, strings.HasPrefix(window[0], "┌ Search ─"), "the search is not open:\n%s", h.Frame())
	var out []string
	for _, row := range window[1:] {
		if strings.HasPrefix(row, "└") {
			return out
		}
		row = strings.TrimSuffix(strings.TrimPrefix(row, "│ "), " │")
		out = append(out, strings.TrimRight(row, " "))
	}
	h.TB.Fatalf("the frame of the search has no end:\n%s", h.Frame())
	return nil
}

// searchRows returns the rows of the list that are not after its last one.
func searchRows(h *harness) []string {
	h.TB.Helper()
	rows := searchInside(h)[2:]
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

// searchTerm returns the line of the term: the prompt with the term, and the
// number of things found.
func searchTerm(h *harness) (term, count string) {
	h.TB.Helper()
	line := searchInside(h)[0]
	require.True(h.TB, strings.HasPrefix(line, ">"), "%q", line)
	// The number has the last six cells inside the frame.
	inner := min(h.width, 80) - 4
	padded := viewerPad(line, inner)
	return strings.TrimRight(padded[2:len(padded)-6], " "), strings.TrimSpace(padded[len(padded)-6:])
}

// searchReversed returns the text of the row y of the screen that is in reverse
// video.
func searchReversed(h *harness, y int) string {
	h.TB.Helper()
	row := strings.Split(h.Raw(), "\n")[y]
	var out strings.Builder
	reversed := false
	at := 0
	for _, m := range searchSGR.FindAllStringSubmatchIndex(row, -1) {
		if reversed {
			out.WriteString(ansi.Strip(row[at:m[0]]))
		}
		at = m[1]
		params := strings.Split(row[m[2]:m[3]], ";")
		reversed = slices.Contains(params, "7")
	}
	return out.String()
}

// searchFresh returns the part of the term that is drawn as selected.
func searchFresh(h *harness) string {
	h.TB.Helper()
	return searchReversed(h, 2)
}

// searchSelected returns the key of the selected thing, and "" when no row of
// the list is drawn as selected.
func searchSelected(h *harness) string {
	h.TB.Helper()
	var keys []string
	// The list starts under the header, the frame, the term and the blank row.
	for y := 4; y < h.height-1; y++ {
		fields := strings.Fields(searchReversed(h, y))
		if len(fields) > 1 {
			keys = append(keys, fields[1])
		}
	}
	require.LessOrEqual(h.TB, len(keys), 1, "more than one row is selected:\n%s", h.Frame())
	return strings.Join(keys, "")
}

// searchRequireClosed requires that the overlay is not on the screen.
func searchRequireClosed(h *harness) {
	h.TB.Helper()
	require.NotContains(h.TB, h.Frame(), "┌ Search")
	require.NotContains(h.TB, h.Status(), "Esc close")
}

func TestSearchOpensEmpty(t *testing.T) {
	h := searchOf(t, 80, 24, "")

	inside := searchInside(h)
	require.Len(t, inside, 20, "the layer is as high as its room")
	require.Equal(t, []string{">", "", searchHint}, inside[:3])
	require.Equal(t, "", strings.Join(inside[3:], ""))
	require.True(t, strings.HasPrefix(h.Status(), "↑↓ select   Enter open   Esc close"), "%q", h.Status())
	require.Empty(t, searchFresh(h), "an empty term is not fresh")
	require.Empty(t, searchSelected(h))
	x, y, ok := h.Cursor()
	require.True(t, ok)
	require.Equal(t, []int{4, 2}, []int{x, y})

	// There is nothing to open.
	h.Press("enter", "down", "pgdown")
	require.Equal(t, searchHint, searchRows(h)[0])
}

func TestSearchFindsWhileTyping(t *testing.T) {
	h := searchOf(t, 80, 24, "replace")

	term, count := searchTerm(h)
	require.Equal(t, "replace", term)
	require.Equal(t, "2", count)
	require.Equal(t, "│ > replace"+strings.Repeat(" ", 66)+"2 │", viewerWindow(h)[1],
		"the number ends at the right edge of the inside")
	require.Equal(t, []string{searchRowReplace, "", "MENTIONED IN", searchRowGuide}, searchRows(h))
	require.Equal(t, "str.replace", searchSelected(h))
	require.Empty(t, searchFresh(h), "a term that was typed is not fresh")
	x, _, ok := h.Cursor()
	require.True(t, ok)
	require.Equal(t, 4+len("replace"), x)

	h.Press("enter")
	searchRequireClosed(h)
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
	require.NotContains(t, h.Status(), "/replace", "a thing that was found by its name")
}

func TestSearchMovesTheSelection(t *testing.T) {
	h := searchOf(t, 80, 24, "replace")

	for _, keys := range [][2]string{{"down", "up"}, {"ctrl+n", "ctrl+p"}, {"pgdown", "pgup"}} {
		h.Press(keys[0])
		require.Equal(t, "guide", searchSelected(h), "%s skips the blank row and the label", keys[0])
		h.Press(keys[0])
		require.Equal(t, "guide", searchSelected(h), "%s stops at the last", keys[0])
		h.Press(keys[1])
		require.Equal(t, "str.replace", searchSelected(h), keys[1])
		h.Press(keys[1])
		require.Equal(t, "str.replace", searchSelected(h), "%s stops at the first", keys[1])
	}

	h.Press("down")
	h.Type("xyz")
	require.Empty(t, searchSelected(h), "nothing is near replacexyz")
	h.Press("backspace", "backspace", "backspace")
	require.Equal(t, "str.replace", searchSelected(h), "a change of the term selects the first thing")

	// What moves the cursor of the term and leaves the term does not search again.
	h.Press("down", "left", "right", "home", "end", "delete", "tab")
	require.Equal(t, "guide", searchSelected(h))
}

func TestSearchIsRemembered(t *testing.T) {
	t.Run("the next result is opened", func(t *testing.T) {
		h := searchOf(t, 80, 24, "replace")
		h.Press("enter")
		h.Press("s")
		term, count := searchTerm(h)
		require.Equal(t, "replace", term)
		require.Equal(t, "2", count)
		require.Equal(t, "replace", searchFresh(h))
		require.Equal(t, "str.replace", searchSelected(h))

		h.Press("down")
		require.Equal(t, "replace", searchFresh(h), "moving the selection leaves the term fresh")
		h.Press("enter")
		require.Equal(t, "Docs › guide", viewerPath(h))

		h.Press("s")
		require.Equal(t, "guide", searchSelected(h))
	})

	closers := map[string]func(h *harness){
		"esc":             func(h *harness) { h.Press("esc") },
		"ctrl+c":          func(h *harness) { h.Press("ctrl+c") },
		"a click outside": func(h *harness) { h.Click(0, 0) },
	}
	for name, closeSearch := range closers {
		t.Run("after "+name, func(t *testing.T) {
			h := searchOf(t, 80, 24, "replace")
			h.Press("down")
			closeSearch(h)
			searchRequireClosed(h)
			require.False(t, h.Quit())

			h.Press("s")
			require.Equal(t, "replace", searchFresh(h))
			require.Equal(t, "guide", searchSelected(h))
		})
	}

	t.Run("a term with nothing to select", func(t *testing.T) {
		h := searchOf(t, 80, 24, "uper")
		h.Press("esc", "s")
		require.Equal(t, "uper", searchFresh(h))
		require.Equal(t, []string{`no documentation matches "uper"`}, searchRows(h))
	})
}

func TestSearchFreshTerm(t *testing.T) {
	cases := []struct {
		name string
		use  func(h *harness)
		want string
	}{
		{name: "a character replaces it", use: func(h *harness) { h.Type("str") }, want: "str"},
		{name: "a space replaces it", use: func(h *harness) { h.Type(" x") }, want: " x"},
		{name: "a paste replaces it", use: func(h *harness) { h.Paste("str") }, want: "str"},
		{name: "left", use: func(h *harness) { h.Press("left"); h.Type("x") }, want: "replacxe"},
		{name: "right", use: func(h *harness) { h.Press("right"); h.Type("x") }, want: "replacex"},
		{name: "backspace", use: func(h *harness) { h.Press("backspace") }, want: "replac"},
		{name: "home", use: func(h *harness) { h.Press("home"); h.Type("x") }, want: "xreplace"},
		{name: "ctrl+a", use: func(h *harness) { h.Press("ctrl+a"); h.Type("x") }, want: "xreplace"},
		{name: "ctrl+u", use: func(h *harness) { h.Press("ctrl+u") }, want: ""},
		{name: "delete", use: func(h *harness) { h.Press("delete"); h.Type("x") }, want: "replacex"},
		{name: "a paste after it was edited", use: func(h *harness) { h.Press("end"); h.Paste("d") }, want: "replaced"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := searchOf(t, 80, 24, "replace")
			h.Press("esc", "s")
			require.Equal(t, "replace", searchFresh(h))

			c.use(h)
			term, _ := searchTerm(h)
			require.Equal(t, strings.TrimRight(c.want, " "), term)
			require.Empty(t, searchFresh(h))
		})
	}

	t.Run("the results are those of the new term", func(t *testing.T) {
		h := searchOf(t, 80, 24, "replace")
		h.Press("down", "esc", "s")
		h.Type("z")
		h.Type("ebra")
		require.Equal(t, []string{"MENTIONED IN", "topic    guide  Working with text"}, searchRows(h))
	})
}

func TestSearchNothingFound(t *testing.T) {
	h := searchOf(t, 80, 24, "uper")

	_, count := searchTerm(h)
	require.Equal(t, "0", count)
	require.Equal(t, []string{`no documentation matches "uper"`}, searchRows(h))
	require.Empty(t, searchSelected(h))

	h.Press("enter")
	require.Equal(t, []string{`no documentation matches "uper"`}, searchRows(h), "it stays open")
}

func TestSearchSuggests(t *testing.T) {
	h := searchOf(t, 80, 24, "repalce")

	_, count := searchTerm(h)
	require.Equal(t, "0", count)
	require.Equal(t, []string{
		`no documentation matches "repalce"`, "", "DID YOU MEAN", searchRowReplace,
	}, searchRows(h))
	require.Contains(t, h.Raw(), "\x1b[1mDID YOU MEAN")
	require.Equal(t, "str.replace", searchSelected(h))

	h.Press("enter")
	searchRequireClosed(h)
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
	require.NotContains(t, h.Status(), "/repalce")
}

func TestSearchBlankTerm(t *testing.T) {
	h := searchOf(t, 80, 24, "   ")

	term, count := searchTerm(h)
	require.Empty(t, term)
	require.Empty(t, count)
	require.Equal(t, []string{searchHint}, searchRows(h))

	h.Resize(40, 24)
	require.Equal(t, []string{"Type a name, a keyword of the", "language, or words of the text."}, searchRows(h))
	require.Empty(t, searchSelected(h))
}

func TestSearchOpensWhatIsInTheTextOnly(t *testing.T) {
	h := searchOf(t, 80, 24, "zebra")
	h.Press("enter")

	searchRequireClosed(h)
	require.Equal(t, "Docs › guide", viewerPath(h))
	require.Equal(t, "zebra,", viewerWordAtCursor(h))
	require.True(t, strings.HasPrefix(h.Status(), "/zebra  1 of 1"), "%q", h.Status())

	// The search outlives a thing that was found in another way.
	h.Press("s")
	h.Type("replace")
	h.Press("enter")
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
	require.True(t, strings.HasPrefix(h.Status(), "/zebra  no match"), "%q", h.Status())
}

func TestSearchOpensTheOpenPage(t *testing.T) {
	t.Run("found in its text only", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 12)
		h.Press("j", "j", "l")
		before := viewerShotOf(h)

		h.Press("s")
		h.Type("zebra")
		h.Press("enter")
		require.Equal(t, "Docs › guide", viewerPath(h))
		require.Equal(t, "zebra,", viewerWordAtCursor(h))
		found := viewerShotOf(h)

		h.Press("backspace")
		after := viewerShotOf(h)
		require.Equal(t, []int{before.X, before.Y}, []int{after.X, after.Y})
		require.Equal(t, strings.Split(before.Frame, "\n")[1:11], viewerWindow(h))

		h.Press("L")
		require.Equal(t, []int{found.X, found.Y}, []int{viewerShotOf(h).X, viewerShotOf(h).Y})
		require.Equal(t, "zebra,", viewerWordAtCursor(h))
	})

	t.Run("found by its name", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 12)
		h.Press("j", "j", "s")
		h.Type("guide")
		h.Press("enter")
		require.Equal(t, "Docs › guide", viewerPath(h))
		h.Press("backspace")
		require.True(t, strings.HasPrefix(h.Status(), "nothing to go back to"), "%q", h.Status())
	})
}

func TestSearchEscLeavesThePage(t *testing.T) {
	for _, key := range []string{"esc", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			h := viewerOf(t, "str.replace", 80, 24)
			h.Press("j", "j", "l")
			before := viewerShotOf(h)

			h.Press("s")
			h.Type("zebra")
			h.Press("down", key)
			require.Equal(t, before, viewerShotOf(h))
			require.False(t, h.Quit())
		})
	}
}

func TestSearchAndBack(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("j", "j", "j", "l")
	before := viewerShotOf(h)

	h.Press("s")
	h.Type("decode")
	h.Press("enter")
	require.Equal(t, "Docs › encoding/json › encoding/json.decode", viewerPath(h))

	h.Press("backspace")
	require.Equal(t, "Docs › guide", viewerPath(h))
	after := viewerShotOf(h)
	require.Equal(t, []int{before.X, before.Y}, []int{after.X, after.Y})
	require.Equal(t, viewerWindow(h), strings.Split(before.Frame, "\n")[1:23])
}

func TestSearchClick(t *testing.T) {
	t.Run("on a row", func(t *testing.T) {
		h := searchOf(t, 80, 24, "replace")
		x, y := h.FindText("topic ")
		h.Click(x, y)
		searchRequireClosed(h)
		require.Equal(t, "Docs › guide", viewerPath(h))
		require.True(t, strings.HasPrefix(viewerWordAtCursor(h), "replace"), "%q", viewerWordAtCursor(h))

		h.Press("s")
		require.Equal(t, "guide", searchSelected(h), "what was clicked is the selection")
	})

	t.Run("at the ends of a row", func(t *testing.T) {
		for _, x := range []int{2, 77} {
			h := searchOf(t, 80, 24, "replace")
			h.Click(x, 4)
			require.Equal(t, "Docs › str › str.replace", viewerPath(h), "x=%d", x)
		}
	})

	t.Run("on what cannot be opened", func(t *testing.T) {
		h := searchOf(t, 80, 24, "replace")
		h.Press("esc", "s", "down")
		before := viewerShotOf(h)
		_, label := h.FindText("MENTIONED IN")
		cells := map[string][2]int{
			"the label":        {4, label},
			"the blank row":    {4, label - 1},
			"the term":         {6, 2},
			"under the term":   {6, 3},
			"a row of nothing": {10, 12},
			"the top edge":     {10, 1},
			"the bottom edge":  {10, 22},
			"the left edge":    {0, 4},
			"left of a row":    {1, 4},
			"right of a row":   {78, 4},
			"the right edge":   {79, 4},
		}
		for name, cell := range cells {
			h.Click(cell[0], cell[1])
			require.Equal(t, before, viewerShotOf(h), name)
			require.Equal(t, "replace", searchFresh(h), name)
		}
	})

	t.Run("outside", func(t *testing.T) {
		for _, y := range []int{0, 23} {
			h := searchOf(t, 80, 24, "replace")
			h.Click(4, y)
			searchRequireClosed(h)
			require.Equal(t, "Docs", viewerPath(h))
		}
		h := searchOf(t, 100, 24, "replace")
		h.Click(90, 4)
		searchRequireClosed(h)
	})

	t.Run("with another button", func(t *testing.T) {
		h := searchOf(t, 80, 24, "replace")
		h.Send(tea.MouseClickMsg{X: 4, Y: 4, Button: tea.MouseRight})
		require.Equal(t, "str.replace", searchSelected(h))
	})
}

func TestSearchScrolls(t *testing.T) {
	// The list has two rows.
	h := searchOf(t, 80, 8, "st")
	require.Equal(t, "Str", searchSelected(h))

	h.Press("pgdown")
	require.Equal(t, "str.lines", searchSelected(h), "as far as the list is high")
	h.Press("pgup")
	require.Equal(t, "Str", searchSelected(h))

	h.Wheel(false)
	require.Empty(t, searchSelected(h), "the selection is out of view")
	require.Contains(t, searchRows(h)[0], "str.replace")
	h.Wheel(true)
	require.Equal(t, "Str", searchSelected(h))

	// What is out of view can be opened.
	h.Wheel(false)
	h.Press("enter")
	require.Equal(t, "Docs › Str", viewerPath(h))
}

func TestSearchOfAKeyThatNamesNothing(t *testing.T) {
	h := viewerOf(t, "zebra", 80, 24)

	require.Equal(t, "Docs", viewerPath(h))
	term, count := searchTerm(h)
	require.Equal(t, "zebra", term)
	require.Equal(t, "1", count)
	require.Equal(t, "zebra", searchFresh(h))
	require.Equal(t, "guide", searchSelected(h))

	h.Press("enter")
	require.Equal(t, "zebra,", viewerWordAtCursor(h))
	h.Press("backspace")
	require.Equal(t, "Docs", viewerPath(h))

	t.Run("closed, it is remembered", func(t *testing.T) {
		h := viewerOf(t, "repalce", 80, 24)
		require.Equal(t, "str.replace", searchSelected(h))
		h.Press("esc")
		searchRequireClosed(h)
		require.Equal(t, "Docs", viewerPath(h))
		h.Press("s")
		require.Equal(t, "repalce", searchFresh(h))
	})

	t.Run("on a screen that is too small at first", func(t *testing.T) {
		h := viewerOf(t, "zebra", 10, 3)
		h.Resize(60, 12)
		require.Equal(t, "guide", searchSelected(h))
	})
}

func TestSearchResize(t *testing.T) {
	h := searchOf(t, 80, 24, "replace")
	h.Press("down")
	wide := viewerShotOf(h)

	h.Resize(40, 12)
	term, count := searchTerm(h)
	require.Equal(t, "replace", term)
	require.Equal(t, "2", count)
	require.Equal(t, "guide", searchSelected(h))
	require.Len(t, searchInside(h), 8)
	require.Equal(t, "func     str.replace  Returns s wit…", searchRows(h)[0], "the rows are made for the width")

	h.Resize(80, 24)
	require.Equal(t, wide, viewerShotOf(h))

	// A screen that is too small leaves the search as it is.
	h.Resize(10, 3)
	h.Resize(80, 24)
	require.Equal(t, wide, viewerShotOf(h))
}

func TestSearchInASmallRoom(t *testing.T) {
	cases := []struct {
		h      int
		inside []string
	}{
		{h: 5, inside: []string{"> replace      2"}},
		{h: 6, inside: []string{"> replace      2", ""}},
		{h: 7, inside: []string{"> replace      2", "", "func     str.re…"}},
	}
	for _, c := range cases {
		h := searchOf(t, 20, c.h, "replace")
		require.Equal(t, c.inside, searchInside(h), "%d rows", c.h)
		require.Len(t, viewerWindow(h), c.h-2)

		h.Press("down", "enter")
		searchRequireClosed(h)
		require.Equal(t, "Docs › guide", viewerPath(h), "%d rows", c.h)
	}
}

func TestSearchLongTerm(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	h := searchOf(t, 80, 24, long)

	term, count := searchTerm(h)
	require.Equal(t, long[len(long)-67:], term, "the end of the term is in view")
	require.Equal(t, "0", count)
	require.True(t, strings.HasSuffix(searchRows(h)[0], "…"), "%q", searchRows(h)[0])

	h.Press("esc", "s")
	require.Equal(t, long[len(long)-67:], searchFresh(h))
}
