package viewer

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

// findPromptPainted returns how a match of the text is written in a frame with no
// colors, outside a link.
func findPromptPainted(text string) string {
	return newTheme(false).Paint(look{Match: true}).Apply(text)
}

// findPromptRequireStatus requires the status line to start with left and to end
// with the count of the matches and the place. With a count of "" nothing but
// blank is between left and the place.
func findPromptRequireStatus(h *harness, left, count string) {
	h.TB.Helper()
	status := h.Status()
	require.True(h.TB, strings.HasPrefix(status, left+" "), "%q does not start with %q", status, left)
	if count == "" {
		require.Equal(h.TB, []string{viewerPlaceOf(h)}, strings.Fields(strings.TrimPrefix(status, left)),
			"the status line has more than the place: %q", status)
		return
	}
	require.True(h.TB, strings.HasSuffix(status, "  "+count+"  "+viewerPlaceOf(h)),
		"%q does not have the count %q", status, count)
}

// findPromptRequireOpen requires the prompt to have the text, with the cursor of
// the terminal at its end.
func findPromptRequireOpen(h *harness, text string) {
	h.TB.Helper()
	require.True(h.TB, strings.HasPrefix(h.Status(), "/"+text+" "), "the status line is %q", h.Status())
	x, y, ok := h.Cursor()
	require.True(h.TB, ok, "the cursor is hidden")
	require.Equal(h.TB, 1+ansi.StringWidth(text), x, "the column of the cursor")
	require.Equal(h.TB, strings.Count(h.Frame(), "\n"), y, "the cursor is not on the status line")
}

// findPromptRowOf returns the row of the window that has the text, and -1 when
// none has it.
func findPromptRowOf(h *harness, text string) int {
	return slices.IndexFunc(viewerWindow(h), func(row string) bool { return strings.Contains(row, text) })
}

func TestFindPromptOpens(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	before := viewerWindow(h)
	h.Press("/")
	findPromptRequireOpen(h, "")
	findPromptRequireStatus(h, "/", "")
	require.Equal(t, before, viewerWindow(h))
}

func TestFindPromptFollowsTheText(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	require.Equal(t, -1, findPromptRowOf(h, "zebra"))

	h.Press("/")
	h.Type("zebra")
	findPromptRequireOpen(h, "zebra")
	findPromptRequireStatus(h, "/zebra", "1/1")
	require.NotEqual(t, -1, findPromptRowOf(h, "zebra"), "the window has not followed")
	require.Contains(t, h.Raw(), findPromptPainted("zebra"))

	h.Press("enter")
	require.Equal(t, "zebra,", viewerWordAtCursor(h))
	require.True(t, strings.HasPrefix(h.Status(), "/zebra  1 of 1 "), "%q", h.Status())
}

func TestFindPromptSearchesFromWhereItStarted(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	lines := viewerLines(t, "topic:guide", 80)
	h.Viewer.jump(slices.Index(lines, viewerPad("    Lines at a time", 80)))
	start := viewerShotOf(h)

	h.Press("/")
	h.Type("Output")
	findPromptRequireStatus(h, "/Output", "2/4")
	direct := viewerShotOf(h)

	// A search that has gone far on the way changes nothing.
	h.Press("ctrl+u")
	h.Type("zebra")
	findPromptRequireStatus(h, "/zebra", "1/1")
	h.Press("ctrl+u")
	h.Type("Output")
	require.Equal(t, direct, viewerShotOf(h))

	// Neither does one that finds nothing, nor an empty text.
	h.Press("ctrl+u")
	h.Type("zebra")
	h.Type("xyzzy")
	findPromptRequireStatus(h, "/zebraxyzzy", "-/0")
	require.Equal(t, viewerWindow(h), strings.Split(start.Frame, "\n")[1:23], "with no match")
	h.Press("ctrl+u")
	findPromptRequireStatus(h, "/", "")
	require.Equal(t, viewerWindow(h), strings.Split(start.Frame, "\n")[1:23], "with no text")

	h.Press("esc")
	require.Equal(t, start, viewerShotOf(h))
}

func TestFindPromptPhraseOverTwoLines(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("/")
	h.Type("on each turn")
	findPromptRequireStatus(h, "/on each turn", "1/1")
	require.Contains(t, h.Raw(), findPromptPainted("on"))
	require.Contains(t, h.Raw(), findPromptPainted("each turn"))
	require.Equal(t, findPromptRowOf(h, "gives one line on")+1, findPromptRowOf(h, "each turn of a loop"))

	h.Press("enter")
	require.Equal(t, "on", viewerWordAtCursor(h))
}

func TestFindPromptCapital(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("/")
	h.Type("output")
	findPromptRequireStatus(h, "/output", "1/5")
	h.Press("ctrl+u")
	h.Type("Output")
	findPromptRequireStatus(h, "/Output", "1/4")
}

