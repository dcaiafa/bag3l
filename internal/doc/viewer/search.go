package viewer

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/render"
)

// The words and the layout of the search of all the documentation (the second
// picture of section 1 and section 7.4 of specs/docs-tui.md).
const (
	searchTitle  = "Search"
	searchPrompt = "> "
	searchStatus = "↑↓ select   Enter open   Esc close"
	searchHint   = "Type a name, a keyword of the language, or words of the text."

	// searchCountWidth is the cells at the right of the line of the term: those of
	// the number of things found, and the space before it.
	searchCountWidth = 6

	// searchListTop is the row of the layer that the list starts at, after the
	// frame, the term and the blank row. A room that has no blank row has no row
	// of the list either.
	searchListTop = 3
)

// searchMemory is what the search of all the documentation keeps from one time
// that it is open to the next: its term, from which the results are found again,
// and the selection (section 7.4 and D6 of specs/docs-tui.md).
type searchMemory struct {
	Term     string
	Selected string // The id of the selected thing, or "".
}

// openSearch opens the search of all the documentation over the window, for the
// term. With "" it is as it was when it was last closed (section 7.4 of
// specs/docs-tui.md).
func (v *Viewer) openSearch(term string) {
	from := v.search
	if term != "" {
		from = searchMemory{Term: term}
	}
	keep := func(m searchMemory) { v.search = m }
	v.setLayer(newSearchLayer(v.index, v.theme, from, v.searchOpen, keep))
}

// searchOpen opens the thing that was chosen in the search. words is the term of
// a thing that matched in its text only, which can be far down its page: it
// becomes the search in the page, and the cursor goes to what was found. It is ""
// for any other thing, and the search in the page is then left as it was.
func (v *Viewer) searchOpen(id, words string) {
	if words == "" {
		v.open(id)
		return
	}
	if id == v.window.Page().ID() {
		// open adds nothing to the history for the page that is open, and Back could
		// not return from what was found.
		v.jump(0)
	} else {
		v.open(id)
	}
	v.setQuery(wordsQuery(words))
	v.jumpToMatch(v.window.Cursor())
}

// searchLayer is the overlay of the search of all the documentation: a line to
// type in, and the things that lookup finds, one of which can be opened (section
// 7.4 of specs/docs-tui.md).
type searchLayer struct {
	index *lookup.Index
	theme *theme
	open  func(id, words string)
	keep  func(searchMemory) // Takes what to remember, when the layer closes.

	input *lineInput
	// fresh is true while the term that the layer opened with is as if selected:
	// what is typed or pasted replaces it.
	fresh bool

	matches []lookup.Match // Of the term.
	lines   []render.Line  // The rows of list.
	list    *rowList
	w, h    int // The room, as Resize gave it.
}

// newSearchLayer returns the search for the term of from, with the thing of from
// selected when it is in the list, and the first one otherwise. It has no room
// until Resize.
func newSearchLayer(
	index *lookup.Index,
	t *theme,
	from searchMemory,
	open func(id, words string),
	keep func(searchMemory),
) *searchLayer {
	s := &searchLayer{
		index: index,
		theme: t,
		open:  open,
		keep:  keep,
		input: newLineInput(),
		list:  newRowList(t),
	}
	s.input.SetValue(from.Term)
	s.fresh = s.input.Value() != ""
	s.search()
	s.layout(from.Selected)
	return s
}

// Resize implements layer. The layer is as high as its room however little it
// finds, so that it does not jump while the term is typed.
func (s *searchLayer) Resize(w, h int) {
	selected := s.selectedID()
	s.w, s.h = max(w, 0), max(h, 0)
	s.input.SetWidth(s.inputWidth())
	s.list.SetSize(s.inner(), s.h-searchListTop-1)
	s.layout(selected)
}

// Key implements layer. A key that the layer does not take for itself edits the
// term.
func (s *searchLayer) Key(name string, msg tea.KeyPressMsg) bool {
	switch name {
	case "up", "ctrl+p":
		s.list.Move(-1)
	case "down", "ctrl+n":
		s.list.Move(1)
	case "pgup":
		s.list.Page(-1)
	case "pgdown":
		s.list.Page(1)
	case "enter":
		i := s.list.Selected()
		if i < 0 {
			return true
		}
		s.choose(i)
		return false
	case "esc", "ctrl+c":
		s.Cancel()
		return false
	default:
		// A key that types nothing edits a fresh term rather than replace it.
		s.edit(msg.Text != "", func() { s.input.Key(msg) })
	}
	return true
}

// Paste implements layer.
func (s *searchLayer) Paste(text string) {
	s.edit(true, func() { s.input.Paste(text) })
}

// Click implements layer. Only a row of the list that can be selected takes a
// click.
func (s *searchLayer) Click(x, y int) bool {
	// Two cells at each side are of the frame.
	if x < 2 || x >= s.w-2 {
		return true
	}
	i := s.list.RowAt(y - searchListTop)
	if i < 0 || searchLinkID(s.lines[i]) == "" {
		return true
	}
	s.choose(i)
	return false
}

// Wheel implements layer.
func (s *searchLayer) Wheel(rows int) {
	s.list.Scroll(rows)
}

// Cancel implements layer.
func (s *searchLayer) Cancel() {
	s.remember()
}

