package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Region is what Compose draws for one slot of a Screen: the border with its title row, and the
// lines of the pane in front inside it.
type Region struct {
	// Rect is the border-inclusive rectangle of the slot (Slot.Rect, or the zoomed one). A region
	// that does not lie inside the frame is not drawn.
	Rect Rect

	// Tabs are the labels written on the top border, as Screen.Tabs returns them. A region
	// without labels has a plain top border: the status bar.
	Tabs []Tab

	// Focused is set for the one region that has the focus: its border is drawn in the colors
	// of BorderFocus, and the label of its front tab in reverse video.
	Focused bool

	// Lines are the content of the region, one string for each row inside the border
	// (Slot.Content): the View of the pane in front, split into lines. Each should be as wide as
	// the content, and there should be one for each row; Compose pads or cuts a line that is not
	// as wide, and leaves blank the rows that are missing, so that a mistake of a pane cannot
	// break the frame. A line may set styles with escape sequences (a Paint), and Compose resets
	// the style at its end. A line break in a line is removed.
	Lines []string
}

// Box drawing: each cell of a border holds the arms that leave it, and the rune is that of the
// box drawing character with those arms.
const (
	armUp uint8 = 1 << iota
	armDown
	armLeft
	armRight
)

// boxRune maps the arms of a border cell to the box drawing rune that has them.
var boxRune = [16]rune{
	0:                                    ' ',
	armUp:                                '│',
	armDown:                              '│',
	armUp | armDown:                      '│',
	armLeft:                              '─',
	armRight:                             '─',
	armLeft | armRight:                   '─',
	armDown | armRight:                   '┌',
	armDown | armLeft:                    '┐',
	armUp | armRight:                     '└',
	armUp | armLeft:                      '┘',
	armUp | armDown | armRight:           '├',
	armUp | armDown | armLeft:            '┤',
	armDown | armLeft | armRight:         '┬',
	armUp | armLeft | armRight:           '┴',
	armUp | armDown | armLeft | armRight: '┼',
}

// reset ends the style that the content of a region may have left open, so that it cannot color
// the border cells after it.
const reset = "\x1b[m"

// canvas is the borders of a frame: for each cell, the arms that leave it, and whether it is
// next to the focused region.
type canvas struct {
	w, h  int
	arms  []uint8
	focus []bool
}

// newCanvas returns a canvas of w by h cells, with no borders.
func newCanvas(w, h int) *canvas {
	return &canvas{w: w, h: h, arms: make([]uint8, w*h), focus: make([]bool, w*h)}
}

// AddRect adds the border of r. The arms are added to those that the cells have: two regions
// that share a line make a plain line, and a line that ends on another one makes the tee, or
// the cross, that joins them.
func (c *canvas) AddRect(r Rect) {
	x1, y1 := r.X+r.W-1, r.Y+r.H-1
	for x := r.X; x <= x1; x++ {
		var arms uint8
		if x > r.X {
			arms |= armLeft
		}
		if x < x1 {
			arms |= armRight
		}
		top, bottom := arms, arms
		if x == r.X || x == x1 {
			top |= armDown
			bottom |= armUp
		}
		c.arms[r.Y*c.w+x] |= top
		c.arms[y1*c.w+x] |= bottom
	}
	for y := r.Y + 1; y < y1; y++ {
		c.arms[y*c.w+r.X] |= armUp | armDown
		c.arms[y*c.w+x1] |= armUp | armDown
	}
}

// MarkFocus marks the border of r as the one of the focused region.
func (c *canvas) MarkFocus(r Rect) {
	x1, y1 := r.X+r.W-1, r.Y+r.H-1
	for x := r.X; x <= x1; x++ {
		c.focus[r.Y*c.w+x] = true
		c.focus[y1*c.w+x] = true
	}
	for y := r.Y + 1; y < y1; y++ {
		c.focus[y*c.w+r.X] = true
		c.focus[y*c.w+x1] = true
	}
}

// IsPlainLine reports whether the cell is a stretch of horizontal line: not a corner, a tee,
// a cross or the end of a vertical line. A title can be written over it.
func (c *canvas) IsPlainLine(x, y int) bool {
	return c.arms[y*c.w+x] == armLeft|armRight
}

// Emit writes the border cells of the row y from the column from up to, but not including, to.
// The paint is switched only where it changes.
func (c *canvas) Emit(sb *strings.Builder, th *Theme, y, from, to int) {
	var cur Paint
	for x := from; x < to; x++ {
		arms := c.arms[y*c.w+x]
		var p Paint
		switch {
		case arms == 0:
		case c.focus[y*c.w+x]:
			p = th.BorderFocus
		default:
			p = th.Border
		}
		if p != cur {
			sb.WriteString(cur.Close())
			sb.WriteString(p.Open())
			cur = p
		}
		sb.WriteRune(boxRune[arms])
	}
	sb.WriteString(cur.Close())
}

// segment is a piece of a row of the frame that is not made of border cells: the title of a
// region, or a line of its content.
type segment struct {
	x0, w int
	text  string
}

