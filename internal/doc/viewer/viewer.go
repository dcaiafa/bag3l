package viewer

import (
	"sort"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/dcaiafa/bag3l/internal/tuikit"
)

// The sizes of the screen and of what is on it (section 4 of
// specs/docs-tui.md).
const (
	// The size of the screen until the terminal has said its own.
	viewerDefaultWidth  = 80
	viewerDefaultHeight = 24

	// Under these nothing fits, and only quitting works.
	viewerMinWidth  = 20
	viewerMinHeight = 5

	// A page is wrapped at the width of the screen, within these.
	viewerMinPageWidth = 40
	viewerMaxPageWidth = 80

	viewerMaxLayerWidth = 80 // A wider screen shows the page beside an overlay.
	viewerWheelRows     = 3  // What one turn of the wheel scrolls.
)

// Config is the input of New.
type Config struct {
	Docs   *model.Docs
	Key    string // What to open: "" is the home page.
	Colors bool
}

// Viewer is the documentation viewer: a tea.Model that shows one page at a time
// with a cursor on it, follows its links and keeps the history of the places
// that the reader was at (sections 4 to 7 and 9.1 of specs/docs-tui.md). It
// starts no goroutine and no program, and lays a page out when it shows it.
type Viewer struct {
	index *lookup.Index
	theme *theme
	w, h  int // The size of the screen.

	window  *window // On the page that is shown.
	history *history
	query   query  // The search in the page.
	found   *found // The matches of query in the page of window.

	// restored is the entry that restore showed last, and restoredAt is where the
	// window was then, which tells here whether the reader has moved since.
	restored, restoredAt entry

	message string // What the status line says until the next key or click.
	layer   layer  // What has the input in place of the page, or nil.
	search  searchMemory

	// opening is the anchor of the section that New opened, until the screen has
	// its size. The heading then goes to the top again, which New could only do
	// for a screen of the default size.
	opening string
}

// New returns the viewer, a tea.Model. It opens at the thing that cfg.Key names,
// as --doc-get resolves it, and at the home page when the key is empty. A key
// that names nothing opens the home page with the search for it (V2 of
// specs/docs-tui.md). cfg.Docs must not change while the viewer is in use.
func New(cfg Config) *Viewer {
	v := &Viewer{
		index: lookup.New(cfg.Docs),
		theme: newTheme(cfg.Colors),
		w:     viewerDefaultWidth,
		h:     viewerDefaultHeight,
	}

	// What is not found is the zero Thing, whose page is the home page.
	thing, ok := v.index.Resolve(cfg.Key)
	id, anchor := viewerTargetOf(thing)
	v.show(v.layout(id))
	v.showAnchor(anchor)
	v.history = newHistory(v.here())
	v.opening = anchor

	if !ok && cfg.Key != "" {
		v.openSearch(cfg.Key)
	}
	return v
}

// Init implements tea.Model. There is nothing to start.
func (v *Viewer) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model. While the screen is too small, only the keys that
// quit do anything, so that everything is found as it was when it grows.
func (v *Viewer) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		v.resize(msg.Width, msg.Height)
	case tea.KeyPressMsg:
		return v, v.handleKey(msg)
	case tea.PasteMsg:
		if !v.tooSmall() && v.layer != nil {
			v.layer.Paste(msg.Content)
		}
	case tea.MouseClickMsg:
		if !v.tooSmall() {
			return v, v.handleClick(msg)
		}
	case tea.MouseWheelMsg:
		if !v.tooSmall() {
			return v, v.handleWheel(msg)
		}
	}
	return v, nil
}

// resize takes the size of the screen. A page is laid out again only when its
// width changes. The reader keeps their place whatever the sizes on the way are
// (section 7.2 of specs/docs-tui.md).
func (v *Viewer) resize(w, h int) {
	v.w, v.h = w, h
	if v.tooSmall() {
		return
	}
	place := v.here() // Before a smaller window has to scroll to the cursor.
	v.window.SetSize(w, h-2)
	v.restore(place)
	if v.layer != nil {
		v.layer.Resize(v.layerWidth(), h-2)
	}
	if v.opening != "" {
		v.showAnchor(v.opening)
		v.history.Update(v.here())
		v.opening = ""
	}
}

