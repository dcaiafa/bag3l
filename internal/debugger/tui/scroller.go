package tui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// ScrollerConfig is the input to NewScroller. It is not retained.
type ScrollerConfig struct {
	// Env is the Env that the pane was made with, and is required: the Scroller paints with its
	// theme, and asks it for the search prompt and for the messages of the status bar.
	Env *Env

	// Row draws row i and is required. It returns one line, in the colors of its own (Paint), with
	// the text of the debuggee in it sanitized already: the Scroller does not look at it. w is the
	// width of the window, for a row that wants to fill it; the line may be wider (the Scroller cuts
	// it at the horizontal offset) or narrower (it pads it). It does not paint the cursor or the
	// matches of the search: the Scroller does, and draws the cursor row without the colors of the
	// line, which reverse video would turn into backgrounds. It is called for the rows in view each
	// time that the pane is drawn, so a row that costs something to make is made once, by the pane.
	Row func(i, w int) string

	// Text returns the plain text of row i, which the search looks in. It is called for every row
	// when the search looks for its matches (once after SetRows), and for the rows in view when they
	// are drawn, so it returns what the pane has and does not draw. It is the text that Row draws,
	// without the colors and without the gutter (SetGutter), since a match is painted where it is
	// found in it; "" for a row whose text is not known. Nil means that the pane has no search:
	// search.start is declined.
	Text func(i int) string

	// Follow keeps the end of a log in view (the Output and Console panes): while the cursor is on
	// the last row, it stays on the last row when rows are added (Grow, SetRows). Moving the cursor
	// off the last row stops it, and moving it back (G, or the wheel down to the end) starts it again.
	Follow bool

	// NoHScroll leaves nav.left and nav.right to the pane: the Scroller declines them and never
	// scrolls sideways. A tree has them collapse and expand a node.
	NoHScroll bool
}

// Scroller is the viewport that the panes which show rows share (a listing, a log, a list of frames,
// the rows of a tree), so that "navigation in any pane" (spec 16.3) is the same in all of them. It keeps
// the cursor row, the window (the first row in view and the horizontal offset) and the search, carries
// out the navigation actions with their counts, and draws the window. The pane keeps the rows: it says
// how many there are (SetRows, Grow), and how to draw and to read one (ScrollerConfig).
//
// A pane embeds a *Scroller, which gives it SetSize, SetFocused, Handle, View and StatusHint as Pane and
// StatusHinter want them (it adds ID, Title and Update), or holds one and calls it. Its constructor makes
// the Scroller once the pane exists, since the callbacks are about the pane's rows:
//
//	p := &framesPane{}
//	p.Scroller = NewScroller(ScrollerConfig{
//		Env:  env,
//		Row:  func(i, w int) string { return p.frames[i] },
//		Text: func(i int) string { return p.frames[i] },
//	})
//
// What is left to the pane: Handle takes its own actions first and gives the rest to Scroller.Handle,
// returning its answer, so that the pane declines what the Scroller declines; Update calls SetRows when
// rows change, Grow when some are added at the end, and SetCursor to put the cursor on a row of its data
// (the selected frame); HandleMouse calls ScrollBy(ev.Delta) for the wheel, and SetCursor(lo + ev.Y) for
// a click, lo being the first row of Visible; and it fetches the rows of Visible, and no others.
//
// The state is always in range: the cursor is on a row (0 if there are none) and in the window, and the
// window does not go past the first or the last row. A Scroller is for the goroutine of the program.
type Scroller struct {
	env       *Env
	theme     *Theme
	row       func(i, w int) string
	text      func(i int) string
	follow    bool
	noHScroll bool

	w, h    int // The size of the window.
	focused bool
	gutter  int // The cells at the left of a row that do not scroll sideways.
	n       int // The number of rows.
	cursor  int // 0 <= cursor < n, or 0 with no rows.
	top     int // The first row of the window.
	x       int // The horizontal offset of what follows the gutter, in cells.

	// The search: the text typed, its matcher, and which of the first scanned rows match it.
	pattern string
	re      *regexp.Regexp
	found   []int
	scanned int
	gone    int // The rows that DropHead dropped, which found and scanned do not know of yet: see matches.
}