// Compose draws the regions into a frame of w columns and h rows: h lines, joined by "\n", each
// w cells wide. It is the whole View of the root model, but for the overlays that it puts over
// the frame.
//
// Panes are separated by a single line, not by two: the border of a region is drawn on a canvas
// that holds the arms of every border cell, so that a line that two regions share is drawn once
// and a line that ends on another one is drawn with the tee that joins them (┬ ┴ ├ ┤ ┼). The
// labels of each region are written on its top border, in reverse video when the region has the
// focus (an attribute, so that NO_COLOR does not take it away), and never over a corner or a
// junction; the lines of the content are written between the borders.
//
// th is the theme, which the root model makes once: nil makes a DefaultTheme for the call.
func Compose(w, h int, regions []Region, th *Theme) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if th == nil {
		th = DefaultTheme()
	}
	c := newCanvas(w, h)
	var drawn []*Region
	for i := range regions {
		r := &regions[i]
		inside := r.Rect.X >= 0 && r.Rect.Y >= 0 && r.Rect.X+r.Rect.W <= w && r.Rect.Y+r.Rect.H <= h
		if r.Rect.W < 2 || r.Rect.H < 2 || !inside {
			continue
		}
		drawn = append(drawn, r)
		c.AddRect(r.Rect)
	}
	for _, r := range drawn {
		if r.Focused {
			c.MarkFocus(r.Rect)
		}
	}

	var sb strings.Builder
	sb.Grow(w*h + 16*h)
	var segs []segment
	for y := 0; y < h; y++ {
		if y > 0 {
			sb.WriteByte('\n')
		}
		segs = segs[:0]
		for _, r := range drawn {
			if y == r.Rect.Y {
				seg, ok := titleSegment(c, th, r)
				if ok {
					segs = append(segs, seg)
				}
			}
			content := r.Rect.Inset(1)
			if !content.Empty() && y >= content.Y && y < content.Y+content.H {
				var line string
				i := y - content.Y
				if i < len(r.Lines) {
					line = r.Lines[i]
				}
				segs = append(segs, segment{x0: content.X, w: content.W, text: fitLine(line, content.W) + reset})
			}
		}
		sort.SliceStable(segs, func(i, j int) bool { return segs[i].x0 < segs[j].x0 })
		x := 0
		for _, seg := range segs {
			if seg.x0 < x {
				continue
			}
			c.Emit(&sb, th, y, x, seg.x0)
			sb.WriteString(seg.text)
			x = seg.x0 + seg.w
		}
		c.Emit(&sb, th, y, x, w)
	}
	return sb.String()
}

// titleSegment returns the title row of r: its labels, with a space before the first and after
// the last, written where Tab.X says. A label is cut where it would reach a corner or a junction
// of the border, and the ones after it are left out.
func titleSegment(c *canvas, th *Theme, r *Region) (segment, bool) {
	if len(r.Tabs) == 0 {
		return segment{}, false
	}
	start := r.Tabs[0].X - 1
	if start < r.Rect.X+1 {
		return segment{}, false
	}
	// The labels end before limit, where the space that ends the title is.
	limit := r.Rect.X + r.Rect.W - 2
	for x := r.Rect.X + 1; x < r.Rect.X+r.Rect.W-1; x++ {
		if !c.IsPlainLine(x, r.Rect.Y) {
			limit = min(limit, x-1)
			break
		}
	}
	var sb strings.Builder
	sb.WriteByte(' ')
	cur := r.Tabs[0].X
	for _, t := range r.Tabs {
		if t.X < cur || t.X >= limit {
			continue
		}
		text := t.Text
		if ansi.StringWidth(text) > limit-t.X {
			text = ansi.Truncate(text, limit-t.X, "")
		}
		w := ansi.StringWidth(text)
		if w == 0 {
			continue
		}
		sb.WriteString(strings.Repeat(" ", t.X-cur))
		sb.WriteString(tabPaint(th, r.Focused, t.Active, len(r.Tabs) > 1).Apply(text))
		cur = t.X + w
	}
	if cur == r.Tabs[0].X {
		return segment{}, false
	}
	sb.WriteByte(' ')
	return segment{x0: start, w: cur + 1 - start, text: sb.String()}, true
}

// tabPaint returns the paint of a label. The label of the focused region, or of its front tab, is
// in reverse video; the front tab of a slot of several panes that does not have the focus is bold,
// and the tabs that are behind are faint.
func tabPaint(th *Theme, focused, active, grouped bool) Paint {
	if grouped && !active {
		return th.TabInactive
	}
	switch {
	case focused:
		return th.TitleFocus
	case grouped:
		return th.TabActive
	}
	return th.Title
}

// fitLine returns line, a line of content, made exactly w cells wide: cut where it is wider,
// and padded with spaces where it is narrower. The line breaks that it may have are removed.
func fitLine(line string, w int) string {
	if strings.ContainsAny(line, "\r\n") {
		line = strings.NewReplacer("\r", "", "\n", "").Replace(line)
	}
	width := ansi.StringWidth(line)
	if width > w {
		line = ansi.Truncate(line, w, "")
		width = ansi.StringWidth(line)
	}
	if width < w {
		line += strings.Repeat(" ", w-width)
	}
	return line
}

// TooSmallFrame returns the frame of a terminal smaller than MinWidth by MinHeight (spec 16.1):
// h lines of w cells, with "too small: need 30x8" in the middle of the screen, cut if the line
// is shorter than the message. th is the theme, as for Compose.
func TooSmallFrame(w, h int, th *Theme) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	if th == nil {
		th = DefaultTheme()
	}
	msg := ansi.Truncate(fmt.Sprintf("too small: need %dx%d", MinWidth, MinHeight), w, "")
	width := ansi.StringWidth(msg)
	left := (w - width) / 2
	var sb strings.Builder
	for y := 0; y < h; y++ {
		if y > 0 {
			sb.WriteByte('\n')
		}
		if y != (h-1)/2 {
			sb.WriteString(strings.Repeat(" ", w))
			continue
		}
		sb.WriteString(strings.Repeat(" ", left))
		sb.WriteString(th.Bold.Apply(msg))
		sb.WriteString(strings.Repeat(" ", w-left-width))
	}
	return sb.String()
}
