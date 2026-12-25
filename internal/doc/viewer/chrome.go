package viewer

import (
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/render"
)

// The texts of the header and of the status line (sections 4.1 and 4.2 of
// specs/docs-tui.md).
const (
	chromeHome      = "Docs"     // The home page, which every path starts at.
	chromeBuiltins  = "builtins" // What a path calls the package global.
	chromeBack      = "‹"
	chromeForward   = "›"
	chromeSeparator = " › "
	chromeHelp      = "? help"
	chromeEllipsis  = "…"
)

// chromeArrowsWidth is the number of cells that the arrows take, with the space
// around them, before the path of a header starts.
const chromeArrowsWidth = 6

// chromeGap stands in a path for the crumbs that are left out of it. No thing has
// its label.
var chromeGap = crumb{Label: chromeEllipsis}

// crumb is a part of the path of the header: what is shown, and the id of the
// page that it names, which is "" for the home page.
type crumb struct{ Label, ID string }

// crumbsOf returns the path from the home page to the thing with the id (section
// 4.1 of specs/docs-tui.md), both included. A parent that the index does not have
// is left out of it. It is the home page alone for "" and for an id that the index
// does not have.
func crumbsOf(index *lookup.Index, id string) []crumb {
	crumbs := []crumb{{Label: chromeHome}}
	thing, ok := index.Thing(id)
	if !ok {
		return crumbs
	}
	for _, parentID := range chromeAncestorIDs(thing) {
		parent, ok := index.Thing(parentID)
		if ok {
			crumbs = append(crumbs, chromeCrumbOf(parent))
		}
	}
	return append(crumbs, chromeCrumbOf(thing))
}

// parentOf returns the id of the page that is above the one of id in its path,
// which is "" for the home page. The home page has none above it, and gets ""
// too.
func parentOf(index *lookup.Index, id string) string {
	crumbs := crumbsOf(index, id)
	if len(crumbs) < 2 {
		return ""
	}
	return crumbs[len(crumbs)-2].ID
}

// chromeAncestorIDs returns the ids of what is between the home page and the
// thing t in a path, the highest first.
func chromeAncestorIDs(t lookup.Thing) []string {
	switch t.Kind() {
	case lookup.KindFunc, lookup.KindConst, lookup.KindType, lookup.KindStruct:
		return []string{t.Entity().Package}
	case lookup.KindField:
		e := t.Entity()
		return []string{e.Package, strings.TrimSuffix(e.ID, "."+e.Name)}
	case lookup.KindSection:
		return []string{t.Topic().ID}
	}
	return nil
}

// chromeCrumbOf returns the crumb of the thing t.
func chromeCrumbOf(t lookup.Thing) crumb {
	label := t.Key()
	if t.Kind() == lookup.KindPackage && t.ID() == "global" {
		label = chromeBuiltins
	}
	return crumb{Label: label, ID: t.ID()}
}

// zoneKind says what a click on a zone of the header does.
type zoneKind int

// The kinds of a zone.
const (
	zoneBack zoneKind = iota
	zoneForward
	zonePage
	zoneHelp
)

// zone is a part of the header that a click is for.
type zone struct {
	From, To int // Cells [From, To) of the header.
	Kind     zoneKind
	ID       string // For zonePage.
}

// headerInfo is what a header shows.
type headerInfo struct {
	Crumbs              []crumb // Those of crumbsOf.
	CanBack, CanForward bool
}

// DrawHeader returns the header of a screen of w cells (section 4.1 of
// specs/docs-tui.md), and the zones of it that a click is for, from left to
// right. The row is exactly w cells, and "" when w is not positive.
//
// The crumbs that do not fit are left out from the left, after the first, and "…"
// stands for them. Then the label of the last one is cut. When the path does not
// fit beside "? help" even so, the latter is left out and the path has the whole
// width, and when that is too little too, the row is cut at its end.
func (t *theme) DrawHeader(h headerInfo, w int) (string, []zone) {
	// A cell stays free between the path and the help.
	path, help := chromeFitPath(h.Crumbs, w-chromeArrowsWidth-chromeWidth(chromeHelp)-1)
	if !help {
		path, _ = chromeFitPath(h.Crumbs, w-chromeArrowsWidth)
	}

	row := newChromeRow(w)
	row.Add(render.Span{Text: " "})
	row.AddZone(render.Span{Text: chromeBack, Style: chromeArrowStyle(h.CanBack)}, zoneBack, "")
	row.Add(render.Span{Text: " "})
	row.AddZone(render.Span{Text: chromeForward, Style: chromeArrowStyle(h.CanForward)}, zoneForward, "")
	row.Add(render.Span{Text: "  "})
	for i, c := range path {
		if i > 0 {
			row.Add(render.Span{Text: chromeSeparator, Style: render.Dim})
		}
		if i == len(path)-1 || c == chromeGap {
			row.Add(render.Span{Text: c.Label})
		} else {
			row.AddZone(render.Span{Text: c.Label, Link: &render.Link{ID: c.ID}}, zonePage, c.ID)
		}
	}
	if help {
		pad := w - chromeWidth(chromeHelp) - row.Width()
		row.Add(render.Span{Text: strings.Repeat(" ", pad)})
		row.AddZone(render.Span{Text: chromeHelp}, zoneHelp, "")
	}
	return t.DrawLine(row.Line(), lineOptions{Width: w}), row.Zones()
}

