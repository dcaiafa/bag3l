package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// PaneID names a pane. The values are what a key map spells in Binding.Panes and what the
// layout engine places; they are lower case and have no spaces, so that a configuration file
// can write them. What the user sees is the title of the pane (Pane.Title, with the number
// that Screen.Number gives it), not the PaneID.
type PaneID string

// The panes of the debugger (spec 16.1), and the status bar, which the layout places but
// which is not a pane: it has no number and cannot be focused.
const (
	PaneSource      PaneID = "source"      // The source of the selected frame.
	PaneDisassembly PaneID = "disassembly" // The instructions of the function of the selected frame.
	PaneVariables   PaneID = "variables"   // The tree of Locals, Captures, Globals and Registers.
	PaneWatch       PaneID = "watch"       // The watch expressions.
	PaneILStack     PaneID = "ilstack"     // The operand stack of the selected frame.
	PaneStack       PaneID = "stack"       // The frames of the selected coroutine.
	PaneCoroutines  PaneID = "coroutines"  // The coroutines.
	PaneBreakpoints PaneID = "breakpoints" // The breakpoints.
	PaneOutput      PaneID = "output"      // The output of the debuggee.
	PaneConsole     PaneID = "console"     // The command prompt and its results.

	// PaneStatus is the status bar: one row at the bottom of every layout, with no title.
	PaneStatus PaneID = "status"
)

// focusablePanes is every PaneID that is a pane.
var focusablePanes = []PaneID{
	PaneSource, PaneDisassembly, PaneVariables, PaneWatch, PaneILStack, PaneStack,
	PaneCoroutines, PaneBreakpoints, PaneOutput, PaneConsole,
}

// isPane reports whether id is one of the panes: a PaneID that can have the focus.
func isPane(id PaneID) bool {
	for _, p := range focusablePanes {
		if p == id {
			return true
		}
	}
	return false
}

// Names of the predefined layouts (spec 16.1), as `layout NAME` spells them.
const (
	// LayoutDefault is the layout of the spec's first mockup: Source, Variables, Watch, the tabbed
	// Stack, Coroutines and Breakpoints, and the tabbed Console and Output.
	LayoutDefault = "default"

	// LayoutIL is the layout of IL mode: the code area is split between Source and Disassembly,
	// and IL Stack takes the place of Watch.
	LayoutIL = "il"

	// LayoutWide is the code (Source) and the console, and nothing else.
	LayoutWide = "wide"

	// LayoutData gives most of the screen to Variables.
	LayoutData = "data"
)

// LayoutNames returns the names of the predefined layouts, in the order of the spec.
func LayoutNames() []string {
	return []string{LayoutDefault, LayoutIL, LayoutWide, LayoutData}
}

// The sizes of terminal at which the layouts change (spec 16.1). "Narrower than 80 columns or
// shorter than 20 rows, only code and console are shown" means that either is enough, and the
// layouts stack "below 90 columns" (the spec gives that number).
const (
	// MinWidth and MinHeight are the smallest terminal that shows anything: on a smaller one
	// the screen says "too small: need 30x8" (see TooSmallFrame).
	MinWidth  = 30
	MinHeight = 8

	minimalBelowW = 80
	minimalBelowH = 20
	stackBelowW   = 90
)

// SizeClass says how much of a layout a terminal of a given size can show.
type SizeClass int

const (
	// SizeFull shows the layout as the spec draws it: 90 columns or more, and 20 rows or more.
	SizeFull SizeClass = iota

	// SizeStacked is 80 to 89 columns and 20 rows or more: the same panes, stacked vertically
	// (the code on top, Variables beside the tabbed area, then the console), and Watch is one of
	// the tabs.
	SizeStacked

	// SizeMinimal is narrower than 80 columns or shorter than 20 rows, down to MinWidth by
	// MinHeight: only the code (Source; Disassembly in the il layout), the console, and the
	// status bar.
	SizeMinimal

	// SizeTooSmall is smaller than MinWidth by MinHeight: nothing is placed.
	SizeTooSmall
)

// classify returns the SizeClass of a terminal of w columns and h rows.
func classify(w, h int) SizeClass {
	switch {
	case w < MinWidth || h < MinHeight:
		return SizeTooSmall
	case w < minimalBelowW || h < minimalBelowH:
		return SizeMinimal
	case w < stackBelowW:
		return SizeStacked
	}
	return SizeFull
}

