package viewer

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
	"github.com/stretchr/testify/require"
)

// viewerOf returns a harness of the fixture at the key, on a screen of w by h.
func viewerOf(t *testing.T, key string, w, h int) *harness {
	t.Helper()
	return newHarness(t, Config{Docs: fixtureDocs(), Key: key}, w, h)
}

// viewerPath returns the path that the header shows.
func viewerPath(h *harness) string {
	h.TB.Helper()
	path := strings.TrimPrefix(h.Row(0), " ‹ ›  ")
	return strings.TrimSpace(strings.TrimSuffix(path, "? help"))
}

// viewerWindow returns the rows between the header and the status line.
func viewerWindow(h *harness) []string {
	rows := strings.Split(h.Frame(), "\n")
	return rows[1 : len(rows)-1]
}

// viewerLines returns the lines of the page of the thing with the id, at the
// width w, as a window of w columns that is not scrolled to the side shows them.
func viewerLines(t *testing.T, id string, w int) []string {
	t.Helper()
	index := lookup.New(fixtureDocs())
	thing, ok := index.Thing(id)
	require.True(t, ok)
	var out []string
	for _, line := range render.New(render.Config{Index: index, Width: min(w, 80)}).Page(thing) {
		out = append(out, viewerPad(ansi.Truncate(lineText(line), w, ""), w))
	}
	return out
}

// viewerPad returns text filled with spaces to w cells.
func viewerPad(text string, w int) string {
	return text + strings.Repeat(" ", w-ansi.StringWidth(text))
}

// viewerAt requires the cursor to be on the cell col of the line, and the line
// top to be first in the window of the page that has the lines.
func viewerAt(h *harness, lines []string, line, col, top int) {
	h.TB.Helper()
	x, y, ok := h.Cursor()
	require.True(h.TB, ok, "the cursor is hidden")
	require.Equal(h.TB, col, x, "the column of the cursor")
	require.Equal(h.TB, 1+line-top, y, "the row of the cursor")
	window := viewerWindow(h)
	require.Equal(h.TB, lines[top:top+len(window)], window, "the window from line %d", top)
}

// viewerTabTo presses Tab until the status line starts with the link to what.
func viewerTabTo(h *harness, what string) {
	h.TB.Helper()
	for range 40 {
		h.Press("tab")
		if strings.HasPrefix(h.Status(), "→ "+what) {
			return
		}
	}
	h.TB.Fatalf("Tab reaches no link to %q", what)
}

// viewerWordAtCursor returns the text from the cursor to the next space.
func viewerWordAtCursor(h *harness) string {
	h.TB.Helper()
	x, y, ok := h.Cursor()
	require.True(h.TB, ok, "the cursor is hidden")
	// TruncateLeft takes cells away, as the column of the cursor counts them.
	rest := strings.Fields(ansi.TruncateLeft(h.Row(y), x, ""))
	require.NotEmpty(h.TB, rest, "there is no text at the cursor")
	return rest[0]
}

// viewerShot is what a reader sees: the frame and the cursor.
type viewerShot struct {
	Frame string
	X, Y  int
}

// viewerShotOf returns what h shows now.
func viewerShotOf(h *harness) viewerShot {
	x, y, _ := h.Cursor()
	return viewerShot{Frame: h.Frame(), X: x, Y: y}
}

func TestViewerBeforeTheSizeIsKnown(t *testing.T) {
	v := New(Config{Docs: fixtureDocs()})
	view := v.View()

	rows := strings.Split(ansi.Strip(view.Content), "\n")
	require.Len(t, rows, 24)
	for _, row := range rows {
		require.Equal(t, 80, ansi.StringWidth(row), "%q", row)
	}
	require.True(t, view.AltScreen)
	require.Equal(t, tea.MouseModeCellMotion, view.MouseMode)
	require.NotNil(t, view.Cursor)
	require.Equal(t, tea.Position{X: 0, Y: 1}, view.Cursor.Position)
	require.Nil(t, v.Init())
}

func TestViewerOpensAtTheKey(t *testing.T) {
	cases := []struct {
		key, path, first string
	}{
		{key: "", path: "Docs", first: "Bag3l documentation"},
		{key: "str.replace", path: "Docs › str › str.replace", first: "str.replace("},
		{key: "STR.Replace", path: "Docs › str › str.replace", first: "str.replace("},
		{key: "print", path: "Docs › builtins › print", first: "print("},
		{key: "builtins", path: "Docs › builtins", first: "builtins (no import needed)"},
		{key: "guide", path: "Docs › guide", first: "Working with text"},
		{key: "encoding/json", path: "Docs › encoding/json", first: `import "encoding/json"`},
	}
	for _, c := range cases {
		t.Run("key="+c.key, func(t *testing.T) {
			h := viewerOf(t, c.key, 80, 24)
			require.Equal(t, c.path, viewerPath(h))
			require.True(t, strings.HasPrefix(h.Row(1), c.first), "%q", h.Row(1))
		})
	}

	t.Run("a key that names nothing opens the home page", func(t *testing.T) {
		h := viewerOf(t, "nothing.at.all", 80, 24)
		require.Equal(t, "Docs", viewerPath(h))
	})
}

