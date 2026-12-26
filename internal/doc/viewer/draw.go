package viewer

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/render"
)

// lineOptions says which cells of a line are drawn, and what is marked in them.
type lineOptions struct {
	Left, Width int          // The cells [Left, Left+Width) are drawn.
	Current     *render.Link // The current link, or nil.
	Matches     []cellRange  // Those of this line; Line is not looked at.
	Selected    bool         // The whole row is in reverse video, to its end.
}

// LookOf returns the look of the glyph g of span.
func (o lineOptions) LookOf(span render.Span, g glyph) look {
	// The current link is told apart by its pointer, since two links to one target
	// are two links. A selected row is in reverse video as the current link is, so
	// that a cell of both is not reversed twice.
	return look{
		Style: span.Style,
		Link:  span.Link != nil,
		Match: slices.ContainsFunc(o.Matches, func(m cellRange) bool {
			return max(g.Col, m.From) < min(g.Col+g.Width, m.To)
		}),
		Current: o.Selected || (span.Link != nil && span.Link == o.Current),
	}
}

// DrawLine returns the cells of l that o asks for, with their looks (sections
// 5.2, 5.4 and 9.1 of specs/docs-tui.md). It is exactly o.Width cells, padded
// with spaces when the line ends before, and "" when o.Width is not positive. Of
// a wide character that an edge cuts, the cells in view are spaces. A link to the
// web is a hyperlink too.
func (t *theme) DrawLine(l render.Line, o lineOptions) string {
	if o.Width <= 0 {
		return ""
	}
	runs := newDrawRuns(t)
	right := o.Left + o.Width
	end := o.Left // The column that the line is drawn up to.
	for _, g := range glyphs(l) {
		from, to := max(g.Col, o.Left), min(g.Col+g.Width, right)
		if from >= to {
			continue
		}
		text := g.Text
		if to-from < g.Width {
			text = strings.Repeat(" ", to-from)
		}
		span := l.Spans[g.Span]
		var web *render.Link
		if span.Link != nil && span.Link.URL != "" {
			web = span.Link
		}
		runs.Add(o.LookOf(span, g), web, text)
		end = to
	}
	if end < right {
		runs.Add(look{Current: o.Selected}, nil, strings.Repeat(" ", right-end))
	}
	return runs.String()
}

// drawRuns is a line as it is drawn: cells that are side by side and alike are
// written as one run.
type drawRuns struct {
	theme *theme
	out   strings.Builder // The runs that are done.
	run   strings.Builder // The text of the one that grows.
	look  look            // Its look.
	web   *render.Link    // Its link to the web, or nil.
}

// newDrawRuns returns a line with nothing in it yet, which t paints.
func newDrawRuns(t *theme) *drawRuns {
	return &drawRuns{theme: t}
}

// Add puts text after what is there. web is the link of the text when it has a
// URL, and nil otherwise: two such links are two hyperlinks, even when they look
// the same.
func (r *drawRuns) Add(l look, web *render.Link, text string) {
	if l != r.look || web != r.web {
		r.flush()
		r.look, r.web = l, web
	}
	r.run.WriteString(text)
}

// String returns the line. Nothing is added after it.
func (r *drawRuns) String() string {
	r.flush()
	return r.out.String()
}

// flush paints the run that grows and puts it after those that are done. The
// hyperlink goes around the paint, whose reset does not end it.
func (r *drawRuns) flush() {
	if r.run.Len() == 0 {
		return
	}
	s := r.theme.Paint(r.look).Apply(r.run.String())
	if r.web != nil {
		s = ansi.SetHyperlink(r.web.URL) + s + ansi.ResetHyperlink()
	}
	r.out.WriteString(s)
	r.run.Reset()
}
