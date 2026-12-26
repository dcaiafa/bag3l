package viewer

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// helpOpened returns a harness of the guide with the help open.
func helpOpened(t *testing.T, w, h int) *harness {
	t.Helper()
	hn := viewerOf(t, "guide", w, h)
	hn.Press("?")
	return hn
}

// helpInView returns the rows that are inside the frame of the help, without the
// spaces at their end. The screen has no more than 80 columns.
func helpInView(h *harness) []string {
	h.TB.Helper()
	require.True(h.TB, strings.HasPrefix(h.Row(1), "┌ Help "), "the help is not open: %q", h.Row(1))

	var out []string
	for _, row := range viewerWindow(h)[1:] {
		if strings.HasPrefix(row, "└") {
			return out
		}
		inside := strings.TrimSuffix(strings.TrimPrefix(row, "│ "), " │")
		out = append(out, strings.TrimRight(inside, " "))
	}
	h.TB.Fatalf("the frame of the help has no end:\n%s", h.Frame())
	return nil
}

// helpAllRows scrolls the help from its start to its end, and returns all its
// rows.
func helpAllRows(h *harness) []string {
	h.TB.Helper()
	view := helpInView(h)
	out := view
	for {
		h.Press("j")
		next := helpInView(h)
		if slices.Equal(next, view) {
			return out
		}
		view = next
		out = append(out, view[len(view)-1])
	}
}

// helpKeys returns the keys of b as the help shows them.
func helpKeys(b binding) string {
	var labels []string
	for _, key := range b.Keys {
		labels = append(labels, keyLabel(key))
	}
	return strings.Join(labels, " ")
}

func TestHelpOpens(t *testing.T) {
	for name, open := range map[string]func(*harness){
		"?":             func(h *harness) { h.Press("?") },
		"f1":            func(h *harness) { h.Press("f1") },
		"in the header": func(h *harness) { h.Click(h.FindText("? help")) },
	} {
		t.Run(name, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			open(h)
			require.True(t, strings.HasPrefix(h.Row(1), "┌ Help ─"), "%q", h.Row(1))
			require.True(t, strings.HasPrefix(h.Status(), "↑↓ scroll   Esc close "), "%q", h.Status())
			_, _, shown := h.Cursor()
			require.False(t, shown)
		})
	}
}

func TestHelpShowsEveryBinding(t *testing.T) {
	t.Run("at 80 columns", func(t *testing.T) {
		rows := helpAllRows(helpOpened(t, 80, 12))
		require.Len(t, rows, len(bindings)+4)
		require.Contains(t, rows, "j ↓                        Line down")
		require.Contains(t, rows, "Backspace H Ctrl-o Alt-←   Back")

		// The column of what the keys do is three cells after the widest keys.
		column := ansi.StringWidth("Backspace H Ctrl-o Alt-←   ")
		for i, b := range bindings {
			require.True(t, strings.HasPrefix(rows[i], helpKeys(b)+" "), "%q", rows[i])
			require.True(t, strings.HasSuffix(rows[i], " "+b.Help), "%q", rows[i])
			require.Equal(t, column, ansi.StringWidth(rows[i])-ansi.StringWidth(b.Help), "%q", rows[i])
		}
		require.Equal(t, []string{
			"",
			"MOUSE",
			"Click a link to follow it, and the header to go back, forward or up.",
			"Hold Shift (Option in iTerm2) to select text.",
		}, rows[len(bindings):])
	})

	t.Run("at 40 columns", func(t *testing.T) {
		rows := helpAllRows(helpOpened(t, 40, 12))
		require.Subset(t, rows, []string{"Backspace H Ctrl-o Alt-←", "    Back"})

		// What does not fit goes on in the next row.
		i := slices.Index(rows, "z")
		require.Positive(t, i)
		require.Equal(t, []string{
			"z",
			"    Put the line of the cursor in",
			"    the middle",
			"Tab",
		}, rows[i:i+4])
		require.Equal(t, []string{
			"",
			"MOUSE",
			"Click a link to follow it, and the",
			"header to go back, forward or up.",
			"Hold Shift (Option in iTerm2) to",
			"select text.",
		}, rows[len(rows)-6:])
	})

	t.Run("beside the keys at 64 columns", func(t *testing.T) {
		rows := helpAllRows(helpOpened(t, 64, 12))
		i := slices.Index(rows, "z                          Put the line of the cursor in the")
		require.Positive(t, i)
		require.Equal(t, strings.Repeat(" ", 27)+"middle", rows[i+1])
	})

	t.Run("names of keys stay whole", func(t *testing.T) {
		rows := helpAllRows(helpOpened(t, 20, 12))
		i := slices.Index(rows, "Backspace H")
		require.Positive(t, i)
		require.Equal(t, []string{"Backspace H", "Ctrl-o Alt-←", "    Back"}, rows[i:i+3])
	})

	t.Run("nothing is lost at any width", func(t *testing.T) {
		// A word that is wider than the row is broken, so the spaces do not count.
		squeeze := func(s string) string { return strings.Join(strings.Fields(s), "") }
		want := ""
		for _, b := range bindings {
			want += squeeze(helpKeys(b) + b.Help)
		}
		want += "MOUSE" + squeeze(strings.Join(helpMouse, ""))

		for w := 20; w <= 80; w++ {
			got := squeeze(strings.Join(helpAllRows(helpOpened(t, w, 60)), ""))
			if w < 64 {
				require.Equal(t, want, got, "at %d columns", w)
			}
			require.NotContains(t, got, "…", "at %d columns", w)
		}
	})

	t.Run("two rows under 60 cells inside the frame", func(t *testing.T) {
		h := helpOpened(t, 64, 12)
		require.Equal(t, "j ↓                        Line down", helpInView(h)[0])
		h.Resize(63, 12)
		require.Equal(t, []string{"j ↓", "    Line down"}, helpInView(h)[:2])
	})
}