func TestViewerOpensAtASection(t *testing.T) {
	// The sizes are both sides of that of a screen whose size is not known, since
	// the page is shown at that one first.
	for _, size := range []struct{ w, h int }{{80, 24}, {80, 12}, {120, 40}, {50, 12}} {
		t.Run(fmt.Sprintf("%dx%d", size.w, size.h), func(t *testing.T) {
			h := viewerOf(t, "guide#patterns", size.w, size.h)
			require.Equal(t, "Docs › guide", viewerPath(h))
			require.Equal(t, "PATTERNS", strings.TrimSpace(h.Row(1)))
			x, y, ok := h.Cursor()
			require.True(t, ok)
			require.Equal(t, []int{0, 1}, []int{x, y})

			// It is the first entry of the history.
			h.Press("backspace")
			require.Contains(t, h.Status(), "nothing to go back to")
		})
	}

	t.Run("near the end of the page", func(t *testing.T) {
		h := viewerOf(t, "guide#printing-results", 80, 12)
		require.Equal(t, "PRINTING RESULTS", strings.TrimSpace(h.Row(1)))

		h = viewerOf(t, "guide#printing-results", 80, 30)
		lines := viewerLines(t, "topic:guide", 80)
		viewerAt(h, lines, slices.Index(lines, viewerPad("PRINTING RESULTS", 80)), 0, len(lines)-28)
	})

	t.Run("a later resize keeps the place of the reader", func(t *testing.T) {
		h := viewerOf(t, "guide#patterns", 80, 24)
		h.Press("j", "j")
		h.Resize(80, 30)
		_, y, _ := h.Cursor()
		require.Equal(t, 3, y)
	})

	t.Run("a size that is too small comes first", func(t *testing.T) {
		h := viewerOf(t, "guide#patterns", 10, 3)
		h.Resize(80, 12)
		require.Equal(t, "PATTERNS", strings.TrimSpace(h.Row(1)))
	})
}

func TestViewerEveryThingOpens(t *testing.T) {
	for _, thing := range lookup.New(fixtureDocs()).Things() {
		for _, w := range []int{80, 40} {
			h := viewerOf(t, thing.Key(), w, 24)
			require.NotEmpty(t, strings.TrimSpace(strings.Join(viewerWindow(h), "")), "%s at %d", thing.Key(), w)
		}
	}
}

func TestViewerMoves(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 80)
	last := len(lines) - 1
	bottom := len(lines) - 10 // The window has 10 rows.
	titleEnd := len("Working with text") - 1

	h := viewerOf(t, "guide", 80, 12)
	viewerAt(h, lines, 0, 0, 0)
	steps := []struct {
		key            string
		line, col, top int
	}{
		{key: "j", line: 1},
		{key: "down", line: 2},
		{key: "k", line: 1},
		{key: "up", line: 0},
		{key: "l", col: 1},
		{key: "right", col: 2},
		{key: "h", col: 1},
		{key: "left", col: 0},
		{key: "$", col: titleEnd},
		{key: "0", col: 0},
		{key: "ctrl+d", line: 5, top: 5},
		{key: "ctrl+u"},
		{key: "space", line: 10, top: 10},
		{key: "pgup"},
		{key: "pgdown", line: 10, top: 10},
		{key: "ctrl+b"},
		{key: "ctrl+f", line: 10, top: 10},
		{key: "G", line: last, top: bottom},
		{key: "g"},
		{key: "end", line: last, top: bottom},
		{key: "home"},
	}
	for i, s := range steps {
		t.Logf("step %d: %s", i, s.key)
		h.Press(s.key)
		viewerAt(h, lines, s.line, s.col, s.top)
	}

	h.Press("j", "j", "j", "j", "j", "j", "j")
	viewerAt(h, lines, 7, 0, 0)
	h.Press("z")
	viewerAt(h, lines, 7, 0, 2)
	require.True(t, strings.HasSuffix(h.Status(), "2%"), "%q", h.Status())
}

func TestViewerScrollsToTheSide(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	lines := viewerLines(t, "topic:guide", 200)
	long := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "var report =") })
	for range long {
		h.Press("j")
	}
	_, y, _ := h.Cursor()
	text := strings.TrimRight(lines[long], " ")

	h.Press("$")
	x, _, _ := h.Cursor()
	require.Equal(t, 79, x)
	require.Equal(t, text[len(text)-80:], h.Row(y))

	h.Press("0")
	x, _, _ = h.Cursor()
	require.Zero(t, x)
	require.Equal(t, text[:80], h.Row(y))
}

func TestViewerFollowsALinkOfTheProseFromBothOfItsLines(t *testing.T) {
	// The end of the text of the status line is cut on a narrow screen.
	const status = "→ guide#patterns  Working with text"

	for _, width := range []int{80, 50} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			h := viewerOf(t, "str.replace", width, 40)
			viewerTabTo(h, "guide#patterns")
			require.True(t, strings.HasPrefix(h.Status(), status), "%q", h.Status())
			require.True(t, strings.HasPrefix(viewerWordAtCursor(h), "the"))
			_, first, _ := h.Cursor()

			h.Press("enter")
			require.Equal(t, "Docs › guide", viewerPath(h))
			require.Equal(t, "PATTERNS", strings.TrimSpace(h.Row(1)))

			// The second line of the link, from its blank start and from a cell of it.
			h.Press("backspace", "j", "0")
			_, second, _ := h.Cursor()
			require.Equal(t, first+1, second)
			require.True(t, strings.HasPrefix(h.Status(), status), "%q", h.Status())
			h.Press("l", "l", "l", "l", "l")
			require.True(t, strings.HasPrefix(h.Status(), status), "%q", h.Status())

			h.Press("enter")
			require.Equal(t, "Docs › guide", viewerPath(h))
		})
	}
}

func TestViewerCurrentLink(t *testing.T) {
	h := newHarness(t, Config{Docs: fixtureDocs(), Key: "str.replace", Colors: true}, 80, 24)
	require.Equal(t, "Top", strings.TrimSpace(h.Status()), "no link is current")

	viewerTabTo(h, "guide#patterns")
	paint := newTheme(true).Paint(look{Style: render.Underline, Link: true, Current: true})
	require.Contains(t, h.Raw(), paint.Apply("the chapter of the guide about patterns, their groups and"))
	require.Contains(t, h.Raw(), paint.Apply("the names that a replacement can use"))

	plain := newHarness(t, Config{Docs: fixtureDocs(), Key: "str.replace"}, 80, 24)
	viewerTabTo(plain, "guide#patterns")
	require.NotContains(t, plain.Raw(), paint.Apply("the names that a replacement can use"))
}