// Rect is a rectangle of cells of the terminal. X and Y are the column and the row of its top-left
// cell, which is (0, 0) for the whole screen; W and H are its width and its height, in cells.
type Rect struct {
	X, Y, W, H int
}

// Inset returns r shrunk by n cells on every side. Its size is never negative.
func (r Rect) Inset(n int) Rect {
	return Rect{X: r.X + n, Y: r.Y + n, W: max(r.W-2*n, 0), H: max(r.H-2*n, 0)}
}

// Contains reports whether the cell (x, y) is in r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Empty reports whether r has no cells.
func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// Slot is an area of the screen that holds one pane, or several that share it as tabs.
//
// Which tab of a slot is in front is state of the root model, not of the layout: a slot only says
// which panes are in it.
type Slot struct {
	// Rect includes the border of the slot, which neighbors share: two slots side by side overlap
	// in the one column of the line between them, and the top row of a slot is the bottom row of
	// the slot above. The pane draws inside Content.
	Rect Rect

	// Panes are the panes of the slot, in tab order: one for an ordinary pane, several for a
	// tabbed area. The status bar has a slot of its own, with PaneStatus.
	Panes []PaneID
}

// Content returns the cells inside the border of s: the area that a pane draws in, and the size
// that its SetSize is given. The panes of a slot that are not in front are given it too.
func (s Slot) Content() Rect {
	return s.Rect.Inset(1)
}

// Focusable reports whether the panes of s can have the focus: all slots can, but the one of the
// status bar.
func (s Slot) Focusable() bool {
	return len(s.Panes) > 0 && s.Panes[0] != PaneStatus
}

// Dir is a direction in which the focus moves (Ctrl-w h, j, k and l).
type Dir int

const (
	DirLeft  Dir = iota // Ctrl-w h.
	DirDown             // Ctrl-w j.
	DirUp               // Ctrl-w k.
	DirRight            // Ctrl-w l.
)

// ParseDir returns the direction that the Arg of a ActFocusDir action names: "left", "down", "up"
// or "right".
func ParseDir(s string) (Dir, bool) {
	switch s {
	case "left":
		return DirLeft, true
	case "down":
		return DirDown, true
	case "up":
		return DirUp, true
	case "right":
		return DirRight, true
	}
	return 0, false
}

// Tab is one label of the title row of a slot, which is the top border of the slot.
type Tab struct {
	// Pane is the pane the label belongs to.
	Pane PaneID

	// Text is the label as it is drawn: the number of the pane, a space, and its title; or only
	// the number, or the title cut short, when the row is too narrow for all the labels.
	Text string

	// X is the column of the first cell of the label. The row is Slot.Rect.Y. A click on the
	// cells [X, X+W) of that row is a click on the label.
	X int

	// W is the number of cells that Text takes.
	W int

	// Active is set on the label of the tab that is in front. The only label of a slot with a
	// single pane is active.
	Active bool
}

// tabGap is the number of cells between two labels of a title row.
const tabGap = 2

// Screen is a layout placed on a terminal of a given size, as Arrange makes it. It is the
// geometry of the screen, and what follows from it: which panes there are in reading order and
// their numbers, where the focus goes from a pane, and what the title row of each slot says. It
// holds no state of the user (the focus, the tab in front, the zoom): the root model keeps
// them, and asks the Screen. A Screen does not change after it is made; a resize makes another.
//
// The panes of a Screen are numbered in reading order, which is the order of the Slots and,
// within a slot, of its tabs, including the tabs that are not in front (spec 16.1). The
// numbers are those of the title of a pane and what Ctrl-w 1 to 9 select.
type Screen struct {
	layout string
	class  SizeClass
	w, h   int
	slots  []Slot
	ring   []PaneID
}

// Arrange places the layout called name on a terminal of w columns and h rows. The name is one
// of LayoutNames; any other is an error. A terminal smaller than MinWidth by MinHeight is not an
// error: the Screen has the class SizeTooSmall and no slots, and the root shows TooSmallFrame.
//
// The panes that the layout leaves out at that size (the layouts show fewer panes as the
// terminal shrinks) are not in the Screen: they have no number and no slot. The root must not
// give them the focus, and must move the focus to a pane of the Screen if it was on one of them.
func Arrange(name string, w, h int) (*Screen, error) {
	build, ok := layouts[name]
	if !ok {
		return nil, fmt.Errorf("unknown layout %q: the layouts are %s", name, strings.Join(LayoutNames(), ", "))
	}
	s := &Screen{layout: name, class: classify(w, h), w: w, h: h}
	if s.class == SizeTooSmall {
		return s, nil
	}
	build(s.class).Place(Rect{W: w, H: h}, &s.slots)
	for _, slot := range s.slots {
		if slot.Focusable() {
			s.ring = append(s.ring, slot.Panes...)
		}
	}
	return s, nil
}

