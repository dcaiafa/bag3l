package viewer

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

// mouseButton presses a button of the mouse on the cell (x, y) of the screen.
func mouseButton(h *harness, button tea.MouseButton, x, y int) {
	h.TB.Helper()
	h.Send(tea.MouseClickMsg{X: x, Y: y, Button: button})
}

// mouseRequireNoHistory requires that there is no place to go back to.
func mouseRequireNoHistory(h *harness) {
	h.TB.Helper()
	h.Press("backspace")
	require.True(h.TB, strings.HasPrefix(h.Status(), "nothing to go back to"), "%q", h.Status())
}

func TestMouseFollowsBothHalvesOfALinkThatWraps(t *testing.T) {
	h := viewerOf(t, "str.replace", 80, 40)
	before := viewerShotOf(h)

	for _, half := range []string{"the chapter of the guide", "the names that a replacement"} {
		h.Click(h.FindText(half))
		require.Equal(t, "Docs › guide", viewerPath(h), "a click on %q", half)
		require.Equal(t, "PATTERNS", strings.TrimSpace(h.Row(1)))

		// The cursor did not move to the link first.
		h.Press("backspace")
		require.Equal(t, before, viewerShotOf(h))
	}

	// The period after the link is not of it.
	x, y := h.FindText("can use.")
	h.Click(x+len("can use"), y)
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
	require.Equal(t, ".", viewerWordAtCursor(h))
}

func TestMouseFollowsALinkToTheWeb(t *testing.T) {
	const address = "https://www.rfc-editor.org/rfc/rfc3629"

	h := viewerOf(t, "guide", 80, 40)
	h.Click(h.FindText("RFC 3629"))
	require.Equal(t, []string{address}, h.Clipboard())
	require.True(t, strings.HasPrefix(h.Status(), "copied "+address), "%q", h.Status())
}

func TestMousePutsTheCursorOnText(t *testing.T) {
	h := viewerOf(t, "guide", 80, 40)
	x, y := h.FindText("usually UTF-8")
	h.Click(x, y)

	require.Equal(t, "Docs › guide", viewerPath(h))
	require.Equal(t, "usually", viewerWordAtCursor(h))
	cx, cy, ok := h.Cursor()
	require.True(t, ok)
	require.Equal(t, []int{x, y}, []int{cx, cy})
	mouseRequireNoHistory(h)
}

func TestMouseCountsTheScrollOfTheWindow(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 80)
	h := viewerOf(t, "guide", 80, 12)
	h.Press("ctrl+d", "ctrl+d")

	h.Click(0, 3)
	viewerAt(h, lines, 12, 0, 10)
}

func TestMouseBeforeALinkPutsTheCursorThere(t *testing.T) {
	h := viewerOf(t, "str", 80, 24)
	_, row := h.FindText("    replace")

	// The link of the row is the current one there, but it is not under the
	// mouse.
	h.Click(0, row)
	require.Equal(t, "Docs › str", viewerPath(h))
	x, y, _ := h.Cursor()
	require.Equal(t, []int{0, row}, []int{x, y})
	require.True(t, strings.HasPrefix(h.Status(), "→ str.replace"), "%q", h.Status())

	h.Click(4, row)
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
}

func TestMousePastTheEndOfALine(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)

	_, title := h.FindText("Working with text")
	h.Click(79, title)
	x, y, _ := h.Cursor()
	require.Equal(t, []int{len("Working with text") - 1, title}, []int{x, y})

	require.Empty(t, strings.TrimSpace(h.Row(title+1)))
	h.Click(30, title+1)
	x, y, _ = h.Cursor()
	require.Equal(t, []int{0, title + 1}, []int{x, y}, "on an empty line")
}

func TestMouseWhereThereIsNothing(t *testing.T) {
	h := viewerOf(t, "print", 80, 40)
	require.Less(t, len(viewerLines(t, "global.print", 80)), 30)
	h.Press("j", "j", "l")
	before := viewerShotOf(h)

	for _, cell := range []struct{ x, y int }{
		{5, 38}, // Under the last line.
		{0, 39}, // The status line.
		{79, 39},
	} {
		h.Click(cell.x, cell.y)
		require.Equal(t, before, viewerShotOf(h), "a click on %v", cell)
	}
}

func TestMouseOnALineThatIsScrolledToTheSide(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 200)
	long := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "var report =") })
	text := strings.TrimRight(lines[long], " ")
	left := len(text) - 80
	require.Positive(t, left)

	h := viewerOf(t, "guide", 80, 24)
	for range long {
		h.Press("j")
	}
	h.Press("$")
	_, y, _ := h.Cursor()
	require.Equal(t, text[left:], h.Row(y))

	// The window scrolls back, since the glyph is in view without it.
	h.Click(10, y)
	x, _, _ := h.Cursor()
	require.Equal(t, left+10, x)
	require.Equal(t, text[:80], h.Row(y))
}

