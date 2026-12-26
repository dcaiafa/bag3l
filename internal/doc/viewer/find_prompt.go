package viewer

import tea "charm.land/bubbletea/v2"

// findPromptReserve is how many cells of the status line the input of the prompt
// does not get: one for the "/" in front of it, two for the gap after it, and
// those of the count and the place at their widest, as in "1234/1234  Bot".
const findPromptReserve = 17

// findPrompt is the layer of the search in the page: a line on the status line to
// type the text in (section 7.3 of specs/docs-tui.md). It has no rows.
type findPrompt struct {
	input  *lineInput
	search func(text string) // Shows what the text finds.
	keep   func(text string) // Ends the search for the text as it is.
	revert func()            // Puts back what there was before the prompt.
}

// newFindPrompt returns a prompt with no text. It calls search each time that the
// text changes, and keep or revert when it is done with.
func newFindPrompt(search, keep func(text string), revert func()) *findPrompt {
	return &findPrompt{input: newLineInput(), search: search, keep: keep, revert: revert}
}

// Resize implements layer. The input leaves room for what is at the right of the
// status line, so that the prompt is never cut.
func (p *findPrompt) Resize(w, _ int) {
	p.input.SetWidth(max(w-findPromptReserve, 1))
}

// Key implements layer. "enter" keeps the search; "esc", "ctrl+c" and
// "backspace" with no text put things back. The other keys edit the text.
func (p *findPrompt) Key(name string, msg tea.KeyPressMsg) bool {
	switch {
	case name == "enter":
		p.keep(p.input.Value())
		return false
	case name == "esc", name == "ctrl+c", name == "backspace" && p.input.Value() == "":
		p.Cancel()
		return false
	}
	p.edit(func() { p.input.Key(msg) })
	return true
}

// Paste implements layer.
func (p *findPrompt) Paste(text string) {
	p.edit(func() { p.input.Paste(text) })
}

// Click implements layer. There are no rows to click.
func (p *findPrompt) Click(_, _ int) bool {
	return true
}

// Wheel implements layer. It does nothing, so that the page stays at what the
// search shows.
func (p *findPrompt) Wheel(int) {}

// Cancel implements layer.
func (p *findPrompt) Cancel() {
	p.revert()
}

// View implements layer.
func (p *findPrompt) View() layerView {
	return layerView{
		Status: "/" + p.input.Draw(),
		Cursor: layerCursor{Shown: true, InStatus: true, X: 1 + p.input.CursorX()},
	}
}

// edit runs change on the input, and searches when the text is not what it was:
// a move in the line leaves the page as it is.
func (p *findPrompt) edit(change func()) {
	before := p.input.Value()
	change()
	after := p.input.Value()
	if after != before {
		p.search(after)
	}
}

// openFind opens the prompt of the search in the page on the status line. The
// cursor follows the first match as the text is typed, "enter" keeps it, and
// "esc" puts the cursor and the earlier search back (section 7.3 of
// specs/docs-tui.md).
func (v *Viewer) openFind() {
	start := v.here()
	earlier := v.query
	// Each search starts from the same window, so that what it shows does not
	// depend on what was typed on the way.
	fromStart := func(q query) {
		v.restore(start)
		v.setQuery(q)
	}

	search := func(text string) {
		fromStart(textQuery(text))
		v.jumpToMatch(v.window.Cursor())
	}
	keep := func(text string) {
		switch {
		case text == "":
			// Nothing may have been typed, and then the earlier search is still there.
			v.setQuery(query{})
		case v.found.Len() == 0:
			v.say("no match: " + text)
		}
	}
	revert := func() {
		fromStart(earlier)
	}
	v.setLayer(newFindPrompt(search, keep, revert))
}