// Layout returns the name of the layout, as it was given to Arrange.
func (s *Screen) Layout() string {
	return s.layout
}

// Size returns the width and the height of the terminal, in cells.
func (s *Screen) Size() (w, h int) {
	return s.w, s.h
}

// Class returns how much of the layout the size of the terminal shows.
func (s *Screen) Class() SizeClass {
	return s.class
}

// Slots returns the slots, in reading order, which is the order of the numbers of their panes.
// The slot of the status bar is the last. The slice must not be modified.
func (s *Screen) Slots() []Slot {
	return s.slots
}

// SlotOf returns the index in Slots of the slot that holds the pane.
func (s *Screen) SlotOf(id PaneID) (int, bool) {
	for i, slot := range s.slots {
		for _, p := range slot.Panes {
			if p == id {
				return i, true
			}
		}
	}
	return 0, false
}

// Panes returns every pane that can have the focus, in reading order, the tabs that are not in
// front included. Tab and Shift-Tab walk it (see Cycle), and the Nth is the pane that Ctrl-w N
// selects. The slice must not be modified.
func (s *Screen) Panes() []PaneID {
	return s.ring
}

// Number returns the number of the pane (1 for the first of Panes), or 0 if the pane is not in
// the Screen.
func (s *Screen) Number(id PaneID) int {
	for i, p := range s.ring {
		if p == id {
			return i + 1
		}
	}
	return 0
}

// PaneByNumber returns the pane that has the number n, which Number gives.
func (s *Screen) PaneByNumber(n int) (PaneID, bool) {
	if n < 1 || n > len(s.ring) {
		return "", false
	}
	return s.ring[n-1], true
}

// Cycle returns the pane delta places after from in Panes, wrapping around: 1 is Tab, and -1 is
// Shift-Tab. If from is not in the Screen it returns the first pane for a positive delta and the
// last for a negative one. It reports false only if the Screen has no pane.
func (s *Screen) Cycle(from PaneID, delta int) (PaneID, bool) {
	n := len(s.ring)
	if n == 0 {
		return "", false
	}
	for i, p := range s.ring {
		if p == from {
			return s.ring[((i+delta)%n+n)%n], true
		}
	}
	if delta < 0 {
		return s.ring[n-1], true
	}
	return s.ring[0], true
}

// Neighbor returns the slot that the focus goes to from the slot slot (an index of Slots) in the
// direction dir (Ctrl-w h, j, k, l): among the slots that touch that side of the slot, the
// top-most for left and right, and the left-most for up and down. The root focuses the tab that
// is in front in the slot that it returns. It reports false if no slot touches that side. The
// status bar is not a candidate.
func (s *Screen) Neighbor(slot int, dir Dir) (int, bool) {
	if slot < 0 || slot >= len(s.slots) {
		return 0, false
	}
	cur := s.slots[slot].Rect
	best := -1
	for i, other := range s.slots {
		if i == slot || !other.Focusable() || !touches(cur, other.Rect, dir) {
			continue
		}
		if best < 0 || comesBefore(other.Rect, s.slots[best].Rect, dir) {
			best = i
		}
	}
	return best, best >= 0
}

// touches reports whether o is on the side dir of r: it shares the line that borders r on that
// side, and has cells beside r's.
func touches(r, o Rect, dir Dir) bool {
	switch dir {
	case DirRight:
		return o.X == r.X+r.W-1 && overlaps(r.Y+1, r.Y+r.H-1, o.Y+1, o.Y+o.H-1)
	case DirLeft:
		return o.X+o.W-1 == r.X && overlaps(r.Y+1, r.Y+r.H-1, o.Y+1, o.Y+o.H-1)
	case DirDown:
		return o.Y == r.Y+r.H-1 && overlaps(r.X+1, r.X+r.W-1, o.X+1, o.X+o.W-1)
	case DirUp:
		return o.Y+o.H-1 == r.Y && overlaps(r.X+1, r.X+r.W-1, o.X+1, o.X+o.W-1)
	}
	return false
}