// handleKey drops the message of the status line, and gives the key to the layer
// or, when there is none, to the page. The keys that redraw and suspend work in
// both.
func (v *Viewer) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	name := tuikit.KeyName(msg.Key())
	act, _ := actionOf(name)
	if v.tooSmall() {
		if act == actQuit {
			return tea.Quit
		}
		return nil
	}

	v.message = ""
	switch act {
	case actRedraw:
		return tea.ClearScreen
	case actSuspend:
		return tea.Suspend
	}
	l := v.layer
	if l == nil {
		return v.perform(act)
	}
	if !l.Key(name, msg) {
		v.dropLayer(l)
	}
	return nil
}

// handleClick drops the message of the status line. With a layer, a click of the
// left button on its rows is its own, and one anywhere else closes it and does
// nothing more.
func (v *Viewer) handleClick(msg tea.MouseClickMsg) tea.Cmd {
	v.message = ""
	l := v.layer
	if l == nil {
		return v.mouse(msg)
	}
	if msg.Button != tea.MouseLeft {
		return nil
	}

	x, y := msg.X, msg.Y-1 // The rows of a layer start under the header.
	rows := v.layerRows(l.View())
	if x >= 0 && x < v.layerWidth() && y >= 0 && y < len(rows) {
		if !l.Click(x, y) {
			v.dropLayer(l)
		}
		return nil
	}
	l.Cancel()
	v.dropLayer(l)
	return nil
}

// handleWheel scrolls what has the input.
func (v *Viewer) handleWheel(msg tea.MouseWheelMsg) tea.Cmd {
	if v.layer == nil {
		return v.mouse(msg)
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		v.layer.Wheel(-viewerWheelRows)
	case tea.MouseWheelDown:
		v.layer.Wheel(viewerWheelRows)
	}
	return nil
}

// setLayer gives l the input, and its room over the window.
func (v *Viewer) setLayer(l layer) {
	l.Resize(v.layerWidth(), v.h-2)
	v.layer = l
}

// dropLayer takes the input from l. A layer that l has opened stays.
func (v *Viewer) dropLayer(l layer) {
	if v.layer == l {
		v.layer = nil
	}
}

// perform does what a key does on a page (section 6.1 of specs/docs-tui.md).
func (v *Viewer) perform(act action) tea.Cmd {
	switch act {
	case actDown:
		v.window.Down(1)
	case actUp:
		v.window.Down(-1)
	case actLeft:
		v.window.Right(-1)
	case actRight:
		v.window.Right(1)
	case actLineStart:
		v.window.LineStart()
	case actLineEnd:
		v.window.LineEnd()
	case actHalfDown:
		v.window.HalfPage(1)
	case actHalfUp:
		v.window.HalfPage(-1)
	case actPageDown:
		v.window.FullPage(1)
	case actPageUp:
		v.window.FullPage(-1)
	case actTop:
		v.window.ToTop()
	case actBottom:
		v.window.ToBottom()
	case actCenter:
		v.window.Center()
	case actNextLink:
		v.stepLink(1)
	case actPrevLink:
		v.stepLink(-1)
	case actFollow:
		link := v.currentLink()
		if link == nil {
			v.say("no link here")
			return nil
		}
		return v.followLink(link)
	case actBack:
		v.goBack()
	case actForward:
		v.goForward()
	case actParent:
		v.open(parentOf(v.index, v.window.Page().ID()))
	case actHome:
		v.open("")
	case actOutline:
		v.openOutline()
	case actFind:
		v.openFind()
	case actNextMatch:
		v.stepMatch(1)
	case actPrevMatch:
		v.stepMatch(-1)
	case actEndFind:
		v.setQuery(query{})
	case actSearch:
		v.openSearch("")
	case actCopyExample:
		return v.copyExample()
	case actCopyKey:
		return v.copyKey()
	case actHelp:
		v.openHelp()
	case actQuit:
		return tea.Quit
	}
	return nil
}