func TestFindPromptPutsThingsBack(t *testing.T) {
	ways := map[string]func(*harness){
		"esc":    func(h *harness) { h.Press("esc") },
		"ctrl+c": func(h *harness) { h.Press("ctrl+c") },
		// The click is on a link, and it is not also a click on the page.
		"a click": func(h *harness) { h.Click(h.FindText("guide#reading-input")) },
	}
	for name, leave := range ways {
		t.Run(name, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			h.Press("j", "j", "j", "l", "l", "l", "l", "l")
			before := viewerShotOf(h)

			h.Press("/")
			// The link is in view until something is typed.
			if name != "a click" {
				h.Type("zebra")
				require.NotEqual(t, -1, findPromptRowOf(h, "zebra"))
			}
			leave(h)

			require.Equal(t, before, viewerShotOf(h))
			require.NotContains(t, h.Raw(), findPromptPainted("zebra"))
			require.False(t, h.Quit())
			h.Press("n")
			require.Contains(t, h.Status(), "no search")
			h.Press("backspace")
			require.Contains(t, h.Status(), "nothing to go back to")
		})
	}

	t.Run("a click after a search that moved far", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		before := viewerShotOf(h)
		h.Press("/")
		h.Type("zebra")
		h.Click(0, 0)
		require.Equal(t, before, viewerShotOf(h))
	})
}

func TestFindPromptPutsTheEarlierSearchBack(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("/")
	h.Type("Output")
	h.Press("enter")
	before := viewerShotOf(h)

	h.Press("/")
	// Nothing changes until something is typed.
	findPromptRequireStatus(h, "/", "1/4")
	require.Contains(t, h.Raw(), findPromptPainted("Output"))

	h.Type("zebra")
	findPromptRequireStatus(h, "/zebra", "1/1")
	require.NotContains(t, h.Raw(), findPromptPainted("Output"))

	h.Press("esc")
	require.Equal(t, before, viewerShotOf(h))
	require.Contains(t, h.Raw(), findPromptPainted("Output"))
}

func TestFindPromptEnterAndSteps(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("/")
	h.Type("Output")
	h.Press("enter")
	require.True(t, strings.HasPrefix(h.Status(), "/Output  1 of 4 "), "%q", h.Status())
	require.Equal(t, "Output:", viewerWordAtCursor(h))

	h.Press("N")
	findPromptRequireStatus(h, "search hit the top, continuing at the bottom", "4/4")
	h.Press("n")
	findPromptRequireStatus(h, "search hit the bottom, continuing at the top", "1/4")
	h.Press("n")
	require.True(t, strings.HasPrefix(h.Status(), "/Output  2 of 4 "), "%q", h.Status())

	// The search adds nothing to the history.
	h.Press("backspace")
	require.Contains(t, h.Status(), "nothing to go back to")

	h.Press("esc")
	require.NotContains(t, h.Status(), "Output")
	require.NotContains(t, h.Raw(), findPromptPainted("Output"))
	h.Press("n")
	require.Contains(t, h.Status(), "no search: type / to start one")
}

func TestFindPromptTwoMatchesInALine(t *testing.T) {
	h := viewerOf(t, "str.replace", 80, 24)
	h.Press("/")
	h.Type("fish")
	findPromptRequireStatus(h, "/fish", "1/5")
	h.Press("enter")
	x, y, _ := h.Cursor()

	h.Press("n")
	require.True(t, strings.HasPrefix(h.Status(), "/fish  2 of 5 "), "%q", h.Status())
	nextX, nextY, _ := h.Cursor()
	require.Equal(t, y, nextY, "the second match is on the same line")
	require.Greater(t, nextX, x)
}

func TestFindPromptNoMatch(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	before := viewerShotOf(h)
	h.Press("/")
	h.Type("xyzzy")
	findPromptRequireStatus(h, "/xyzzy", "-/0")

	h.Press("enter")
	findPromptRequireStatus(h, "no match: xyzzy", "-/0")
	require.Equal(t, viewerWindow(h), strings.Split(before.Frame, "\n")[1:23])
	x, y, _ := h.Cursor()
	require.Equal(t, []int{before.X, before.Y}, []int{x, y})

	// The search stays.
	h.Press("j")
	require.True(t, strings.HasPrefix(h.Status(), "/xyzzy  no match "), "%q", h.Status())
}

func TestFindPromptAnEmptyTextEndsTheSearch(t *testing.T) {
	ways := map[string]func(*harness){
		"nothing typed":     func(h *harness) {},
		"typed and deleted": func(h *harness) { h.Type("z"); h.Press("backspace") },
	}
	for name, typeIn := range ways {
		t.Run(name, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			h.Press("/")
			h.Type("Output")
			h.Press("enter")
			x, y, _ := h.Cursor()

			h.Press("/")
			typeIn(h)
			h.Press("enter")
			require.NotContains(t, h.Status(), "Output")
			require.NotContains(t, h.Status(), "no match")
			require.NotContains(t, h.Raw(), findPromptPainted("Output"))
			afterX, afterY, _ := h.Cursor()
			require.Equal(t, []int{x, y}, []int{afterX, afterY})
			h.Press("n")
			require.Contains(t, h.Status(), "no search: type / to start one")
		})
	}
}