func TestMouseFollowsALinkThatIsScrolledToTheSide(t *testing.T) {
	// The page is laid out for 40 columns, which the screen does not have.
	const width = 30
	lines := viewerLines(t, "str", 40)
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "    replace ") })
	left := len(strings.TrimRight(lines[i], " ")) - width
	require.Greater(t, left, 4, "the start of the link is out of view")
	require.Less(t, left, len("    replace"), "and its end is in view")

	h := viewerOf(t, "str", width, 40)
	for range i {
		h.Press("j")
	}
	h.Press("$")
	_, y, _ := h.Cursor()

	h.Click(0, y)
	h.Resize(80, 40) // The path does not fit in the header of so narrow a screen.
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
}

func TestMouseInTheHeader(t *testing.T) {
	// The history is the home page, str and str.replace.
	setUp := func(t *testing.T) *harness {
		t.Helper()
		h := viewerOf(t, "", 80, 24)
		viewerTabTo(h, "str  ")
		h.Press("enter")
		viewerTabTo(h, "str.replace")
		h.Press("enter")
		require.Equal(t, "Docs › str › str.replace", viewerPath(h))
		return h
	}

	t.Run("back and forward", func(t *testing.T) {
		h := setUp(t)
		h.Click(h.FindText("‹"))
		require.Equal(t, "Docs › str", viewerPath(h))
		h.Click(h.FindText("›"))
		require.Equal(t, "Docs › str › str.replace", viewerPath(h))

		h.Click(h.FindText("›"))
		require.True(t, strings.HasPrefix(h.Status(), "nothing to go forward to"), "%q", h.Status())
	})

	t.Run("a part of the path", func(t *testing.T) {
		h := setUp(t)
		x, y := h.FindText("str")
		require.Zero(t, y)
		h.Click(x+len("str")-1, y)
		require.Equal(t, "Docs › str", viewerPath(h))

		h.Click(h.FindText("Docs"))
		require.Equal(t, "Docs", viewerPath(h))

		// Each is a new place in the history.
		h.Press("backspace")
		require.Equal(t, "Docs › str", viewerPath(h))
		h.Press("backspace")
		require.Equal(t, "Docs › str › str.replace", viewerPath(h))
	})

	t.Run("help", func(t *testing.T) {
		for _, x := range []int{80 - len("? help"), 79} {
			h := setUp(t)
			h.Click(x, 0)
			require.True(t, strings.HasPrefix(h.Row(1), "┌ Help "), "a click on %d: %q", x, h.Row(1))
		}
	})

	t.Run("the rest of it", func(t *testing.T) {
		h := setUp(t)
		h.Press("j", "l")
		before := viewerShotOf(h)
		lastX, _ := h.FindText("str.replace")
		separatorX, _ := h.FindText("› str")

		for _, x := range []int{0, 2, separatorX, lastX, 60, 80 - len("? help") - 1} {
			h.Click(x, 0)
			require.Equal(t, before, viewerShotOf(h), "a click on %d", x)
		}
	})
}

func TestMouseWheel(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 80)
	h := viewerOf(t, "guide", 80, 12) // The window has 10 rows.

	h.Wheel(true)
	viewerAt(h, lines, 0, 0, 0)

	// The cursor is taken along when its line leaves the window.
	h.Wheel(false)
	viewerAt(h, lines, 3, 0, 3)
	h.Wheel(false)
	viewerAt(h, lines, 6, 0, 6)

	// And stays where it is while its line is in view.
	h.Press("j", "j", "j", "j")
	h.Wheel(true)
	viewerAt(h, lines, 10, 0, 3)
	h.Wheel(true)
	viewerAt(h, lines, 9, 0, 0)

	// It works anywhere, whatever is held with it.
	for i, y := range []int{0, 5, 11} {
		h.Send(tea.MouseWheelMsg{X: 70, Y: y, Button: tea.MouseWheelDown, Mod: tea.ModShift})
		viewerAt(h, lines, 9, 0, 3*(i+1))
	}

	before := viewerShotOf(h)
	h.Send(tea.MouseWheelMsg{X: 0, Y: 1, Button: tea.MouseWheelLeft})
	h.Send(tea.MouseWheelMsg{X: 0, Y: 1, Button: tea.MouseWheelRight})
	require.Equal(t, before, viewerShotOf(h))
}

func TestMouseButtons(t *testing.T) {
	h := viewerOf(t, "", 80, 24)
	viewerTabTo(h, "str  ")
	h.Press("enter")

	for _, y := range []int{0, 5, 23} {
		mouseButton(h, tea.MouseBackward, 40, y)
		require.Equal(t, "Docs", viewerPath(h), "back on the row %d", y)
		mouseButton(h, tea.MouseForward, 40, y)
		require.Equal(t, "Docs › str", viewerPath(h), "forward on the row %d", y)
	}

	// The other buttons do nothing, even on a link.
	before := viewerShotOf(h)
	x, y := h.FindText("replace ")
	for _, button := range []tea.MouseButton{tea.MouseRight, tea.MouseMiddle} {
		mouseButton(h, button, x, y)
		mouseButton(h, button, 1, 0)
		require.Equal(t, before, viewerShotOf(h))
	}

	h.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl | tea.ModShift})
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
}