// currentLink returns the link that Enter follows, or nil when there is none
// (section 5.2 of specs/docs-tui.md).
func (v *Viewer) currentLink() *render.Link {
	p := v.window.Page()
	i := p.CurrentLink(v.window.Cursor())
	if i < 0 {
		return nil
	}
	return p.Links()[i].Link
}

// stepLink puts the cursor on the link after the current one when dir is 1, and
// on the one before it when dir is -1. With no current link it goes from the
// cursor. It goes around at the ends of the page.
func (v *Viewer) stepLink(dir int) {
	p := v.window.Page()
	links := p.Links()
	if len(links) == 0 {
		v.say("no links in this page")
		return
	}
	cursor := v.window.Cursor()
	i := p.CurrentLink(cursor)
	switch {
	case i >= 0:
		i += dir
	case dir > 0:
		i = sort.Search(len(links), func(i int) bool { return cursor.Before(links[i].Start) })
	default:
		i = sort.Search(len(links), func(i int) bool { return !links[i].Start.Before(cursor) }) - 1
	}
	v.window.JumpTo(links[(i+len(links))%len(links)].Start)
}

// viewerTargetOf returns the id of the page that shows the thing t, and the
// anchor of the heading that it is shown at, which is "" for the top: a section
// of a topic is a place in the page of the topic (D5 of specs/docs-tui.md).
func viewerTargetOf(t lookup.Thing) (id, anchor string) {
	if t.Kind() == lookup.KindSection {
		return t.Topic().ID, t.Heading().Anchor
	}
	return t.ID(), ""
}

// viewerPageWidth returns the width that a page is laid out for on a screen of w
// columns.
func viewerPageWidth(w int) int {
	return min(max(w, viewerMinPageWidth), viewerMaxPageWidth)
}

// layout returns the page of the thing with the id, which the index has, or the
// home page for "", laid out for the width of the screen.
func (v *Viewer) layout(id string) *page {
	width := viewerPageWidth(v.w)
	renderer := render.New(render.Config{Index: v.index, Width: width})
	if id == "" {
		return newPage(id, width, renderer.Home())
	}
	thing, _ := v.index.Thing(id)
	return newPage(id, width, renderer.Page(thing))
}

// show puts the window at the start of p, with the matches of the search in it.
func (v *Viewer) show(p *page) {
	v.window = newWindow(p, v.w, v.h-2)
	v.found = newFound(p, v.query)
}

// showAnchor puts the heading with the anchor at the top of the window. When the
// page has no such heading, as for "", it goes to the top of the page.
func (v *Viewer) showAnchor(anchor string) {
	line, ok := v.window.Page().AnchorLine(anchor)
	if !ok {
		v.window.ToTop()
		return
	}
	v.showAtTop(line)
}

// showAtTop puts the reader at the line, at the top of the window. That is a new
// place also when the cursor was on the line already, so here has to take it from
// the window: near the end of a page, the line is as high as the screen allows.
func (v *Viewer) showAtTop(line int) {
	v.window.ShowAtTop(line)
	v.restoredAt = entry{}
}

// open shows the thing with the canonical id, "" being the home page, and adds
// it to the history (section 7.1 of specs/docs-tui.md). The page that is open,
// with no section, goes to its top and adds nothing. An id that the index does
// not have changes nothing.
func (v *Viewer) open(id string) {
	thing, ok := v.index.Thing(id)
	if !ok && id != "" {
		return
	}
	pageID, anchor := viewerTargetOf(thing)
	samePage := pageID == v.window.Page().ID()
	if samePage && thing.Kind() != lookup.KindSection {
		v.window.ToTop()
		return
	}
	v.history.Update(v.here())
	if !samePage {
		v.show(v.layout(pageID))
	}
	v.showAnchor(anchor)
	v.history.Push(v.here())
}

// jump moves in the page to the line, which goes to the top of the window, and
// adds the new place to the history.
func (v *Viewer) jump(line int) {
	v.history.Update(v.here())
	v.showAtTop(line)
	v.history.Push(v.here())
}

