package viewer

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/dcaiafa/bag3l/internal/tuikit"
)

// look is what a cell is. Its paint has the looks of all of it, since a Paint
// cannot hold another.
type look struct {
	Style                render.Style
	Link, Match, Current bool
}

// theme is how the cells of the viewer look (sections 5.2, 7.6 and 9.1 of
// specs/docs-tui.md), in the 16 ANSI colors, which the terminal's own theme sets.
// It is not safe for concurrent use.
type theme struct {
	colors bool
	paints map[look]tuikit.Paint
}

// newTheme returns a theme. With colors false no paint has a color, all keep their
// attributes, and a match is italic too.
func newTheme(colors bool) *theme {
	return &theme{colors: colors, paints: make(map[look]tuikit.Paint)}
}

// Paint returns the paint of l, which is the zero Paint for a cell with nothing
// to show. It is made once for each look and kept, since it is asked for every
// run of every frame.
func (t *theme) Paint(l look) tuikit.Paint {
	p, ok := t.paints[l]
	if !ok {
		p = t.compile(l)
		t.paints[l] = p
	}
	return p
}

// compile makes the paint of l. The style comes first, then the link, the match
// and the current link, each laid over what is before it: the attributes add up,
// and the last color wins. render.Underline is left out, since a link is shown by
// l.Link.
func (t *theme) compile(l look) tuikit.Paint {
	st := lipgloss.NewStyle().
		Bold(l.Style&(render.Bold|render.Keyword) != 0).
		Faint(l.Style&(render.Dim|render.Comment) != 0).
		Italic(l.Style&(render.Italic|render.Comment) != 0)

	var fg color.Color
	switch {
	case l.Style&render.Keyword != 0:
		fg = lipgloss.Magenta
	case l.Style&render.String != 0:
		fg = lipgloss.Green
	case l.Style&(render.Code|render.Number) != 0:
		fg = lipgloss.Cyan
	}
	if l.Link {
		st = st.Underline(true)
		fg = lipgloss.BrightBlue
	}
	if l.Match {
		st = st.Bold(true).Underline(true)
		if !t.colors {
			// A type in a signature is a bold link, which has the other two already.
			st = st.Italic(true)
		}
		fg = lipgloss.Yellow
	}
	if l.Current {
		st = st.Reverse(true)
	}
	if t.colors && fg != nil {
		st = st.Foreground(fg)
	}
	return tuikit.NewPaint(st)
}