func TestHelpHeadingIsBold(t *testing.T) {
	h := helpOpened(t, 80, 60)
	require.Contains(t, h.Raw(), newTheme(false).Paint(look{Style: render.Bold}).Apply("MOUSE"))
}

func TestHelpIsAsHighAsItsRows(t *testing.T) {
	t.Run("in a room that has more", func(t *testing.T) {
		h := viewerOf(t, "guide", 80, 60)
		before := viewerWindow(h)
		h.Press("?")

		height := len(bindings) + 4 + 2 // The rows and the edges of the frame.
		require.Len(t, helpInView(h), height-2)
		require.Equal(t, before[height:], viewerWindow(h)[height:], "the page is under it")
	})

	t.Run("in a room that has less", func(t *testing.T) {
		h := helpOpened(t, 80, 12)
		require.Len(t, helpInView(h), 8)
		require.True(t, strings.HasPrefix(h.Row(10), "└"), "%q", h.Row(10))
	})

	t.Run("on the smallest screen", func(t *testing.T) {
		h := helpOpened(t, 20, 5)
		require.Equal(t, []string{"j ↓"}, helpInView(h))
		h.Press("j")
		require.Equal(t, []string{"    Line down"}, helpInView(h))
	})
}

func TestHelpPlace(t *testing.T) {
	h := viewerOf(t, "guide", 80, 12)
	h.Press("G")
	require.True(t, strings.HasSuffix(h.Status(), "  Bot"), "%q", h.Status())

	h.Press("?")
	for _, step := range []struct{ key, place string }{
		{"g", "Top"}, {"space", "28%"}, {"G", "Bot"},
	} {
		h.Press(step.key)
		require.True(t, strings.HasSuffix(h.Status(), "  "+step.place), "%s: %q", step.key, h.Status())
	}

	h.Resize(80, 60)
	require.True(t, strings.HasSuffix(h.Status(), "  All"), "%q", h.Status())
	h.Resize(80, 12)
	h.Press("esc")
	require.True(t, strings.HasSuffix(h.Status(), "  Bot"), "the place is the page's again: %q", h.Status())
}

