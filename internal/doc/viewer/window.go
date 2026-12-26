package viewer

import (
	"math"
	"strconv"
)

// windowEndCol is the wanted column that is the end of every line.
const windowEndCol = math.MaxInt

// window is the cursor on a page and the part of the page that is in view
// (sections 4 and 6.1 of specs/docs-tui.md). It draws nothing. The cursor is
// always at the start of a glyph, or at column 0 of an empty line, its line is
// always in view, and the window never goes past the end of a page that is
// longer than it.
type window struct {
	page   *page
	w, h   int
	cursor cellPos
	top    int
	// want is the column that the moves from line to line try to put the cursor
	// in, so that a short line on the way does not lose it.
	want int
}

// newWindow returns a window of w by h cells at the start of p. A size smaller
// than 1 is taken as 1.
func newWindow(p *page, w, h int) *window {
	n := &window{page: p}
	n.SetSize(w, h)
	return n
}

// Page returns the page that the window is on.
func (n *window) Page() *page {
	return n.page
}

// Cursor returns the position of the cursor.
func (n *window) Cursor() cellPos {
	return n.cursor
}

// Top returns the first line in view.
func (n *window) Top() int {
	return n.top
}

// Left returns the first column in view: the least that shows the whole of the
// glyph under the cursor. It follows the cursor, so that a line that is too wide
// scrolls back as soon as the cursor allows.
func (n *window) Left() int {
	return max(0, n.glyphEnd()-n.w)
}

// SetSize changes the size of the window. The first line in view stays where it
// is, unless the cursor or the end of the page does not allow it.
func (n *window) SetSize(w, h int) {
	n.w, n.h = max(w, 1), max(h, 1)
	n.scrollToCursor()
}

// MoveTo puts the cursor at the glyph nearest to pos, and scrolls the least that
// shows it.
func (n *window) MoveTo(pos cellPos) {
	n.put(pos)
	n.scrollToCursor()
}

// JumpTo is MoveTo, but for a line that is out of view, which goes to the middle
// of the window so that what is around it can be read.
func (n *window) JumpTo(pos cellPos) {
	n.put(pos)
	if n.cursor.Line < n.top || n.cursor.Line >= n.top+n.h {
		n.Center()
	}
}

// ShowAtTop puts the cursor at column 0 of line, and the line first in the
// window, or as near to it as the end of the page allows.
func (n *window) ShowAtTop(line int) {
	n.put(cellPos{Line: line})
	n.top = n.clampTop(n.cursor.Line)
}

// Restore puts the cursor at pos and the line top first in the window. When the
// two do not go together, it scrolls the least that shows the cursor. A cursor
// that is at pos already keeps the wanted column.
func (n *window) Restore(pos cellPos, top int) {
	if pos != n.cursor {
		n.put(pos)
	}
	n.top = top
	n.scrollToCursor()
}

// Down moves the cursor by lines, up when negative, and keeps the wanted column.
func (n *window) Down(lines int) {
	n.cursor = n.onLine(n.cursor.Line + lines)
	n.scrollToCursor()
}

// Right moves the cursor by characters in its line, left when cells is negative,
// and stops at either end of the line. A wide character and a tab are one step
// each.
func (n *window) Right(cells int) {
	if cells == 0 {
		return
	}
	for ; cells > 0; cells-- {
		end := n.glyphEnd()
		if end >= n.page.LineWidth(n.cursor.Line) {
			break
		}
		n.cursor.Col = end
	}
	for ; cells < 0 && n.cursor.Col > 0; cells++ {
		n.cursor = n.page.Snap(cellPos{Line: n.cursor.Line, Col: n.cursor.Col - 1})
	}
	n.want = n.cursor.Col
}

// LineStart puts the cursor at the start of its line.
func (n *window) LineStart() {
	n.put(cellPos{Line: n.cursor.Line})
}