func TestViewerFollowsATypeOfASignature(t *testing.T) {
	h := viewerOf(t, "str.replace", 80, 24)
	viewerTabTo(h, "Regex")
	x, y, _ := h.Cursor()
	wantX, wantY := h.FindText("Regex, rep")
	require.Equal(t, []int{wantX, wantY}, []int{x, y})
	require.True(t, strings.HasPrefix(h.Status(), "→ Regex  Represents a compiled regular expression"), "%q", h.Status())

	h.Press("enter")
	require.Equal(t, "Docs › Regex", viewerPath(h))
	require.Equal(t, "type Regex", strings.TrimSpace(h.Row(1)))
}

func TestViewerFollowsARowOfAPackageFromItsStart(t *testing.T) {
	h := viewerOf(t, "str", 80, 24)
	h.Press("enter")
	require.True(t, strings.HasPrefix(h.Status(), "no link here"), "%q", h.Status())

	_, row := h.FindText("    replace")
	for range row - 1 {
		h.Press("j")
	}
	x, y, _ := h.Cursor()
	require.Equal(t, []int{0, row}, []int{x, y})
	require.True(t, strings.HasPrefix(h.Status(), "→ str.replace  Returns s with"), "%q", h.Status())

	h.Press("enter")
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
}

func TestViewerStepsThroughTheLinks(t *testing.T) {
	const (
		first = "→ Str  "
		last  = "→ guide  Working with text"
	)
	requireStatus := func(h *harness, prefix string) {
		h.TB.Helper()
		require.True(h.TB, strings.HasPrefix(h.Status(), prefix), "%q", h.Status())
	}

	t.Run("around the ends", func(t *testing.T) {
		h := viewerOf(t, "str", 80, 24)
		h.Press("shift+tab")
		requireStatus(h, last)
		h.Press("tab")
		requireStatus(h, first)
		h.Press("shift+tab")
		requireStatus(h, last)
	})

	t.Run("from the start of a row, which has its link as the current one", func(t *testing.T) {
		h := viewerOf(t, "str", 80, 24)
		_, row := h.FindText("    lines")
		for range row - 1 {
			h.Press("j")
		}
		requireStatus(h, "→ str.lines")
		h.Press("tab")
		requireStatus(h, "→ str.replace")
		h.Press("shift+tab", "0", "shift+tab")
		requireStatus(h, "→ str.LinesOptions")
	})

	t.Run("from between two links", func(t *testing.T) {
		h := viewerOf(t, "str", 80, 24)
		_, row := h.FindText("FUNCTIONS")
		for range row - 1 {
			h.Press("j")
		}
		h.Press("tab")
		requireStatus(h, "→ str.lines")
		h.Press("shift+tab", "shift+tab")
		requireStatus(h, first)
		h.Press("g", "j", "j", "shift+tab")
		requireStatus(h, last)
	})

	t.Run("to a link that is out of view", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 12)
		h.Press("shift+tab")
		requireStatus(h, "→ str  Works with strings")
		lines := viewerLines(t, "topic:guide", 80)
		viewerAt(h, lines, len(lines)-1, 4, len(lines)-10)
	})

	t.Run("a page with no link", func(t *testing.T) {
		h := viewerOf(t, "print", 80, 24)
		for _, key := range []string{"tab", "shift+tab"} {
			h.Press(key)
			requireStatus(h, "no links in this page")
		}
	})
}

func TestViewerHistory(t *testing.T) {
	// The screen is low, so that the windows are scrolled.
	h := viewerOf(t, "", 80, 8)
	viewerTabTo(h, "str  ")
	home := viewerShotOf(h)

	h.Press("enter")
	require.Equal(t, "Docs › str", viewerPath(h))
	viewerAt(h, viewerLines(t, "str", 80), 0, 0, 0)
	viewerTabTo(h, "str.replace")
	h.Press("l", "l")
	pkg := viewerShotOf(h)

	h.Press("enter")
	require.Equal(t, "Docs › str › str.replace", viewerPath(h))
	h.Press("ctrl+d", "ctrl+d", "j", "l", "l", "l", "l", "l", "l")
	function := viewerShotOf(h)

	for _, keys := range [][2]string{{"backspace", "L"}, {"H", "alt+right"}, {"ctrl+o", "L"}, {"alt+left", "L"}} {
		h.Press(keys[0])
		require.Equal(t, pkg, viewerShotOf(h), "back with %s", keys[0])
		h.Press(keys[1])
		require.Equal(t, function, viewerShotOf(h), "forward with %s", keys[1])
	}

	h.Press("backspace", "backspace")
	require.Equal(t, home, viewerShotOf(h))
	h.Press("backspace")
	require.True(t, strings.HasPrefix(h.Status(), "nothing to go back to"), "%q", h.Status())
	require.Equal(t, "Docs", viewerPath(h))

	h.Press("L", "L")
	require.Equal(t, function, viewerShotOf(h))
	h.Press("L")
	require.True(t, strings.HasPrefix(h.Status(), "nothing to go forward to"), "%q", h.Status())

	// A new page from the middle of the history drops what is after it.
	h.Press("backspace", "i")
	require.Equal(t, "Docs", viewerPath(h))
	h.Press("L")
	require.True(t, strings.HasPrefix(h.Status(), "nothing to go forward to"), "%q", h.Status())
	h.Press("backspace")
	require.Equal(t, "Docs › str", viewerPath(h))
}

