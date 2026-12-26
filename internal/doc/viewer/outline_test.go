package viewer

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

// outlineGuide are the rows of the outline of the guide of the fixture.
var outlineGuide = []string{
	"Working with text",
	"  CONTENTS",
	"  READING INPUT",
	"    Lines at a time",
	"  PATTERNS",
	"    Groups",
	"  PRINTING RESULTS",
	"  SEE ALSO",
}

// outlineOpened returns a harness of the fixture at the key, on a screen of w by
// h, with the cursor moved down by the lines and the outline open.
func outlineOpened(t *testing.T, key string, w, h, lines int) *harness {
	t.Helper()
	hn := viewerOf(t, key, w, h)
	for range lines {
		hn.Press("j")
	}
	hn.Press("o")
	return hn
}

// outlineRows returns the rows inside the frame of the outline, without the
// spaces at their ends.
func outlineRows(h *harness) []string {
	h.TB.Helper()
	window := viewerWindow(h)
	require.True(h.TB, strings.HasPrefix(window[0], "┌ Outline ─"), "the outline is not open:\n%s", h.Frame())
	var out []string
	for _, row := range window[1:] {
		if strings.HasPrefix(row, "└") {
			return out
		}
		row = strings.TrimSuffix(strings.TrimPrefix(row, "│ "), " │")
		out = append(out, strings.TrimRight(row, " "))
	}
	h.TB.Fatalf("the frame of the outline has no end:\n%s", h.Frame())
	return nil
}

// outlineSelected returns the text of the selected row, and "" when none is in
// view.
func outlineSelected(h *harness) string {
	h.TB.Helper()
	var rows []string
	// The list starts under the header and the frame. The page under the overlay
	// is not looked at, since its current link is in reverse video too.
	for y := 2; y < 2+len(outlineRows(h)); y++ {
		text := strings.TrimRight(searchReversed(h, y), " ")
		if text != "" {
			rows = append(rows, text)
		}
	}
	require.LessOrEqual(h.TB, len(rows), 1, "more than one row is selected:\n%s", h.Frame())
	return strings.Join(rows, "")
}

// outlineLineOf returns the index of the line of the lines of a page that is
// the text.
func outlineLineOf(t *testing.T, lines []string, text string) int {
	t.Helper()
	i := slices.IndexFunc(lines, func(l string) bool { return strings.TrimRight(l, " ") == text })
	require.GreaterOrEqual(t, i, 0, "the page has no line %q", text)
	return i
}

func TestOutlineOpens(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	before := viewerWindow(h)
	h.Press("o")

	require.Equal(t, outlineGuide, outlineRows(h))
	height := len(outlineGuide) + 2 // The rows and the edges of the frame.
	require.Equal(t, before[height:], viewerWindow(h)[height:], "the page is under it")
	require.True(t, strings.HasPrefix(h.Status(), "↑↓ select   Enter open   Esc close "), "%q", h.Status())
	_, _, shown := h.Cursor()
	require.False(t, shown)
}

func TestOutlineSelectsTheHeadingOfTheCursor(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 80)
	reading := outlineLineOf(t, lines, "READING INPUT")
	atATime := outlineLineOf(t, lines, "    Lines at a time")

	for _, c := range []struct {
		line int
		want string
	}{
		{0, "Working with text"},
		{1, "Working with text"},
		{2, "  CONTENTS"},
		{reading - 1, "  CONTENTS"},
		{reading, "  READING INPUT"},
		{atATime - 1, "  READING INPUT"},
		{atATime, "    Lines at a time"},
		{atATime + 5, "    Lines at a time"},
		{len(lines) - 1, "  SEE ALSO"},
	} {
		h := outlineOpened(t, "guide", 80, 24, c.line)
		require.Equal(t, c.want, outlineSelected(h), "the cursor on line %d", c.line)
	}
}

func TestOutlineJumpsAndBack(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 80)
	atATime := outlineLineOf(t, lines, "    Lines at a time")
	patterns := outlineLineOf(t, lines, "PATTERNS")

	h := viewerOf(t, "guide", 80, 24)
	for range atATime + 4 {
		h.Press("j")
	}
	before := viewerShotOf(h)

	h.Press("o", "down", "enter")
	require.NotContains(t, h.Frame(), "┌ Outline")
	viewerAt(h, lines, patterns, 0, patterns)
	jumped := viewerShotOf(h)

	h.Press("backspace")
	require.Equal(t, before, viewerShotOf(h))
	h.Press("L")
	require.Equal(t, jumped, viewerShotOf(h))

	t.Run("to the heading that the cursor is under", func(t *testing.T) {
		h.Press("j", "j")
		below := viewerShotOf(h)
		h.Press("o", "enter")
		viewerAt(h, lines, patterns, 0, patterns)
		h.Press("backspace")
		require.Equal(t, below, viewerShotOf(h))
	})
}

func TestOutlineHasTheSignaturesOnce(t *testing.T) {
	lines := viewerLines(t, "str.replace", 80)
	want := []string{
		"str.replace(s Str, old Str, rep Str, n Int = -1) Str",
		"  PARAMETERS",
		"  SEE ALSO",
	}

	// The second line of the page is the second signature.
	for _, line := range []int{0, 1, 3} {
		h := outlineOpened(t, "str.replace", 80, 24, line)
		require.Equal(t, want, outlineRows(h))
		require.Equal(t, want[0], outlineSelected(h), "the cursor on line %d", line)

		h.Press("enter")
		viewerAt(h, lines, 0, 0, 0)
	}
}