// overlaps reports whether the ranges [a0, a1) and [b0, b1) have a cell in common.
func overlaps(a0, a1, b0, b1 int) bool {
	return max(a0, b0) < min(a1, b1)
}

// comesBefore reports whether a is a better choice than b to move the focus to in the
// direction dir: higher for left and right, and more to the left for up and down.
func comesBefore(a, b Rect, dir Dir) bool {
	if dir == DirLeft || dir == DirRight {
		return a.Y < b.Y
	}
	return a.X < b.X
}

// Zoom returns the Screen to draw while the slot slot (an index of Slots) is zoomed (Ctrl-w z):
// the slot, with its tabs, fills the terminal but for the status bar, which stays. Its Slots are
// the zoomed slot and the status bar, and are what to draw and to size the panes with. The
// numbers of the panes, Panes and Cycle are those of s, so that the numbers do not change while
// zoomed: the root keeps moving the focus with s, and leaves the zoom when the focus goes to a
// pane that is not in the slot. If slot is not the index of a slot that can have the focus, Zoom
// returns s.
func (s *Screen) Zoom(slot int) *Screen {
	if slot < 0 || slot >= len(s.slots) || !s.slots[slot].Focusable() {
		return s
	}
	z := *s
	zoomed := s.slots[slot]
	z.slots = nil
	bottom := s.h
	var status []Slot
	for _, other := range s.slots {
		if !other.Focusable() {
			status = append(status, other)
			bottom = other.Rect.Y + 1 // The border above the status bar is shared.
		}
	}
	zoomed.Rect = Rect{W: s.w, H: bottom}
	z.slots = append([]Slot{zoomed}, status...)
	return &z
}

// Tabs returns the labels of the title row of the slot slot (an index of Slots): one for each of
// its panes, in tab order, or just the one of a slot with a single pane. active is the pane in
// front (the first of the slot, if it is not one of them). title returns the title of a pane
// (Pane.Title), without its number, which comes from the Screen; it may be nil. A title may
// have text of the debuggee in it (a file name), so it is sanitized here (SanitizeText).
//
// A label is the number, a space and the title, as in "4 Stack"; the labels of a slot are
// separated by two spaces. When they do not fit in the width of the slot, the labels of the tabs
// that are not in front shrink to the number and the title cut to five cells, with an ellipsis if
// it was longer ("5 Coro…"); then to the number alone; and, if even that is too wide, the label
// of the front tab is cut, with an ellipsis. The label of a slot with a single pane is cut the
// same way. Tabs returns nil for the status bar, which has no title.
func (s *Screen) Tabs(slot int, active PaneID, title func(PaneID) string) []Tab {
	if slot < 0 || slot >= len(s.slots) || !s.slots[slot].Focusable() {
		return nil
	}
	sl := s.slots[slot]
	first := sl.Rect.X + 2 // After the corner and a space.
	avail := sl.Rect.W - 4 // Less the corners, and the space on each side of the labels.
	if avail < 1 {
		return nil
	}
	n := len(sl.Panes)
	front := 0
	for i, p := range sl.Panes {
		if p == active {
			front = i
		}
	}
	numbers := make([]int, n)
	titles := make([]string, n)
	labels := make([]string, n)
	for i, p := range sl.Panes {
		numbers[i] = s.Number(p)
		if title != nil {
			titles[i] = SanitizeText(title(p))
		}
		labels[i] = tabLabel(numbers[i], titles[i])
	}
	if n > 1 && stripWidth(labels) > avail {
		for i := range labels {
			if i != front {
				labels[i] = tabLabel(numbers[i], shortTitle(titles[i]))
			}
		}
		if stripWidth(labels) > avail {
			for i := range labels {
				if i != front {
					labels[i] = strconv.Itoa(numbers[i])
				}
			}
		}
	}
	width := stripWidth(labels)
	if width > avail {
		others := width - ansi.StringWidth(labels[front])
		labels[front] = ansi.Truncate(labels[front], max(avail-others, 1), "…")
	}
	tabs := make([]Tab, 0, n)
	x := first
	for i, p := range sl.Panes {
		text := labels[i]
		w := ansi.StringWidth(text)
		if x+w > first+avail {
			text = ansi.Truncate(text, first+avail-x, "")
			w = ansi.StringWidth(text)
			if w == 0 {
				break
			}
		}
		tabs = append(tabs, Tab{Pane: p, Text: text, X: x, W: w, Active: i == front})
		x += w + tabGap
	}
	return tabs
}