func TestViewerArrowsOfTheHeader(t *testing.T) {
	theme := newTheme(false)
	works := func(s string) string { return theme.Paint(look{Style: render.Bold}).Apply(s) }
	dim := func(s string) string { return theme.Paint(look{Style: render.Dim}).Apply(s) }

	h := viewerOf(t, "", 80, 24)
	require.Contains(t, h.Raw(), dim("‹"))
	require.Contains(t, h.Raw(), dim("›"))
	h.Press("tab", "enter")
	require.Contains(t, h.Raw(), works("‹"))
	require.Contains(t, h.Raw(), dim("›"))
	h.Press("backspace")
	require.Contains(t, h.Raw(), dim("‹"))
	require.Contains(t, h.Raw(), works("›"))
}

func TestViewerLinkToASectionOfTheOpenPage(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	_, row := h.FindText("    guide#patterns")
	for range row - 1 {
		h.Press("j")
	}
	before := viewerShotOf(h)

	h.Press("enter")
	require.Equal(t, "Docs › guide", viewerPath(h))
	require.Equal(t, "PATTERNS", strings.TrimSpace(h.Row(1)))
	section := viewerShotOf(h)

	h.Press("backspace")
	require.Equal(t, before, viewerShotOf(h))
	h.Press("L")
	require.Equal(t, section, viewerShotOf(h))
}

func TestViewerJump(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Press("j", "j")
	before := viewerShotOf(h)
	lines := viewerLines(t, "topic:guide", 80)
	patterns := slices.Index(lines, viewerPad("PATTERNS", 80))

	h.Viewer.jump(patterns)
	viewerAt(h, lines, patterns, 0, patterns)
	h.Press("backspace")
	require.Equal(t, before, viewerShotOf(h))
}

func TestViewerUp(t *testing.T) {
	h := viewerOf(t, "str.LinesOptions.max_line_size", 80, 24)
	paths := []string{
		"Docs › str › str.LinesOptions › str.LinesOptions.max_line_size",
		"Docs › str › str.LinesOptions",
		"Docs › str",
		"Docs",
	}
	require.Equal(t, paths[0], viewerPath(h))
	for _, path := range paths[1:] {
		h.Press("u")
		require.Equal(t, path, viewerPath(h))
	}

	// On the home page "u" and "i" go to its top, and add nothing.
	lines := strings.Split(h.Frame(), "\n")
	for _, key := range []string{"u", "i"} {
		h.Press("j", "j", "l", key)
		x, y, _ := h.Cursor()
		require.Equal(t, []int{0, 1}, []int{x, y}, "after %s", key)
		require.Equal(t, lines, strings.Split(h.Frame(), "\n"), "after %s", key)
	}
	h.Press("backspace")
	require.Equal(t, "Docs › str", viewerPath(h))
}

func TestViewerOpenOfAnIdThatIsNotThere(t *testing.T) {
	h := viewerOf(t, "str", 80, 24)
	h.Press("j")
	before := viewerShotOf(h)
	h.Viewer.open("str.nothing")
	require.Equal(t, before, viewerShotOf(h))
}

func TestViewerResizeKeepsThePlace(t *testing.T) {
	const address = "https://www.rfc-editor.org/rfc/rfc3629"

	h := viewerOf(t, "guide", 100, 24)
	viewerTabTo(h, address)
	wide := viewerShotOf(h)
	require.Equal(t, "RFC", viewerWordAtCursor(h))

	t.Run("in the open page", func(t *testing.T) {
		h.TB = t
		h.Resize(50, 24)
		require.Equal(t, "RFC", viewerWordAtCursor(h))
		x, y, _ := h.Cursor()
		require.NotEqual(t, wide.X, x, "the page is laid out again")
		require.Equal(t, wide.Y, y)
		require.True(t, strings.HasPrefix(h.Status(), "→ "+address), "%q", h.Status())

		h.Resize(100, 24)
		require.Equal(t, wide, viewerShotOf(h))
	})

	t.Run("in the history", func(t *testing.T) {
		h.TB = t
		h.Press("i")
		h.Resize(50, 24)
		h.Press("backspace")
		require.Equal(t, "RFC", viewerWordAtCursor(h))
		_, y, _ := h.Cursor()
		require.Equal(t, wide.Y, y)

		h.Press("L")
		require.Equal(t, "Docs", viewerPath(h))
		h.Resize(100, 24)
		h.Press("backspace")
		require.Equal(t, wide, viewerShotOf(h))
	})
}

// TestViewerManySizesKeepThePlace changes the size many times, as dragging the
// edge of a terminal does, with the cursor at the start of each line, where the
// keys that move from line to line leave it. At another width what is there can
// be in the middle of a line, so that a place taken again at each width would go
// up the page.
func TestViewerManySizesKeepThePlace(t *testing.T) {
	var narrower, lower [][2]int
	for _, w := range []int{70, 60, 50, 40, 30, 45, 55, 65, 75, 80} {
		narrower = append(narrower, [2]int{w, 14})
	}
	for _, height := range []int{11, 8, 5, 3, 9, 14} {
		lower = append(lower, [2]int{80, height})
	}
	for name, sizes := range map[string][][2]int{
		"narrower": narrower,
		"lower":    lower,
		"both":     {{70, 12}, {55, 9}, {40, 5}, {62, 8}, {80, 14}},
	} {
		t.Run(name, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 14)
			for line := range viewerLines(t, "topic:guide", 80) {
				before := viewerShotOf(h)
				for _, size := range sizes {
					h.Resize(size[0], size[1])
				}
				require.Equal(t, before, viewerShotOf(h), "line %d", line)
				h.Press("j")
			}
		})
	}

	t.Run("in the history", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 14)
		for line := range viewerLines(t, "topic:guide", 80) {
			before := viewerShotOf(h)
			h.Press("i")
			h.Resize(47, 14)
			h.Press("backspace", "L")
			h.Resize(80, 14)
			h.Press("backspace")
			require.Equal(t, before, viewerShotOf(h), "line %d", line)
			h.Press("j")
		}
	})
}