func TestOutlineCutsAHeadingThatIsTooWide(t *testing.T) {
	h := outlineOpened(t, "str.replace", 40, 24, 0)
	require.Equal(t, "str.replace(s Str, old Str, rep Str…", outlineRows(h)[0])
}

func TestOutlineMovesTheSelection(t *testing.T) {
	h := outlineOpened(t, "guide", 80, 24, 0)
	for i, step := range []struct {
		key string
		row int
	}{
		{"j", 1}, {"down", 2}, {"ctrl+n", 3}, {"k", 2}, {"up", 1}, {"ctrl+p", 0}, {"k", 0},
		{"pgdown", 7}, {"j", 7}, {"pgup", 0},
	} {
		h.Press(step.key)
		require.Equal(t, outlineGuide[step.row], outlineSelected(h), "step %d: %s", i, step.key)
	}
}

func TestOutlineScrolls(t *testing.T) {
	// The list has four rows.
	h := outlineOpened(t, "guide", 80, 8, 0)
	require.Equal(t, outlineGuide[:4], outlineRows(h))

	h.Press("pgdown")
	require.Equal(t, outlineGuide[4], outlineSelected(h), "as far as the list is high")
	require.Equal(t, outlineGuide[1:5], outlineRows(h))

	h.Wheel(false)
	require.Equal(t, outlineGuide[4:], outlineRows(h))
	h.Wheel(true)
	require.Equal(t, outlineGuide[1:5], outlineRows(h))

	h.Press("esc", "G", "o")
	require.Equal(t, outlineGuide[4:], outlineRows(h), "the selected one is in view from the start")
	require.Equal(t, "  SEE ALSO", outlineSelected(h))
}

func TestOutlineStaysOpen(t *testing.T) {
	h := outlineOpened(t, "guide", 80, 24, 0)
	h.Press("j")
	before := viewerShotOf(h)

	for _, key := range []string{
		"x", "space", "h", "l", "g", "G", "ctrl+d", "ctrl+u", "tab", "backspace", "i", "s", "/", "?", "y", "Y", "L",
	} {
		h.Press(key)
		require.Equal(t, before, viewerShotOf(h), "the key %s", key)
	}
	h.Paste("q")
	require.Equal(t, before, viewerShotOf(h), "a paste")
	require.Empty(t, h.Clipboard())
	require.False(t, h.Quit())
}

func TestOutlineCloses(t *testing.T) {
	for _, key := range []string{"esc", "q", "o", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			h.Press("j", "j")
			before := viewerShotOf(h)

			h.Press("o", "j", key)
			require.Equal(t, before, viewerShotOf(h))
			require.False(t, h.Quit())

			h.Press("backspace")
			require.True(t, strings.HasPrefix(h.Status(), "nothing to go back to"), "%q", h.Status())
		})
	}
}

func TestOutlineClick(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 80)
	groups := outlineLineOf(t, lines, "    Groups")

	t.Run("on a row", func(t *testing.T) {
		for _, x := range []int{2, 77} {
			h := outlineOpened(t, "guide", 80, 24, 0)
			_, y := h.FindText("Groups")
			h.Click(x, y)
			require.NotContains(t, h.Frame(), "┌ Outline")
			viewerAt(h, lines, groups, 0, groups)
		}
	})

	t.Run("on the frame", func(t *testing.T) {
		h := outlineOpened(t, "guide", 80, 24, 0)
		before := viewerShotOf(h)
		bottom := len(outlineGuide) + 2
		for _, cell := range []struct{ x, y int }{{10, 1}, {10, bottom}, {0, 3}, {1, 3}, {78, 3}, {79, 3}} {
			h.Click(cell.x, cell.y)
			require.Equal(t, before, viewerShotOf(h), "a click on %v", cell)
		}
	})

	t.Run("outside", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		before := viewerShotOf(h)
		h.Press("o")
		h.Click(10, len(outlineGuide)+3)
		require.Equal(t, before, viewerShotOf(h))
	})

	t.Run("with another button", func(t *testing.T) {
		h := outlineOpened(t, "guide", 80, 24, 0)
		h.Send(tea.MouseClickMsg{X: 4, Y: 4, Button: tea.MouseRight})
		require.Equal(t, outlineGuide, outlineRows(h))
	})
}

func TestOutlineResize(t *testing.T) {
	wide := viewerLines(t, "topic:guide", 80)
	narrow := viewerLines(t, "topic:guide", 50)
	groups := outlineLineOf(t, narrow, "    Groups")
	require.NotEqual(t, outlineLineOf(t, wide, "    Groups"), groups, "the page has to wrap differently")

	h := outlineOpened(t, "guide", 80, 24, 0)
	h.Press("pgdown", "k", "k")
	require.Equal(t, "    Groups", outlineSelected(h))

	h.Resize(50, 24)
	require.Equal(t, outlineGuide, outlineRows(h))
	require.Equal(t, "    Groups", outlineSelected(h))
	h.Resize(50, 6)
	require.Equal(t, "    Groups", outlineSelected(h))

	h.Resize(50, 24)
	h.Press("enter")
	viewerAt(h, narrow, groups, 0, groups)
}