func TestFindPromptBackspace(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("j", "j")
	before := viewerShotOf(h)

	h.Press("/")
	h.Type("z")
	findPromptRequireOpen(h, "z")
	h.Press("backspace")
	findPromptRequireOpen(h, "")
	findPromptRequireStatus(h, "/", "")
	require.Equal(t, viewerWindow(h), strings.Split(before.Frame, "\n")[1:23])

	h.Press("backspace")
	require.Equal(t, before, viewerShotOf(h))
}

func TestFindPromptTakesTheKeys(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	before := viewerWindow(h)
	h.Press("/")
	h.Type("jqsn?/")
	findPromptRequireOpen(h, "jqsn?/")
	require.False(t, h.Quit())
	require.Equal(t, "Docs › guide", viewerPath(h))
	require.Equal(t, before, viewerWindow(h))

	h.Press("ctrl+u")
	h.Type("zebra")
	shot := viewerShotOf(h)

	// Moving in the line leaves the page as it is.
	h.Press("left", "left", "home", "right", "end")
	require.Equal(t, shot, viewerShotOf(h))
	h.Press("ctrl+a")
	x, _, _ := h.Cursor()
	require.Equal(t, 1, x)

	// So does the wheel.
	h.Wheel(true)
	h.Wheel(false)
	require.Equal(t, shot.Frame, h.Frame())

	// Only the left button closes the prompt.
	h.Send(tea.MouseClickMsg{X: 0, Y: 1, Button: tea.MouseRight})
	require.Equal(t, shot.Frame, h.Frame())
}

func TestFindPromptPaste(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("/")
	h.Paste("on\neach turn")
	findPromptRequireOpen(h, "on each turn")
	findPromptRequireStatus(h, "/on each turn", "1/1")
	require.Contains(t, h.Raw(), findPromptPainted("each turn"))
}

func TestFindPromptGoesOnInTheNextPage(t *testing.T) {
	h := viewerOf(t, "", 80, 24)
	h.Press("/")
	h.Type("zebra")
	h.Press("enter")
	findPromptRequireStatus(h, "no match: zebra", "-/0")

	h.Press("tab", "enter")
	require.Equal(t, "Docs › guide", viewerPath(h))
	require.True(t, strings.HasPrefix(h.Status(), "/zebra  1 match "), "%q", h.Status())
	x, y, _ := h.Cursor()
	require.Equal(t, []int{0, 1}, []int{x, y}, "the cursor does not move by itself")

	h.Press("n")
	require.Equal(t, "zebra,", viewerWordAtCursor(h))
	require.Contains(t, h.Raw(), findPromptPainted("zebra"))
}

func TestFindPromptCountBesideALink(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("/")
	h.Type("the section")
	h.Press("enter")

	// The cursor is in the link, which has the left of the status line.
	require.True(t, strings.HasPrefix(h.Status(), "→ guide#patterns"), "%q", h.Status())
	require.True(t, strings.HasSuffix(h.Status(), "  1/1  "+viewerPlaceOf(h)), "%q", h.Status())
}

func TestFindPromptIsNotCut(t *testing.T) {
	long := strings.Repeat("abcdefghij", 10)
	// The sizes are the narrowest screen, one as wide as a layer gets, and a wider
	// one.
	for _, c := range []struct{ w, input int }{{20, 3}, {80, 63}, {120, 63}} {
		h := viewerOf(t, "guide", c.w, 24)
		h.Press("/")
		h.Type(long)
		// The last cell of the input is that of the cursor.
		findPromptRequireOpen(h, long[len(long)-c.input+1:])
		findPromptRequireStatus(h, "/"+long[len(long)-c.input+1:], "-/0")
	}
}

func TestFindPromptResize(t *testing.T) {
	t.Run("then esc", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Press("j", "j", "j")
		before := viewerShotOf(h)
		h.Press("/")
		h.Type("zeb")
		h.Resize(50, 24)
		h.Type("ra")
		findPromptRequireStatus(h, "/zebra", "1/1")
		require.NotEqual(t, -1, findPromptRowOf(h, "zebra"))
		h.Resize(80, 24)
		h.Press("esc")
		require.Equal(t, before, viewerShotOf(h))
	})

	t.Run("then enter", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Press("/")
		h.Type("zebra")
		h.Resize(50, 24)
		h.Press("enter")
		require.Equal(t, "zebra,", viewerWordAtCursor(h))
		require.True(t, strings.HasPrefix(h.Status(), "/zebra  1 of 1 "), "%q", h.Status())
	})
}