// chromeArrowStyle returns the style of an arrow of the header, which works when
// there is somewhere to go.
func chromeArrowStyle(works bool) render.Style {
	if works {
		return render.Bold
	}
	return render.Dim
}

// chromeFitPath returns the path of the crumbs as it is shown in room cells, and
// whether it fits in them. When it does not, the path that is returned is the
// shortest that there is. The first crumb is never left out or cut, and crumbs is
// not changed.
func chromeFitPath(crumbs []crumb, room int) ([]crumb, bool) {
	path := slices.Clone(crumbs)
	for kept := 2; kept < len(crumbs) && chromePathWidth(path) > room; kept++ {
		path = slices.Concat(crumbs[:1], []crumb{chromeGap}, crumbs[kept:])
	}

	over := chromePathWidth(path) - room
	if over > 0 && len(path) > 1 {
		last := &path[len(path)-1]
		width := chromeWidth(last.Label)
		// At least one character stays before the "…".
		shortest := glyphs(chromeLine(last.Label))[0].Width + chromeWidth(chromeEllipsis)
		if width > shortest {
			last.Label = chromeCut(last.Label, max(width-over, shortest))
		}
	}
	return path, chromePathWidth(path) <= room
}

// chromePathWidth returns the number of cells of a path, its separators included.
func chromePathWidth(path []crumb) int {
	width := 0
	for i, c := range path {
		if i > 0 {
			width += chromeWidth(chromeSeparator)
		}
		width += chromeWidth(c.Label)
	}
	return width
}

// chromeRow is a header as it is put together: the spans of its line, and the
// zones of those that a click is for.
type chromeRow struct {
	room  int // The cells of the screen. No zone passes them.
	width int // The cells of the spans.
	spans []render.Span
	zones []zone
}

// newChromeRow returns a row with nothing in it, for a screen of room cells.
func newChromeRow(room int) *chromeRow {
	return &chromeRow{room: room}
}

// Add puts span after what is there.
func (r *chromeRow) Add(span render.Span) {
	r.spans = append(r.spans, span)
	r.width += chromeWidth(span.Text)
}

// AddZone puts span after what is there, with a zone over those of its cells that
// are on the screen.
func (r *chromeRow) AddZone(span render.Span, kind zoneKind, id string) {
	from := r.width
	r.Add(span)
	if from < r.room {
		r.zones = append(r.zones, zone{From: from, To: min(r.width, r.room), Kind: kind, ID: id})
	}
}

// Width returns the number of cells of the spans, which can be more than the
// screen has.
func (r *chromeRow) Width() int {
	return r.width
}

// Line returns the spans as a line.
func (r *chromeRow) Line() render.Line {
	return render.Line{Spans: r.spans}
}

// Zones returns the zones, from left to right.
func (r *chromeRow) Zones() []zone {
	return r.zones
}

// statusInfo is what a status line shows.
type statusInfo struct {
	Left  string // What the caller chose, by the order of design 4.2.
	Count string // "2/7", or "".
	Place string
}

// DrawStatus returns the status line of a screen of w cells (section 4.2 of
// specs/docs-tui.md), which is exactly w cells, and "" when w is not positive.
// Left is cut so that two cells are free before the count and the place, which
// end at the right edge. When those do not fit, the row is them, cut at its end.
func (t *theme) DrawStatus(s statusInfo, w int) string {
	const gap = "  "

	right := s.Place
	if s.Count != "" {
		right = s.Count + gap + s.Place
	}
	left := chromeCut(s.Left, w-chromeWidth(right)-len(gap))

	row := right
	pad := w - chromeWidth(left) - chromeWidth(right)
	if pad >= 0 {
		row = left + strings.Repeat(" ", pad) + right
	}
	return t.DrawLine(chromeLine(row), lineOptions{Width: w})
}

// linkText returns what says where the link l goes (section 4.2 of
// specs/docs-tui.md): an arrow, and the key and the summary of its target, or its
// address when it is of the web.
func linkText(index *lookup.Index, l *render.Link) string {
	const arrow = "→ "

	if l.URL != "" {
		return arrow + l.URL
	}
	target, ok := index.Thing(l.ID)
	if !ok {
		return arrow + l.ID
	}
	summary := render.Summary(target)
	if summary == "" {
		return arrow + target.Key()
	}
	return arrow + target.Key() + "  " + summary
}

// chromeLine returns the line of the text, with no style.
func chromeLine(text string) render.Line {
	return render.Line{Spans: []render.Span{{Text: text}}}
}

// chromeWidth returns the number of cells that text is drawn in.
func chromeWidth(text string) int {
	return newPageLine(chromeLine(text)).Width()
}

// chromeCut returns text when it is drawn in room cells, and otherwise the longest
// start of it that does with "…" after it. It is "" when the text does not fit
// and there is no cell for the "…". A wide character is not cut in half, so what
// is returned can be a cell narrower than room.
func chromeCut(text string, room int) string {
	if chromeWidth(text) <= room {
		return text
	}
	kept := room - chromeWidth(chromeEllipsis)
	if kept < 0 {
		return ""
	}
	var b strings.Builder
	for _, g := range glyphs(chromeLine(text)) {
		if g.Col+g.Width > kept {
			break
		}
		b.WriteString(g.Text)
	}
	b.WriteString(chromeEllipsis)
	return b.String()
}