// tabLabel returns the label of a tab: its number and its title.
func tabLabel(number int, title string) string {
	if title == "" {
		return strconv.Itoa(number)
	}
	return strconv.Itoa(number) + " " + title
}

// shortTitle returns title cut to five cells, with an ellipsis if it was longer: what a tab that is
// not in front shows when the row is narrow.
func shortTitle(title string) string {
	return ansi.Truncate(title, 5, "…")
}

// stripWidth returns the width of the labels and the gaps between them.
func stripWidth(labels []string) int {
	w := tabGap * (len(labels) - 1)
	for _, l := range labels {
		w += ansi.StringWidth(l)
	}
	return w
}

// axis is the direction in which a node lays out its children.
type axis int

const (
	axisRow axis = iota // Side by side.
	axisCol             // One above the other.
)

// noLimit is the maximum size of a node that has none.
const noLimit = 1 << 30

// node is one node of a layout tree. A node with Kids is a container, which lays them out along
// its Axis; one without is a leaf, which holds a pane, or several that share the area as tabs.
// The size of a node is that of its content, the cells between the borders, along the axis of
// its parent: a fixed Size, or else a share of what the fixed sizes leave, in proportion to
// Weight, that stays between Min and Max.
type node struct {
	Axis   axis
	Weight int // The share of the space that the fixed sizes leave; 0 is 1.
	Size   int // A fixed size; 0 for none. It overrides Weight, Min and Max.
	Min    int // The least size that the layout would like, which gives way if there is no room; 0 for none.
	Max    int // The largest size; 0 for none.
	Panes  []PaneID
	Kids   []*node
}

// leaf returns a node that holds the panes: one, or several that are tabs.
func leaf(weight int, panes ...PaneID) *node {
	return &node{Weight: weight, Panes: panes}
}

// row returns a container that puts its kids side by side.
func row(weight int, kids ...*node) *node {
	return &node{Axis: axisRow, Weight: weight, Kids: kids}
}

// col returns a container that puts its kids one above the other.
func col(weight int, kids ...*node) *node {
	return &node{Axis: axisCol, Weight: weight, Kids: kids}
}

// WithLimits sets the least and the largest size of n, and returns n.
func (n *node) WithLimits(least, largest int) *node {
	n.Min, n.Max = least, largest
	return n
}

// Fixed sets the size of n, and returns n.
func (n *node) Fixed(size int) *node {
	n.Size = size
	return n
}

// Place lays n out inside r, whose borders are included, and appends the leaves to out, in
// reading order. A container with k kids has k+1 lines of border along its axis, and the
// neighbors share them: the kid i starts on the line where the kid i-1 ends.
func (n *node) Place(r Rect, out *[]Slot) {
	if len(n.Kids) == 0 {
		*out = append(*out, Slot{Rect: r, Panes: n.Panes})
		return
	}
	extent, pos := r.W, r.X
	if n.Axis == axisCol {
		extent, pos = r.H, r.Y
	}
	sizes := n.distribute(extent - (len(n.Kids) + 1))
	for i, kid := range n.Kids {
		span := sizes[i] + 2
		if n.Axis == axisRow {
			kid.Place(Rect{X: pos, Y: r.Y, W: span, H: r.H}, out)
		} else {
			kid.Place(Rect{X: r.X, Y: pos, W: r.W, H: span}, out)
		}
		pos += sizes[i] + 1
	}
}

// weight returns the weight of n, which is at least 1.
func (n *node) weight() int {
	return max(n.Weight, 1)
}

// minOn returns the least size of the content of n along ax, the axis of its parent, that it
// needs to show anything: one cell for a leaf; for a container, what its kids need along its own
// axis, with the lines between them, or what each of them does along the other. Min is not part
// of it: it is what the layout would like, and gives way when there is no room.
func (n *node) minOn(ax axis) int {
	m := 1
	if len(n.Kids) > 0 {
		m = 0
		for _, kid := range n.Kids {
			if n.Axis == ax {
				m += kid.minOn(ax)
			} else {
				m = max(m, kid.minOn(ax))
			}
		}
		if n.Axis == ax {
			m += len(n.Kids) - 1 // The lines between the kids.
		}
	}
	return m
}