// TestViewerSectionKeepsItsRow opens a section that is too near the end of its
// page to be at the top of a high screen. On a lower one it stays in its row, as
// the cursor always does, and does not go to the top.
func TestViewerSectionKeepsItsRow(t *testing.T) {
	for name, opened := range map[string]func(t *testing.T) *harness{
		"by the key of the command": func(t *testing.T) *harness {
			return viewerOf(t, "guide#printing-results", 100, 50)
		},
		"by a link": func(t *testing.T) *harness {
			h := viewerOf(t, "guide", 100, 50)
			viewerTabTo(h, "guide#printing-results")
			h.Press("enter")
			return h
		},
		"from the outline": func(t *testing.T) *harness {
			h := viewerOf(t, "guide#printing-results", 100, 50)
			h.Press("o", "enter")
			return h
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := opened(t)
			_, row, _ := h.Cursor()
			require.Greater(t, row, 1, "the page ends too near for the first row")

			h.Resize(100, row+4)
			_, y, _ := h.Cursor()
			require.Equal(t, row, y)

			h.Press("i")
			h.Resize(100, row+6)
			h.Press("backspace")
			_, y, _ = h.Cursor()
			require.Equal(t, row, y, "after Back")
		})
	}
}

func TestViewerMovesBetweenSizes(t *testing.T) {
	t.Run("to another place", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Resize(50, 24)
		viewerTabTo(h, "https://www.rfc-editor.org/rfc/rfc3629")
		h.Resize(80, 24)
		require.Equal(t, "RFC", viewerWordAtCursor(h))
	})

	t.Run("by the wheel, which leaves the cursor", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Press("space", "j", "j", "j", "j", "j", "j")
		before := viewerShotOf(h)
		h.Resize(50, 24)
		_, narrow, _ := h.Cursor()
		h.Wheel(false)
		h.Resize(80, 24)
		after := viewerShotOf(h)
		require.Equal(t, before.Y, narrow)
		require.Equal(t, narrow-3, after.Y, "the cursor keeps the row that the wheel gave it")

		h.Wheel(true)
		require.Equal(t, before, viewerShotOf(h), "it is on the line that it was on")
	})
}

func TestViewerCopiesAnAddressOfTheWeb(t *testing.T) {
	const address = "https://www.rfc-editor.org/rfc/rfc3629"

	h := viewerOf(t, "guide", 80, 24)
	viewerTabTo(h, address)
	h.Press("enter")
	require.Equal(t, []string{address}, h.Clipboard())
	require.True(t, strings.HasPrefix(h.Status(), "copied "+address), "%q", h.Status())
	require.Equal(t, "Docs › guide", viewerPath(h))
	h.Press("backspace")
	require.True(t, strings.HasPrefix(h.Status(), "nothing to go back to"), "%q", h.Status())
}

func TestViewerMessageIsDropped(t *testing.T) {
	h := viewerOf(t, "str", 80, 24)
	h.Press("enter")
	h.Wheel(false)
	h.Paste("text")
	require.True(t, strings.HasPrefix(h.Status(), "no link here"), "a wheel and a paste leave it")
	h.Click(0, 23)
	require.NotContains(t, h.Status(), "no link here")

	h.Press("g", "enter", "j")
	require.NotContains(t, h.Status(), "no link here")
}