// NewScroller returns a Scroller with no rows and no size. It panics if cfg has no Env or no Row.
func NewScroller(cfg ScrollerConfig) *Scroller {
	if cfg.Env == nil || cfg.Row == nil {
		panic("tui: a Scroller needs an Env and a Row")
	}
	return &Scroller{
		env: cfg.Env, theme: cfg.Env.Theme(), row: cfg.Row, text: cfg.Text,
		follow: cfg.Follow, noHScroll: cfg.NoHScroll,
	}
}

// SetSize gives the size of the window, in cells, which is what Pane.SetSize is given: it may be 0 in a
// dimension. The window stays over rows and on the cursor.
func (s *Scroller) SetSize(w, h int) {
	s.w, s.h = max(w, 0), max(h, 0)
	s.fix()
}

// SetFocused says whether the pane has the focus: the cursor row is in reverse video only if it has.
func (s *Scroller) SetFocused(focused bool) { s.focused = focused }

// SetGutter says that the first n cells of every row are a gutter (line numbers, marks) that does not
// scroll sideways. Text leaves it out. It is 0 until this is called.
func (s *Scroller) SetGutter(n int) { s.gutter = max(n, 0) }

// SetRows says that there are n rows now, and that any of them may have changed. The cursor stays on
// its row number, in range, and the search looks at all the rows again.
func (s *Scroller) SetRows(n int) {
	s.setCount(n)
	s.found, s.scanned, s.gone = nil, 0, 0
}

// Grow says that k rows were added at the end, and the others did not change: a log. The search looks
// at the new rows only, and with Follow a cursor on the last row goes on to the new last row.
func (s *Scroller) Grow(k int) { s.setCount(s.n + max(k, 0)) }

// DropHead says that the first k rows are gone and the others moved up to take their place: the row
// that was row k is row 0 now. It is how a log that keeps its last rows only (the Output pane) gives up
// its oldest as new ones come at the end (Grow), and it keeps the view of a reader who has scrolled up
// where it is: the window and the cursor move up with their rows, so the same rows stay in view for as
// long as they are there, and a window or a cursor whose rows are gone is at the first row. The search
// forgets the matches in the rows that are gone and keeps the others, as they were found: no row is
// looked at again. A log that adds rows and drops rows at once calls Grow first: a reader whose rows are
// all gone is then at the first row that is left, and is not taken to the end by Follow, as it would be
// if the rows were dropped before. It takes a few steps whatever the search has found: the matches are
// brought up to date when the search is next used (matches).
func (s *Scroller) DropHead(k int) {
	k = min(max(k, 0), s.n)
	if k == 0 {
		return
	}
	s.n -= k
	s.cursor = max(s.cursor-k, 0)
	s.top = max(s.top-k, 0)
	if s.re != nil {
		s.gone += k
	}
	s.fix()
}

func (s *Scroller) setCount(n int) {
	atEnd := s.cursor >= s.n-1
	s.n = max(n, 0)
	if s.follow && atEnd {
		s.cursor = s.n - 1
	}
	s.fix()
}

// Cursor returns the row that the cursor is on: 0 if there are no rows.
func (s *Scroller) Cursor() int { return s.cursor }

// SetCursor puts the cursor on row i (the nearest row, if i is out of range) and scrolls to show it:
// not at all if the row is in the window, by the least if it is near, and else to the middle, as vim
// does for a jump.
func (s *Scroller) SetCursor(i int) {
	s.cursor = s.clamp(i)
	s.top = s.topFor(s.cursor)
	s.fix()
}

// EnsureVisible scrolls to show row i as SetCursor does, but leaves the cursor on its row, unless the
// window no longer has it: then it goes to the nearest row that is in the window.
func (s *Scroller) EnsureVisible(i int) { s.scrollTo(s.topFor(s.clamp(i))) }

// Center scrolls to put row i in the middle of the window (near the first and the last row it cannot:
// the window does not go past them), and moves the cursor as EnsureVisible does. Center(Cursor()) is "zz".
func (s *Scroller) Center(i int) { s.scrollTo(s.clamp(i) - s.height()/2) }

// Visible returns the rows that the window shows, lo <= i < hi: none if the window or the rows are
// empty. A pane fetches and draws these and no others.
func (s *Scroller) Visible() (lo, hi int) { return s.top, min(s.top+s.h, s.n) }

