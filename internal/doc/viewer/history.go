package viewer

// entry is a page and the place in it.
type entry struct {
	ID     string
	Width  int // The width that the page had: Cursor and Top are right at it.
	Cursor cellPos
	Top    int
	Place  place // For another width.
}

// history is the places that the reader has been at, in order, with one of them
// the current one, as in a browser (section 7.1 of specs/docs-tui.md). It always
// has at least one entry.
type history struct {
	entries []entry
	current int // The index in entries of the current one.
}

// newHistory returns the history that has only first.
func newHistory(first entry) *history {
	return &history{entries: []entry{first}}
}

// Current returns the current entry.
func (h *history) Current() entry {
	return h.entries[h.current]
}

// Update replaces the current entry with e.
func (h *history) Update(e entry) {
	h.entries[h.current] = e
}

// Push drops the entries after the current one, and adds e as the current one.
func (h *history) Push(e entry) {
	h.entries = append(h.entries[:h.current+1], e)
	h.current++
}

// Back moves to the entry before the current one, and returns it. At the first
// one it changes nothing and returns false.
func (h *history) Back() (entry, bool) {
	if !h.CanBack() {
		return entry{}, false
	}
	h.current--
	return h.Current(), true
}

// Forward moves to the entry after the current one, and returns it. At the last
// one it changes nothing and returns false.
func (h *history) Forward() (entry, bool) {
	if !h.CanForward() {
		return entry{}, false
	}
	h.current++
	return h.Current(), true
}

// CanBack reports whether there is an entry before the current one.
func (h *history) CanBack() bool {
	return h.current > 0
}

// CanForward reports whether there is an entry after the current one.
func (h *history) CanForward() bool {
	return h.current < len(h.entries)-1
}