func TestHelpScrolls(t *testing.T) {
	const height = 8
	all := helpAllRows(helpOpened(t, 80, 12))
	last := len(all) - height

	h := helpOpened(t, 80, 12)
	require.Equal(t, all[:height], helpInView(h))
	for i, step := range []struct {
		key string
		top int
	}{
		{"j", 1}, {"down", 2}, {"k", 1}, {"up", 0}, {"k", 0},
		{"space", 8}, {"pgdown", 16}, {"pgup", 8}, {"pgup", 0}, {"pgup", 0},
		{"space", 8}, {"space", 16}, {"space", 24}, {"space", last}, {"j", last},
		{"g", 0}, {"G", last}, {"home", 0}, {"end", last}, {"g", 0}, {"g", 0},
		{"ctrl+f", 8}, {"ctrl+b", 0}, {"ctrl+d", 4}, {"ctrl+d", 8}, {"ctrl+u", 4}, {"ctrl+u", 0},
	} {
		h.Press(step.key)
		require.Equal(t, all[step.top:step.top+height], helpInView(h), "step %d: %s", i, step.key)
	}

	t.Run("by the wheel", func(t *testing.T) {
		h := helpOpened(t, 80, 12)
		h.Wheel(false)
		require.Equal(t, all[3:3+height], helpInView(h))
		h.Wheel(true)
		require.Equal(t, all[:height], helpInView(h))
	})
}

func TestHelpStaysOpen(t *testing.T) {
	h := helpOpened(t, 80, 12)
	h.Press("j")
	before := viewerShotOf(h)

	for _, key := range []string{
		"x", "enter", "tab", "backspace", "h", "l", "0", "$", "z", "n", "u", "i", "s", "o", "/", "y", "L",
	} {
		h.Press(key)
		require.Equal(t, before, viewerShotOf(h), "the key %s", key)
	}
	h.Paste("q")
	require.Equal(t, before, viewerShotOf(h), "a paste")

	// The cells of the frame are of the help too.
	for _, cell := range []struct{ x, y int }{{0, 1}, {10, 3}, {79, 10}} {
		h.Click(cell.x, cell.y)
		require.Equal(t, before, viewerShotOf(h), "a click on %v", cell)
	}
	require.False(t, h.Quit())
}

func TestHelpCloses(t *testing.T) {
	for _, key := range []string{"esc", "q", "?", "f1", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			h := viewerOf(t, "guide", 80, 24)
			h.Press("j", "j")
			before := viewerShotOf(h)

			h.Press("?", "j", key)
			require.Equal(t, before, viewerShotOf(h))
			require.False(t, h.Quit())

			h.Press("j")
			require.Equal(t, before.Y+1, viewerShotOf(h).Y, "the keys are the page's again")
		})
	}

	t.Run("opened again it is at its start", func(t *testing.T) {
		h := helpOpened(t, 80, 12)
		first := helpInView(h)
		h.Press("space", "esc", "?")
		require.Equal(t, first, helpInView(h))
	})
}

func TestHelpClickOutside(t *testing.T) {
	h := viewerOf(t, "guide", 80, 60)
	h.Press("j")
	before := viewerShotOf(h)

	// A link of the page under the help.
	rows := strings.Split(before.Frame, "\n")
	height := len(bindings) + 4 + 2
	y := height + 1
	for y < len(rows)-1 && !strings.Contains(rows[y], "str.lines") {
		y++
	}
	x, _, found := strings.Cut(rows[y], "str.lines")
	require.True(t, found, "there is no link under the help")

	cells := map[string]struct{ x, y int }{
		"on a link":             {ansi.StringWidth(x), y},
		"on a part of the path": {6, 0},
		"on help in the header": {79, 0},
		"on the status line":    {0, 59},
	}
	for name, cell := range cells {
		h.Press("?")
		h.Click(cell.x, cell.y)
		require.Equal(t, before, viewerShotOf(h), "%s: it closes the help and no more", name)
	}

	h.Click(ansi.StringWidth(x), y)
	require.Equal(t, "Docs › str › str.lines", viewerPath(h), "the cell is of a link")
}

func TestHelpResize(t *testing.T) {
	wide := helpAllRows(helpOpened(t, 80, 12))
	narrow := helpAllRows(helpOpened(t, 40, 12))

	h := helpOpened(t, 80, 12)
	h.Press("j", "j")
	h.Resize(80, 16)
	require.Equal(t, wide[2:14], helpInView(h))

	h.Resize(40, 12)
	require.Equal(t, narrow[2:10], helpInView(h))
	h.Resize(80, 12)
	require.Equal(t, wide[2:10], helpInView(h))

	// Room for all of it leaves nothing to scroll.
	h.Resize(80, 60)
	require.Equal(t, wide, helpInView(h))
}