// ScrollBy scrolls the window by delta rows, down if it is positive, as far as the rows allow: the
// wheel (PaneMouse.Delta is plus or minus WheelLines). As in vim, the cursor stays on its row while the
// row is in the window, and goes to the nearest row that is when the window leaves it behind, so it is
// never out of view. With Follow, scrolling down to the last row puts the cursor on it: it follows again.
func (s *Scroller) ScrollBy(delta int) {
	s.scrollTo(s.top + delta)
	if delta > 0 && s.follow && s.top == s.maxTop() {
		s.cursor = s.clamp(s.n - 1)
		s.fix()
	}
}

// height is the height that the window is kept by: one at least, so that nothing divides by zero.
func (s *Scroller) height() int { return max(s.h, 1) }

// maxTop is the last first row that the window can have: the last row is at its bottom.
func (s *Scroller) maxTop() int { return max(s.n-s.height(), 0) }

// clamp returns the row nearest to i.
func (s *Scroller) clamp(i int) int { return min(max(i, 0), max(s.n-1, 0)) }

// fix puts the state in range after the cursor, the rows or the size changed: the window moves for
// the cursor.
func (s *Scroller) fix() {
	s.cursor = s.clamp(s.cursor)
	s.top = min(max(s.top, 0), s.maxTop())
	s.top = min(max(s.top, s.cursor-s.height()+1), s.cursor)
}

// scrollTo moves the window to start at row top, and the cursor only if the window leaves it behind.
func (s *Scroller) scrollTo(top int) {
	s.top = min(max(top, 0), s.maxTop())
	s.cursor = min(max(s.cursor, s.top), s.top+s.height()-1)
	s.fix()
}

// topFor returns the first row of the window that shows row i: the one that it has if i is in view, the
// one that scrolls the least if i is within half a window, and else the one that centers i.
func (s *Scroller) topFor(i int) int {
	h := s.height()
	switch {
	case i < s.top-h/2 || i > s.top+h-1+h/2:
		return i - h/2
	case i < s.top:
		return i
	case i >= s.top+h:
		return i - h + 1
	}
	return s.top
}

// Handle carries out an action of the focused pane and reports whether it did: a pane gives it the
// actions that are not its own, and returns the answer. Count is the number typed before the keys, 0 if
// none, and is ignored where it is not said what it does. The command is for the search: a prompt, and
// messages for the status bar.
//
//   - nav.down, nav.up: the cursor moves by Count rows, 1 if none, as far as the first and last row
//     (SetCursor).
//   - nav.left, nav.right: the window scrolls sideways by Count cells, 1 if none; right stops where the
//     widest row in view ends at the right edge. NoHScroll declines them.
//   - nav.half_down, nav.half_up, nav.page_down, nav.page_up: the window and the cursor move together by
//     half a window, or by a window less two rows (1 at least), as far as the first and last row.
//   - nav.top, nav.bottom: the cursor goes to the first or the last row, or to row Count, counted from 1
//     ("gg", "G", "3gg", "12G").
//   - nav.center: Center(Cursor()).
//   - search.start: asks for the prompt "/". The pattern is text that is looked for as it is, not a
//     regular expression, in any case unless it has a capital. As the user types, the cursor goes to the
//     first row after where it was that has a match; Esc puts everything back, and Enter makes the search
//     active (an empty pattern ends it). A row with matches counts once.
//   - search.next, search.prev: while a search is active, the cursor goes Count matches on or back, with
//     wrap-around (the status bar says so). A search that matches nothing says so and stays active, so
//     that "n" is not a step over then. With no search they are declined: "n" is what is bound after it.
//   - cancel: ends the search if there is one, and is declined if there is not.
func (s *Scroller) Handle(a Action) (bool, tea.Cmd) {
	step := max(a.Count, 1)
	switch a.ID {
	case ActNavDown:
		s.SetCursor(s.cursor + step)
	case ActNavUp:
		s.SetCursor(s.cursor - step)
	case ActNavLeft, ActNavRight:
		if s.noHScroll {
			return false, nil
		}
		if a.ID == ActNavLeft {
			s.x = max(s.x-step, 0)
		} else {
			s.x = max(s.x, min(s.x+step, s.maxX())) // Never left: the widest row may have got shorter.
		}
	case ActNavHalfDown:
		s.page(max(s.h/2, 1))
	case ActNavHalfUp:
		s.page(-max(s.h/2, 1))
	case ActNavPageDown:
		s.page(max(s.h-2, 1))
	case ActNavPageUp:
		s.page(-max(s.h-2, 1))
	case ActNavTop:
		s.SetCursor(step - 1)
	case ActNavBottom:
		if a.Count > 0 {
			s.SetCursor(a.Count - 1)
		} else {
			s.SetCursor(s.n - 1)
		}
	case ActNavCenter:
		s.Center(s.cursor)
	case ActSearch:
		return s.startSearch()
	case ActSearchNext, ActSearchPrev:
		if s.pattern == "" {
			return false, nil
		}
		if a.ID == ActSearchPrev {
			step = -step
		}
		return true, s.jump(s.cursor, step)
	case ActCancel:
		if s.pattern == "" {
			return false, nil
		}
		s.setPattern("")
	default:
		return false, nil
	}
	return true, nil
}