// LineEnd puts the cursor at the last character of its line. The moves from line
// to line that follow it keep the cursor at the end.
func (n *window) LineEnd() {
	n.want = windowEndCol
	n.cursor = n.onLine(n.cursor.Line)
}

// HalfPage moves the window and the cursor by half of its height, down when dir
// is 1 and up when it is -1.
func (n *window) HalfPage(dir int) {
	n.turn(dir * max(n.h/2, 1))
}

// FullPage moves the window and the cursor by its height, down when dir is 1 and
// up when it is -1.
func (n *window) FullPage(dir int) {
	n.turn(dir * n.h)
}

// ToTop puts the cursor at the start of the first line.
func (n *window) ToTop() {
	n.MoveTo(cellPos{})
}

// ToBottom puts the cursor at the start of the last line.
func (n *window) ToBottom() {
	n.MoveTo(cellPos{Line: n.page.Len() - 1})
}

// Center puts the line of the cursor in the middle of the window, or as near to
// it as the ends of the page allow.
func (n *window) Center() {
	n.top = n.clampTop(n.cursor.Line - n.h/2)
}

// Scroll moves the window by lines, up when negative. The cursor stays where it
// is until its line leaves the window, which takes it along.
func (n *window) Scroll(lines int) {
	n.top = n.clampTop(n.top + lines)
	n.cursor = n.onLine(min(max(n.cursor.Line, n.top), n.top+n.h-1))
}

// Place returns where the window is in the page: "All" when the whole page is in
// view, "Top" or "Bot" at its ends, and how far it is from the first to the
// second otherwise, such as "42%".
func (n *window) Place() string {
	return scrollPlace(n.top, n.maxTop())
}

// scrollPlace returns how the status line says where a view is that has the row
// top first, when last is the farthest that it can scroll to: "All" when there is
// nowhere to scroll, "Top" or "Bot" at the ends, and how far it is from the first
// to the second otherwise, such as "42%".
func scrollPlace(top, last int) string {
	switch {
	case last == 0:
		return "All"
	case top == 0:
		return "Top"
	case top == last:
		return "Bot"
	}
	return strconv.Itoa(top*100/last) + "%"
}

// put puts the cursor at the glyph nearest to pos, and makes its column the
// wanted one.
func (n *window) put(pos cellPos) {
	n.cursor = n.page.Snap(pos)
	n.want = n.cursor.Col
}

// onLine returns where the cursor goes on the line i: the glyph at the wanted
// column, and the last one of a line that is shorter.
func (n *window) onLine(i int) cellPos {
	return n.page.Snap(cellPos{Line: i, Col: n.want})
}

// turn moves the window and the cursor by lines. Each of the two stops at its
// own end, so that the cursor reaches the first and the last line.
func (n *window) turn(lines int) {
	n.top = n.clampTop(n.top + lines)
	n.cursor = n.onLine(n.cursor.Line + lines)
}

// scrollToCursor scrolls the least that has the line of the cursor in view, and
// the end of the page no higher than the end of the window.
func (n *window) scrollToCursor() {
	n.top = n.clampTop(min(max(n.top, n.cursor.Line-n.h+1), n.cursor.Line))
}

// clampTop returns the first line in view nearest to top that the page allows.
func (n *window) clampTop(top int) int {
	return min(max(top, 0), n.maxTop())
}

// maxTop returns the first line in view when the window is at the end of the
// page.
func (n *window) maxTop() int {
	return max(0, n.page.Len()-n.h)
}

// glyphEnd returns the column after the glyph under the cursor, and 0 on an
// empty line.
func (n *window) glyphEnd() int {
	width := n.page.LineWidth(n.cursor.Line)
	// A glyph covers the columns that snap to where it starts.
	col := n.cursor.Col + 1
	for col < width && n.page.Snap(cellPos{Line: n.cursor.Line, Col: col}).Col == n.cursor.Col {
		col++
	}
	return min(col, width)
}