// limit returns the largest size of n.
func (n *node) limit() int {
	if n.Max > 0 {
		return n.Max
	}
	return noLimit
}

// distribute divides total cells, the content of a container, among its kids and returns their
// sizes, which always add up to total. A kid with a fixed Size gets it. The others share what is
// left in proportion to their weights, but each gets at least what its contents need (and Min,
// when every kid can have its Min) and at most Max: a kid whose share is beyond a limit is given
// the limit, and the others share the rest, as in CSS flexbox. The cells that the division leaves
// over go to the last kids first. When the kids cannot fit in total the largest give up cells,
// and the sizes go below what is needed; the layouts have no such sizes.
func (n *node) distribute(total int) []int {
	k := len(n.Kids)
	sizes := make([]int, k)
	if total <= 0 {
		return sizes
	}
	lo := make([]int, k)
	hi := make([]int, k)
	free := make([]bool, k)
	remaining, weights := total, 0
	for i, kid := range n.Kids {
		lo[i], hi[i] = kid.minOn(n.Axis), kid.limit()
		if kid.Size > 0 {
			sizes[i] = kid.Size
			remaining -= kid.Size
			continue
		}
		free[i] = true
		weights += kid.weight()
	}
	// Min is what a kid would like to have, and it does, if the others can still be shown.
	wanted := 0
	for i, kid := range n.Kids {
		if free[i] {
			wanted += max(lo[i], kid.Min)
		}
	}
	if wanted <= remaining {
		for i, kid := range n.Kids {
			lo[i] = max(lo[i], kid.Min)
		}
	}

	// Freeze the kids whose share is beyond a limit, until the shares of the rest are within
	// theirs. A share is remaining*weight/weights; it is compared as a multiple of 1/weights, to
	// stay in integers.
	freeze := func(kids []int, bound []int) {
		for _, i := range kids {
			sizes[i] = bound[i]
			free[i] = false
			remaining -= bound[i]
			weights -= n.Kids[i].weight()
		}
	}
	for weights > 0 {
		var tooSmall, tooLarge []int
		var shortfall, excess int
		for i, kid := range n.Kids {
			if !free[i] {
				continue
			}
			share := remaining * kid.weight()
			switch {
			case share < lo[i]*weights:
				tooSmall = append(tooSmall, i)
				shortfall += lo[i]*weights - share
			case share > hi[i]*weights:
				tooLarge = append(tooLarge, i)
				excess += share - hi[i]*weights
			}
		}
		if len(tooSmall) == 0 && len(tooLarge) == 0 {
			break
		}
		// Where the limits take more than they give back, freeze the kids that are too
		// small; where they give back more, the kids that are too large.
		if shortfall >= excess {
			freeze(tooSmall, lo)
		}
		if excess >= shortfall {
			freeze(tooLarge, hi)
		}
	}
	if weights > 0 {
		shared := max(remaining, 0)
		given := 0
		for i, kid := range n.Kids {
			if free[i] {
				sizes[i] = shared * kid.weight() / weights
				given += sizes[i]
			}
		}
		for i := k - 1; i >= 0 && given < shared; i-- {
			if free[i] && sizes[i] < hi[i] {
				sizes[i]++
				given++
			}
		}
	}

	// What the rounding and the limits left over, or took too much of, is settled here, so
	// that the sizes add up to total.
	diff := total
	for _, size := range sizes {
		diff -= size
	}
	for ; diff > 0; diff-- {
		sizes[n.receiver(sizes, hi)]++
	}
	for ; diff < 0; diff++ {
		sizes[n.donor(sizes, lo)]--
	}
	return sizes
}

// receiver returns the kid that gets a cell that is left over: the last that is not fixed and has
// not reached its largest size, or else the last that is not fixed, or else the last.
func (n *node) receiver(sizes, hi []int) int {
	last := len(n.Kids) - 1
	for i := last; i >= 0; i-- {
		if n.Kids[i].Size == 0 && sizes[i] < hi[i] {
			return i
		}
	}
	for i := last; i >= 0; i-- {
		if n.Kids[i].Size == 0 {
			return i
		}
	}
	return last
}