// page moves the window and the cursor together by d rows.
func (s *Scroller) page(d int) {
	s.cursor += d
	s.top += d
	s.fix()
}

// maxX returns the largest horizontal offset: the one that ends the widest row in view at the right edge.
func (s *Scroller) maxX() int {
	widest := 0
	lo, hi := s.Visible()
	for i := lo; i < hi; i++ {
		widest = max(widest, ansi.StringWidth(s.row(i, s.w)))
	}
	return max(widest-s.w, 0)
}

// startSearch asks for the search prompt. Each change of its text looks for a match from where the
// cursor was when it opened, and cancelling puts back the view and the search that there was.
func (s *Scroller) startSearch() (bool, tea.Cmd) {
	if s.text == nil {
		return false, nil
	}
	cursor, top, x, pattern := s.cursor, s.top, s.x, s.pattern
	restore := func(p string) {
		s.cursor, s.top, s.x = cursor, top, x
		s.setPattern(p)
		s.fix()
	}
	look := func(text string) tea.Cmd {
		restore(text)
		return s.jump(cursor, 1)
	}
	return true, s.env.PromptWith(PromptMsg{
		Label:  "/",
		Change: func(text string) tea.Cmd { look(text); return nil },
		Cancel: func() tea.Cmd { restore(pattern); return nil },
		Submit: look,
	})
}

// setPattern makes p the search, or ends the search if p is empty.
func (s *Scroller) setPattern(p string) {
	s.pattern, s.re, s.found, s.scanned, s.gone = "", nil, nil, 0, 0
	if p == "" || s.text == nil {
		return
	}
	expr := regexp.QuoteMeta(p)
	if p == strings.ToLower(p) {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return // Not UTF-8: there is nothing to look for.
	}
	s.pattern, s.re = p, re
}

// matches returns the rows that match the search, in order, having looked at the new rows. First it takes
// in the rows that DropHead dropped since: the matches in them are gone, and the others have moved up
// with their rows, so that it is done once for all the drops that came since it was last used.
func (s *Scroller) matches() []int {
	if s.re == nil {
		return nil
	}
	if s.gone > 0 {
		k := s.gone
		s.gone = 0
		s.scanned = max(s.scanned-k, 0)
		s.found = s.found[sort.SearchInts(s.found, k):]
		for i := range s.found {
			s.found[i] -= k
		}
	}
	for ; s.scanned < s.n; s.scanned++ {
		if s.re.MatchString(s.text(s.scanned)) {
			s.found = append(s.found, s.scanned)
		}
	}
	return s.found
}

// jump puts the cursor on the match that is steps matches after row from (before it, if steps is
// negative), wrapping around, and returns the message for the status bar, if there is one: that nothing
// matches, or that the search wrapped.
func (s *Scroller) jump(from, steps int) tea.Cmd {
	hits := s.matches()
	if len(hits) == 0 {
		if s.pattern == "" {
			return nil
		}
		return s.env.Flash("no match: " + s.pattern)
	}
	i := sort.SearchInts(hits, from+1) + steps - 1 // The first match after from is the first step.
	if steps < 0 {
		i = sort.SearchInts(hits, from) + steps // The last match before from is the first step back.
	}
	n := len(hits)
	row := hits[(i%n+n)%n]
	s.SetCursor(row)
	s.showMatch(row)
	switch {
	case i >= n:
		return s.env.Flash("search hit the bottom, continuing at the top")
	case i < 0:
		return s.env.Flash("search hit the top, continuing at the bottom")
	}
	return nil
}