// View implements layer.
func (s *searchLayer) View() layerView {
	inner := s.inner()
	rows := []string{s.termRow()}
	// The smallest room has the frame and the line of the term only.
	if s.h > searchListTop {
		rows = append(rows, strings.Repeat(" ", inner))
	}
	rows = append(rows, s.list.Draw()...)
	box := s.theme.DrawBox(searchTitle, rows, s.w)
	return layerView{
		Rows:   box[:min(len(box), s.h)],
		Status: searchStatus,
		Place:  s.list.Place(),
		// The frame and the prompt are before the term.
		Cursor: layerCursor{Shown: true, X: 2 + len(searchPrompt) + s.input.CursorX(), Y: 1},
	}
}

// inner returns the width inside the frame.
func (s *searchLayer) inner() int {
	return max(s.w-4, 0)
}

// inputWidth returns the cells of the input, which has those of the line of the
// term that the prompt and the number leave.
func (s *searchLayer) inputWidth() int {
	return max(s.inner()-len(searchPrompt)-searchCountWidth, 1)
}

// termRow returns the line of the term: the prompt, the input and, at the right,
// the number of things found.
func (s *searchLayer) termRow() string {
	count := ""
	if !s.blank() {
		count = strconv.Itoa(len(s.matches))
	}

	// Only the cells of the term are in reverse video, which end where the cursor
	// is while the term is fresh.
	selected := 0
	if s.fresh {
		selected = s.input.CursorX()
	}
	term := chromeLine(s.input.Draw())
	return searchPrompt +
		s.theme.DrawLine(term, lineOptions{Width: selected, Selected: true}) +
		s.theme.DrawLine(term, lineOptions{Left: selected, Width: s.inputWidth() - selected}) +
		fmt.Sprintf("%*s", searchCountWidth, count)
}

// blank reports whether the term is only spaces, which is not searched for.
func (s *searchLayer) blank() bool {
	return strings.TrimSpace(s.input.Value()) == ""
}

// edit runs change, which edits the input, and searches again when the term is
// another after it. A fresh term is first removed when replaces is true, and is
// no longer fresh in any case.
func (s *searchLayer) edit(replaces bool, change func()) {
	term := s.input.Value()
	if s.fresh && replaces {
		s.input.SetValue("")
	}
	s.fresh = false
	change()
	if s.input.Value() == term {
		return
	}
	s.search()
	s.layout("")
}

// search finds what matches the term.
func (s *searchLayer) search() {
	s.matches = nil
	if !s.blank() {
		s.matches = s.index.Search(s.input.Value())
	}
}

// layout makes the rows of the list for the width of the layer, and selects the
// thing with the id selected, or the first one when the list does not have it.
func (s *searchLayer) layout(selected string) {
	s.lines = s.resultLines()
	rows := make([]listRow, len(s.lines))
	for i, line := range s.lines {
		rows[i] = listRow{Line: line, Selectable: searchLinkID(line) != ""}
	}
	s.list.SetRows(rows)
	s.list.Select(slices.IndexFunc(s.lines, func(l render.Line) bool {
		return searchLinkID(l) == selected
	}))
}

// resultLines returns what the list shows for the term: what was found or, when
// there is nothing, what says so and what may have been meant.
func (s *searchLayer) resultLines() []render.Line {
	var lines []render.Line
	if s.blank() {
		// The hint is ASCII, which ansi.Wordwrap counts right.
		for _, text := range strings.Split(ansi.Wordwrap(searchHint, s.inner(), ""), "\n") {
			lines = append(lines, chromeLine(text))
		}
		return lines
	}

	renderer := render.New(render.Config{Index: s.index})
	// A list for a terminal leaves the last column of the width free.
	cfg := render.ListConfig{Terminal: true, All: true, Width: s.inner() + 1}
	if len(s.matches) > 0 {
		return renderer.SearchList(s.matches, cfg)
	}

	term := s.input.Value()
	lines = append(lines, chromeLine(fmt.Sprintf("no documentation matches %q", term)))
	suggested := s.index.Suggest(term)
	if len(suggested) > 0 {
		label := render.Line{Spans: []render.Span{{Text: "DID YOU MEAN", Style: render.Bold}}}
		lines = append(lines, render.Line{}, label)
		lines = append(lines, renderer.ThingList(suggested, cfg)...)
	}
	return lines
}

// selectedID returns the id of the selected thing, and "" when no row is
// selected.
func (s *searchLayer) selectedID() string {
	i := s.list.Selected()
	if i < 0 {
		return ""
	}
	return searchLinkID(s.lines[i])
}

// choose opens the thing of the row i, which can be selected, and remembers it
// as the selection.
func (s *searchLayer) choose(i int) {
	s.list.Select(i)
	s.remember()

	id := searchLinkID(s.lines[i])
	words := ""
	// What was suggested is not among the matches, and has no tier.
	inTextOnly := slices.ContainsFunc(s.matches, func(m lookup.Match) bool {
		return m.Tier() == lookup.TierText && m.Thing().ID() == id
	})
	if inTextOnly {
		words = s.input.Value()
	}
	s.open(id, words)
}

// remember keeps the term and the selection for the next time.
func (s *searchLayer) remember() {
	s.keep(searchMemory{Term: s.input.Value(), Selected: s.selectedID()})
}

// searchLinkID returns the id of the thing that the line of a list is of, and ""
// when it is of none, as a label is.
func searchLinkID(line render.Line) string {
	for _, span := range line.Spans {
		if span.Link != nil {
			return span.Link.ID
		}
	}
	return ""
}