// donor returns the kid that gives up a cell when the sizes add up to too much: the one that is
// the furthest above the size that it needs; if none is above it, the largest; and a kid with a
// fixed size only when there is no other.
func (n *node) donor(sizes, lo []int) int {
	best, bestScore := -1, 0
	for pass := 0; pass < 3 && best < 0; pass++ {
		for i, kid := range n.Kids {
			if sizes[i] <= 0 || (pass < 2 && kid.Size > 0) {
				continue
			}
			score := sizes[i]
			if pass == 0 {
				score = sizes[i] - lo[i]
			}
			if score > 0 && (best < 0 || score > bestScore) {
				best, bestScore = i, score
			}
		}
	}
	return best
}

// consoleArea returns the node of the tabbed Console and Output: about a sixth of the height,
// from 3 to 8 rows.
func consoleArea(weight int) *node {
	return leaf(weight, PaneConsole, PaneOutput).WithLimits(3, 8)
}

// statusBar returns the node of the status bar: one row.
func statusBar() *node {
	return leaf(1, PaneStatus).Fixed(1)
}

// minimalLayout returns the layout of a terminal that is too small for more than the code
// and the console.
func minimalLayout(code PaneID) *node {
	return col(1, leaf(5, code), consoleArea(1), statusBar())
}

// layouts maps the name of each predefined layout to the function that builds its tree for a
// SizeClass. Each call builds a new tree.
var layouts = map[string]func(SizeClass) *node{
	LayoutDefault: defaultLayout,
	LayoutIL:      ilLayout,
	LayoutWide:    wideLayout,
	LayoutData:    dataLayout,
}

// defaultLayout is the layout of the spec: the code on the left and the data on the right, the
// tabbed Console and Output below them, and the status bar.
func defaultLayout(class SizeClass) *node {
	switch class {
	case SizeMinimal:
		return minimalLayout(PaneSource)
	case SizeStacked:
		return col(1,
			leaf(4, PaneSource),
			row(3,
				leaf(1, PaneVariables),
				leaf(1, PaneStack, PaneWatch, PaneCoroutines, PaneBreakpoints)),
			consoleArea(2),
			statusBar())
	}
	return col(1,
		row(5,
			leaf(5, PaneSource),
			col(3,
				leaf(4, PaneVariables),
				leaf(1, PaneWatch),
				leaf(3, PaneStack, PaneCoroutines, PaneBreakpoints))),
		consoleArea(1),
		statusBar())
}

// ilLayout is the layout of IL mode. Its code area is Source above Disassembly, and the borders
// between the two rows of the area meet at the same column, where they make a cross.
func ilLayout(class SizeClass) *node {
	switch class {
	case SizeMinimal:
		return minimalLayout(PaneDisassembly)
	case SizeStacked:
		return col(1,
			leaf(2, PaneSource),
			leaf(4, PaneDisassembly),
			row(3,
				leaf(1, PaneVariables),
				leaf(1, PaneILStack, PaneStack, PaneCoroutines, PaneBreakpoints)),
			consoleArea(2),
			statusBar())
	}
	return col(1,
		col(5,
			row(1,
				leaf(5, PaneSource),
				leaf(3, PaneVariables)),
			row(3,
				leaf(5, PaneDisassembly),
				col(3,
					leaf(3, PaneILStack),
					leaf(2, PaneStack, PaneCoroutines, PaneBreakpoints)))),
		consoleArea(1),
		statusBar())
}

// wideLayout is the code and the console, at any size.
func wideLayout(SizeClass) *node {
	return minimalLayout(PaneSource)
}

// dataLayout gives most of the screen to Variables, with Source and the tabbed Stack,
// Coroutines and Breakpoints above it.
func dataLayout(class SizeClass) *node {
	switch class {
	case SizeMinimal:
		return minimalLayout(PaneSource)
	case SizeStacked:
		return col(1,
			leaf(2, PaneSource),
			leaf(4, PaneVariables),
			row(2,
				leaf(1, PaneWatch),
				leaf(1, PaneStack, PaneCoroutines, PaneBreakpoints)),
			consoleArea(2),
			statusBar())
	}
	return col(1,
		col(5,
			row(2,
				leaf(5, PaneSource),
				leaf(3, PaneStack, PaneCoroutines, PaneBreakpoints)),
			row(3,
				leaf(3, PaneVariables),
				leaf(1, PaneWatch))),
		consoleArea(1),
		statusBar())
}