// showMatch scrolls sideways, if it has to, to show the first match in the row.
func (s *Scroller) showMatch(row int) {
	text := s.text(row)
	loc := s.re.FindStringIndex(text)
	if loc == nil || s.noHScroll {
		return
	}
	a, b, cw := ansi.StringWidth(text[:loc[0]]), ansi.StringWidth(text[:loc[1]]), s.w-s.gutter
	switch {
	case a < s.x:
		s.x = a
	case b > s.x+cw:
		s.x = min(a, b-cw)
	}
}

// StatusHint returns what the status bar shows at the right while the pane has the focus (StatusHinter):
// "/pattern [2/10]" while a search is active (how many of the 10 rows that match are at or before the
// cursor), and else the position of the cursor, "Ln 12/5000".
func (s *Scroller) StatusHint() string {
	if s.pattern == "" {
		return fmt.Sprintf("Ln %d/%d", min(s.cursor+1, s.n), s.n)
	}
	hits := s.matches()
	return fmt.Sprintf("/%s [%d/%d]", s.pattern, sort.SearchInts(hits, s.cursor+1), len(hits))
}

// View draws the window: h lines of w cells joined by "\n", or "" if the window has no area. Each row
// in view is Row's line, cut at the horizontal offset (the gutter stays) and padded to the width; the
// cursor row is in reverse video if the pane has the focus, and the matches of the search, in any row,
// have the match paint of the theme. A wide character that the cut splits is left out: at the left edge
// its cell is blank, so that the cells that follow keep their columns.
func (s *Scroller) View() string {
	if s.w <= 0 || s.h <= 0 {
		return ""
	}
	blank := strings.Repeat(" ", s.w)
	lo, hi := s.Visible()
	var sb strings.Builder
	sb.Grow(s.h * (s.w + 8))
	for y := 0; y < s.h; y++ {
		if y > 0 {
			sb.WriteByte('\n')
		}
		if lo+y >= hi {
			sb.WriteString(blank)
			continue
		}
		sb.WriteString(s.line(lo + y))
	}
	return sb.String()
}

// line draws row i, exactly w cells wide.
func (s *Scroller) line(i int) string {
	row := s.row(i, s.w)
	cursor := s.focused && i == s.cursor
	if cursor {
		row = ansi.Strip(row)
	}
	line := s.mark(s.fit(row), i)
	if cursor {
		// A match ends with a reset, which ends the reverse video too: it starts again.
		rev, reset := s.theme.Reverse.Open(), s.theme.Match.Close()
		if reset != "" {
			line = strings.ReplaceAll(line, reset, reset+rev)
		}
		line = rev + line + s.theme.Reverse.Close()
	}
	return fitLine(line, s.w)
}

// fit returns the row as the window shows it, exactly w cells: the gutter, and then the cells that
// follow the horizontal offset.
func (s *Scroller) fit(row string) string {
	g := min(s.gutter, s.w)
	cw, from := s.w-g, s.gutter+s.x
	lead := 0
	if s.x > 0 {
		// A wide character that the offset cuts in two is kept whole by Cut, which makes the line a cell
		// too wide: it is left out, and the cell of its right half is blank.
		lead = max(min(s.x-ansi.StringWidth(ansi.Cut(row, s.gutter, from)), cw), 0)
	}
	return fitLine(ansi.Cut(row, 0, g), g) + strings.Repeat(" ", lead) + fitLine(ansi.Cut(row, from+lead, from+cw), cw-lead)
}

// mark paints the matches of the search in line, which is what fit made of row i.
func (s *Scroller) mark(line string, i int) string {
	if s.re == nil {
		return line
	}
	text := s.text(i)
	var sb strings.Builder
	at, pos, cells := 0, 0, 0 // The cell of line that is done, and the text and cells that are measured.
	column := func(offset int) int {
		cells += ansi.StringWidth(text[pos:offset])
		pos = offset
		return s.gutter + cells - s.x
	}
	for _, m := range s.re.FindAllStringIndex(text, -1) {
		a, b := column(m[0]), column(m[1])
		if a >= s.w {
			break
		}
		a, b = max(a, s.gutter, at), min(b, s.w)
		if a >= b {
			continue
		}
		sb.WriteString(ansi.Cut(line, at, a))
		sb.WriteString(s.theme.Match.Apply(ansi.Strip(ansi.Cut(line, a, b))))
		at = b
	}
	if at == 0 {
		return line
	}
	sb.WriteString(ansi.Cut(line, at, s.w))
	return sb.String()
}