func TestViewerSearchInThePage(t *testing.T) {
	requireStatus := func(h *harness, left, right string) {
		h.TB.Helper()
		require.True(h.TB, strings.HasPrefix(h.Status(), left), "%q does not start with %q", h.Status(), left)
		require.True(h.TB, strings.HasSuffix(h.Status(), "  "+right), "%q does not end with %q", h.Status(), right)
	}

	t.Run("no search", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		for _, key := range []string{"n", "N"} {
			h.Press(key)
			requireStatus(h, "no search: type / to start one", "Top")
		}
		before := viewerShotOf(h)
		h.Press("esc")
		require.NotContains(t, h.Status(), "no search")
		require.Equal(t, before.Y, viewerShotOf(h).Y)
	})

	t.Run("steps and goes around", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		before := viewerShotOf(h)
		h.Viewer.setQuery(textQuery("Output"))
		require.Equal(t, before.Y, viewerShotOf(h).Y, "the cursor does not move")
		requireStatus(h, "/Output  4 matches", "Top")

		for _, step := range []struct{ key, left string }{
			{"n", "/Output  1 of 4"},
			{"n", "/Output  2 of 4"},
			{"N", "/Output  1 of 4"},
		} {
			h.Press(step.key)
			require.Equal(t, "Output:", viewerWordAtCursor(h))
			require.True(t, strings.HasPrefix(h.Status(), step.left), "%q", h.Status())
		}

		h.Press("N")
		requireStatus(h, "search hit the top, continuing at the bottom", "4/4  "+viewerPlaceOf(h))
		h.Press("n")
		requireStatus(h, "search hit the bottom, continuing at the top", "1/4  "+viewerPlaceOf(h))
		h.Press("l")
		require.True(t, strings.HasPrefix(h.Status(), "/Output  1 of 4"), "inside the match: %q", h.Status())
		h.Press("j")
		require.True(t, strings.HasPrefix(h.Status(), "/Output  4 matches"), "%q", h.Status())
	})

	t.Run("one match", func(t *testing.T) {
		h := newHarness(t, Config{Docs: fixtureDocs(), Key: "guide", Colors: true}, 80, 24)
		h.Viewer.setQuery(textQuery("zebra"))
		requireStatus(h, "/zebra  1 match", "Top")
		h.Press("n")
		require.True(t, strings.HasPrefix(h.Status(), "/zebra  1 of 1"), "%q", h.Status())
		require.Equal(t, "zebra,", viewerWordAtCursor(h))
		require.Contains(t, h.Raw(), newTheme(true).Paint(look{Match: true}).Apply("zebra"))

		h.Press("esc")
		require.NotContains(t, h.Status(), "zebra")
		require.NotContains(t, h.Raw(), newTheme(true).Paint(look{Match: true}).Apply("zebra"))
	})

	t.Run("no match", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Viewer.setQuery(textQuery("xyzzy"))
		requireStatus(h, "/xyzzy  no match", "Top")
		h.Press("n")
		requireStatus(h, "no match: xyzzy", "-/0  Top")
	})

	t.Run("a link has the left", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Viewer.setQuery(textQuery("zebra"))
		h.Press("tab")
		requireStatus(h, "→ guide#reading-input", "-/1  Top")
	})

	t.Run("goes on in the next page", func(t *testing.T) {
		h := viewerOf(t, "", 80, 24)
		h.Viewer.setQuery(textQuery("zebra"))
		requireStatus(h, "/zebra  no match", "All")

		h.Press("tab", "enter")
		require.Equal(t, "Docs › guide", viewerPath(h))
		requireStatus(h, "/zebra  1 match", "Top")
		x, y, _ := h.Cursor()
		require.Equal(t, []int{0, 1}, []int{x, y}, "the cursor does not move by itself")
		h.Press("n")
		require.Equal(t, "zebra,", viewerWordAtCursor(h))

		h.Press("backspace")
		require.Equal(t, "Docs", viewerPath(h))
		require.True(t, strings.HasSuffix(h.Status(), "  -/0  All"), "%q", h.Status())
	})

	t.Run("after a resize", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		h.Viewer.setQuery(textQuery("zebra"))
		h.Press("n")
		h.Resize(50, 24)
		require.True(t, strings.HasPrefix(h.Status(), "/zebra  1 of 1"), "%q", h.Status())
	})

	t.Run("jumpToMatch", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		lines := viewerLines(t, "topic:guide", 80)
		require.False(t, h.Viewer.jumpToMatch(cellPos{}), "there is no search")

		h.Viewer.setQuery(textQuery("Output"))
		require.True(t, h.Viewer.jumpToMatch(cellPos{Line: 40}))
		require.True(t, strings.HasPrefix(h.Status(), "/Output  2 of 4"), "%q", h.Status())
		require.True(t, h.Viewer.jumpToMatch(cellPos{Line: len(lines) - 1}))
		require.True(t, strings.HasPrefix(h.Status(), "/Output  1 of 4"), "%q", h.Status())

		h.Viewer.setQuery(textQuery("xyzzy"))
		before := viewerShotOf(h)
		require.False(t, h.Viewer.jumpToMatch(cellPos{}))
		require.Equal(t, before, viewerShotOf(h))
	})
}

// viewerPlaceOf returns the last word of the status line, where the place in the
// page is.
func viewerPlaceOf(h *harness) string {
	h.TB.Helper()
	fields := strings.Fields(h.Status())
	require.NotEmpty(h.TB, fields)
	return fields[len(fields)-1]
}

func TestViewerTooSmall(t *testing.T) {
	h := viewerOf(t, "str.replace", 80, 24)
	viewerTabTo(h, "Regex")
	before := viewerShotOf(h)

	for _, size := range []struct{ w, h, row int }{{19, 24, 11}, {80, 4, 1}, {20, 4, 1}, {19, 5, 2}} {
		h.Resize(size.w, size.h)
		require.Equal(t, "too small", strings.TrimSpace(h.Row(size.row)))
		for y := range size.h {
			if y != size.row {
				require.Empty(t, strings.TrimSpace(h.Row(y)))
			}
		}
		_, _, ok := h.Cursor()
		require.False(t, ok)
	}

	h.Press("j", "enter", "backspace", "g", "u")
	h.Click(0, 0)
	h.Wheel(false)
	h.Paste("text")
	for _, key := range []string{"ctrl+l", "ctrl+z"} {
		_, cmd := h.Viewer.Update(tuikittest.ParseKey(key))
		require.Nil(t, cmd, key)
	}
	require.False(t, h.Quit())

	h.Resize(80, 24)
	require.Equal(t, before, viewerShotOf(h))
	h.Press("backspace")
	require.True(t, strings.HasPrefix(h.Status(), "nothing to go back to"), "%q", h.Status())

	t.Run("the text is cut", func(t *testing.T) {
		h.TB = t
		h.Resize(5, 3)
		require.Equal(t, "     \ntoo …\n     ", h.Frame())
		h.Resize(1, 1)
		require.Equal(t, "…", h.Frame())
		h.Resize(0, 0)
		require.Empty(t, h.Frame())
		h.Resize(80, 0)
		require.Empty(t, h.Frame())
	})

	t.Run("quit still works", func(t *testing.T) {
		h := viewerOf(t, "", 10, 3)
		h.Press("q")
		require.True(t, h.Quit())
	})

	t.Run("the smallest screen that works", func(t *testing.T) {
		h := viewerOf(t, "", 20, 5)
		require.Equal(t, "Bag3l documentation ", h.Row(1))
	})
}