// followLink goes where the link leads. An address of the web is copied, since
// the viewer starts no program (section 5.4 of specs/docs-tui.md).
func (v *Viewer) followLink(l *render.Link) tea.Cmd {
	if l.URL != "" {
		return v.copyText(l.URL, "copied "+l.URL)
	}
	v.open(l.ID)
	return nil
}

// here returns the place where the reader is now. While the cursor is where
// restore put it, that is the place of the entry that was restored. At another
// width than the entry has, the cursor is only near it, so that places taken from
// the cursor at one width after the other would move the reader away.
func (v *Viewer) here() entry {
	now, at := v.shown(), v.restoredAt
	if now.ID != at.ID || now.Width != at.Width || now.Cursor != at.Cursor {
		now.Place = v.window.Page().Place(now.Cursor)
		return now
	}
	e := v.restored
	if now.Top != at.Top {
		// Only the window has moved. The cursor keeps the row that it has in it now.
		e.Top = e.Cursor.Line - (now.Cursor.Line - now.Top)
	}
	return e
}

// shown returns the entry of what the window shows, without its place in the
// text.
func (v *Viewer) shown() entry {
	p := v.window.Page()
	return entry{ID: p.ID(), Width: p.Width(), Cursor: v.window.Cursor(), Top: v.window.Top()}
}

// restore shows the page and the place of e, and leaves the history as it is.
// When the page has another width than it had, the cursor is found by the text,
// and keeps its row in the window.
func (v *Viewer) restore(e entry) {
	p := v.window.Page()
	if p.ID() != e.ID || p.Width() != viewerPageWidth(v.w) {
		p = v.layout(e.ID)
		v.show(p)
	}
	cursor, top := e.Cursor, e.Top
	if e.Width != p.Width() {
		cursor = p.Find(e.Place)
		top = cursor.Line - (e.Cursor.Line - e.Top)
	}
	v.window.Restore(cursor, top)
	v.restored, v.restoredAt = e, v.shown()
}

// goBack returns to the place before this one in the history.
func (v *Viewer) goBack() {
	if !v.history.CanBack() {
		v.say("nothing to go back to")
		return
	}
	// The entry of the page that is open can be out of date.
	v.history.Update(v.here())
	e, _ := v.history.Back()
	v.restore(e)
}

// goForward returns to the place that goBack left.
func (v *Viewer) goForward() {
	if !v.history.CanForward() {
		v.say("nothing to go forward to")
		return
	}
	v.history.Update(v.here())
	e, _ := v.history.Forward()
	v.restore(e)
}

// say puts the message on the status line, until the next key or click.
func (v *Viewer) say(message string) {
	v.message = message
}

// copyText copies text to the clipboard of the terminal, and says message.
func (v *Viewer) copyText(text, message string) tea.Cmd {
	v.say(message)
	return tea.SetClipboard(text)
}

// setQuery makes q the search in the page, and the zero query ends it. The
// cursor does not move.
func (v *Viewer) setQuery(q query) {
	v.query = q
	v.found = newFound(v.window.Page(), q)
}

// stepMatch puts the cursor on the match after it when dir is 1, and on the one
// before it when dir is -1, and says when it goes around (section 7.3 of
// specs/docs-tui.md).
func (v *Viewer) stepMatch(dir int) {
	if v.query.IsZero() {
		v.say("no search: type / to start one")
		return
	}
	i, wrapped := v.found.Step(v.window.Cursor(), dir)
	if i < 0 {
		v.say("no match: " + v.query.Text())
		return
	}
	v.window.JumpTo(v.found.Start(i))
	switch {
	case !wrapped:
	case dir > 0:
		v.say("search hit the bottom, continuing at the top")
	default:
		v.say("search hit the top, continuing at the bottom")
	}
}

// jumpToMatch puts the cursor on the first match at or after from, or else on
// the first of the page. With no match it changes nothing and returns false.
func (v *Viewer) jumpToMatch(from cellPos) bool {
	i := v.found.From(from)
	if i < 0 {
		return false
	}
	v.window.JumpTo(v.found.Start(i))
	return true
}
