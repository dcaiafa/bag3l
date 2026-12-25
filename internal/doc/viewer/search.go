package viewer

// searchMemory is what the search of all the documentation keeps from one time
// that it is open to the next: its term, its results and the selection (section
// 7.4 and D6 of specs/docs-tui.md).
type searchMemory struct{}

// openSearch opens the search of all the documentation over the window, for the
// term. With "" it is as it was when it was last closed (section 7.4 of
// specs/docs-tui.md).
func (v *Viewer) openSearch(term string) {
	v.say("not implemented yet")
}