func TestViewerKeysThatWorkEverywhere(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		h := viewerOf(t, "", 80, 24)
		require.False(t, h.Quit())
		h.Press(key)
		require.True(t, h.Quit(), key)
	}

	h := viewerOf(t, "", 80, 24)
	_, cmd := h.Viewer.Update(tuikittest.ParseKey("ctrl+l"))
	require.NotNil(t, cmd)
	require.IsType(t, tea.ClearScreen(), cmd())
	_, cmd = h.Viewer.Update(tuikittest.ParseKey("ctrl+z"))
	require.NotNil(t, cmd)
	require.IsType(t, tea.Suspend(), cmd())
}

func TestViewerUnknownMessage(t *testing.T) {
	h := viewerOf(t, "str", 80, 24)
	before := viewerShotOf(h)
	h.Send(struct{}{})
	h.Send(tea.MouseReleaseMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	require.Equal(t, before, viewerShotOf(h))
}

// viewerFakeLayer is a layer that records what the viewer asks of it.
type viewerFakeLayer struct {
	Calls  []string  // Every call but those of View.
	Shown  layerView // What View returns, but for its rows.
	Height int       // The number of rows that View returns, each as wide as Resize said.
	Done   bool      // Key and Click return false.
	OnUse  func()    // Run by Key and Click.
	width  int
}

func (f *viewerFakeLayer) Resize(w, h int) {
	f.width = w
	f.record("resize %d %d", w, h)
}

func (f *viewerFakeLayer) Key(name string, _ tea.KeyPressMsg) bool {
	f.record("key %s", name)
	return f.use()
}

func (f *viewerFakeLayer) Paste(text string) {
	f.record("paste %s", text)
}

func (f *viewerFakeLayer) Click(x, y int) bool {
	f.record("click %d %d", x, y)
	return f.use()
}

func (f *viewerFakeLayer) Wheel(rows int) {
	f.record("wheel %d", rows)
}

func (f *viewerFakeLayer) Cancel() {
	f.record("cancel")
}

func (f *viewerFakeLayer) View() layerView {
	out := f.Shown
	for range f.Height {
		out.Rows = append(out.Rows, strings.Repeat("#", f.width))
	}
	return out
}

// Taken returns the calls since the last time.
func (f *viewerFakeLayer) Taken() []string {
	calls := f.Calls
	f.Calls = nil
	return calls
}

func (f *viewerFakeLayer) record(format string, args ...any) {
	f.Calls = append(f.Calls, fmt.Sprintf(format, args...))
}

func (f *viewerFakeLayer) use() bool {
	if f.OnUse != nil {
		f.OnUse()
	}
	return !f.Done
}

// viewerRequireNoLayer requires that the keys are the page's again, and that
// gone gets none.
func viewerRequireNoLayer(h *harness, gone *viewerFakeLayer) {
	h.TB.Helper()
	gone.Taken()
	_, before, _ := h.Cursor()
	h.Press("j")
	require.Empty(h.TB, gone.Taken())
	_, after, ok := h.Cursor()
	require.True(h.TB, ok)
	require.Equal(h.TB, before+1, after)
}

func TestViewerLayerInput(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	l := &viewerFakeLayer{Height: 3}
	h.Viewer.setLayer(l)
	require.Equal(t, []string{"resize 80 22"}, l.Taken())

	h.Press("j", "q", "esc", "ctrl+c", "enter", "ctrl+l", "ctrl+z", "backspace")
	require.Equal(t, []string{"key j", "key q", "key esc", "key ctrl+c", "key enter", "key backspace"}, l.Taken())
	require.False(t, h.Quit())

	h.Paste("some text")
	require.Equal(t, []string{"paste some text"}, l.Taken())

	h.Wheel(true)
	h.Wheel(false)
	h.Send(tea.MouseWheelMsg{X: 0, Y: 1, Button: tea.MouseWheelLeft})
	require.Equal(t, []string{"wheel -3", "wheel 3"}, l.Taken())

	h.Click(0, 1)
	h.Click(79, 3)
	require.Equal(t, []string{"click 0 0", "click 79 2"}, l.Taken())

	// Other buttons do nothing, on the rows and outside them.
	for _, y := range []int{1, 10} {
		for _, button := range []tea.MouseButton{tea.MouseRight, tea.MouseMiddle, tea.MouseBackward} {
			h.Send(tea.MouseClickMsg{X: 2, Y: y, Button: button})
		}
	}
	require.Empty(t, l.Taken())

	h.Resize(40, 12)
	require.Equal(t, []string{"resize 40 10"}, l.Taken())
	h.Resize(120, 30)
	require.Equal(t, []string{"resize 80 28"}, l.Taken())
}

func TestViewerLayerClickOutside(t *testing.T) {
	cases := []struct {
		name       string
		w, x, y    int
		layerRows  int
		layerEmpty bool
	}{
		{name: "the header", w: 80, x: 0, y: 0, layerRows: 3},
		{name: "under the rows", w: 80, x: 10, y: 4, layerRows: 3},
		{name: "the status line", w: 80, x: 0, y: 23, layerRows: 3},
		{name: "beside the rows", w: 100, x: 80, y: 1, layerRows: 3},
		{name: "a layer with no rows", w: 80, x: 0, y: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := viewerOf(t, "guide", c.w, 24)
			h.Press("j")
			before := viewerShotOf(h)
			l := &viewerFakeLayer{Height: c.layerRows}
			h.Viewer.setLayer(l)
			l.Taken()

			h.Click(c.x, c.y)
			require.Equal(t, []string{"cancel"}, l.Taken())
			require.Equal(t, before, viewerShotOf(h), "it is not also a click on the page")
			viewerRequireNoLayer(h, l)
		})
	}
}

func TestViewerLayerCloses(t *testing.T) {
	t.Run("by a key", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		l := &viewerFakeLayer{Height: 3, Done: true}
		h.Viewer.setLayer(l)
		l.Taken()
		h.Press("x")
		require.Equal(t, []string{"key x"}, l.Taken())
		viewerRequireNoLayer(h, l)
	})

	t.Run("by a click", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 24)
		l := &viewerFakeLayer{Height: 3, Done: true}
		h.Viewer.setLayer(l)
		l.Taken()
		h.Click(4, 2)
		require.Equal(t, []string{"click 4 1"}, l.Taken())
		viewerRequireNoLayer(h, l)
	})

	for name, use := range map[string]func(*harness){
		"a key":   func(h *harness) { h.Press("x") },
		"a click": func(h *harness) { h.Click(0, 1) },
	} {
		t.Run("after it has opened another by "+name, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			next := &viewerFakeLayer{}
			l := &viewerFakeLayer{Height: 3, Done: true}
			l.OnUse = func() { h.Viewer.setLayer(next) }
			h.Viewer.setLayer(l)

			use(h)
			require.Equal(t, []string{"resize 80 22"}, next.Taken())
			h.Press("y")
			require.Equal(t, []string{"key y"}, next.Taken())
		})
	}
}

func TestViewerLayerFrame(t *testing.T) {
	lines := viewerLines(t, "topic:guide", 200)
	long := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "var report =") })

	for _, width := range []int{80, 100} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			h := viewerOf(t, "guide", width, 12)
			// The line that is wider than 80 cells is the first one in view.
			h.Viewer.jump(long)
			before := viewerWindow(h)
			h.Viewer.setLayer(&viewerFakeLayer{Height: 2})

			window := viewerWindow(h)
			require.Equal(t, strings.Repeat("#", 80)+before[0][80:], window[0])
			require.Equal(t, strings.Repeat("#", 80)+before[1][80:], window[1])
			require.Equal(t, before[2:], window[2:])
			if width > 80 {
				require.NotEmpty(t, strings.TrimSpace(window[0][80:]), "the page goes on beside the layer")
			}
		})
	}

	t.Run("on a narrow screen", func(t *testing.T) {
		h := viewerOf(t, "guide", 30, 12)
		h.Viewer.setLayer(&viewerFakeLayer{Height: 1})
		require.Equal(t, strings.Repeat("#", 30), viewerWindow(h)[0])
	})

	t.Run("more rows than the window has", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 8)
		l := &viewerFakeLayer{Height: 100, Shown: layerView{Status: "the status of the layer"}}
		h.Viewer.setLayer(l)
		require.Len(t, strings.Split(h.Frame(), "\n"), 8)
		for _, row := range viewerWindow(h) {
			require.Equal(t, strings.Repeat("#", 80), row)
		}
		require.Equal(t, "Docs › guide", viewerPath(h))
		require.True(t, strings.HasPrefix(h.Status(), "the status of the layer"), "%q", h.Status())

		l.Taken()
		h.Click(0, 6)
		require.Equal(t, []string{"click 0 5"}, l.Taken())
		h.Click(0, 7)
		require.Equal(t, []string{"cancel"}, l.Taken())
	})
}

func TestViewerLayerCursor(t *testing.T) {
	cases := []struct {
		name   string
		cursor layerCursor
		x, y   int
		shown  bool
	}{
		{name: "hidden"},
		{name: "in the status line", cursor: layerCursor{Shown: true, InStatus: true, X: 5}, x: 5, y: 11, shown: true},
		{name: "on a row", cursor: layerCursor{Shown: true, X: 4, Y: 2}, x: 4, y: 3, shown: true},
		{name: "on a row that is not drawn", cursor: layerCursor{Shown: true, X: 4, Y: 10}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 12)
			h.Viewer.setLayer(&viewerFakeLayer{Height: 3, Shown: layerView{Cursor: c.cursor}})
			x, y, shown := h.Cursor()
			require.Equal(t, c.shown, shown)
			require.Equal(t, []int{c.x, c.y}, []int{x, y})
		})
	}
}

func TestViewerLayerStatus(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	h.Viewer.setQuery(textQuery("zebra"))
	h.Viewer.say("a message")
	l := &viewerFakeLayer{Shown: layerView{Status: "of the layer"}}
	h.Viewer.setLayer(l)
	require.True(t, strings.HasPrefix(h.Status(), "of the layer "), "%q", h.Status())
	require.True(t, strings.HasSuffix(h.Status(), "  -/1  Top"), "%q", h.Status())

	l.Shown.Place = "42%"
	require.Equal(t, []string{"of", "the", "layer", "42%"}, strings.Fields(h.Status()))
	l.Shown.Place = ""

	l.Shown.Status = ""
	require.True(t, strings.HasPrefix(h.Status(), "a message "), "%q", h.Status())
}

func TestViewerLayerWhenTheScreenIsTooSmall(t *testing.T) {
	h := viewerOf(t, "guide", 80, 24)
	l := &viewerFakeLayer{Height: 3}
	h.Viewer.setLayer(l)
	l.Taken()

	h.Resize(19, 24)
	h.Press("j", "esc", "ctrl+l")
	h.Paste("text")
	h.Click(0, 1)
	h.Wheel(true)
	require.Empty(t, l.Taken())
	require.Equal(t, "too small", strings.TrimSpace(h.Row(11)))

	for _, key := range []string{"q", "ctrl+c"} {
		_, cmd := h.Viewer.Update(tuikittest.ParseKey(key))
		require.NotNil(t, cmd, key)
		require.IsType(t, tea.QuitMsg{}, cmd(), key)
	}
	require.Empty(t, l.Taken())

	h.Resize(80, 24)
	require.Equal(t, []string{"resize 80 22"}, l.Taken())
	require.Equal(t, strings.Repeat("#", 80), viewerWindow(h)[0])
}
