package viewer

import tea "charm.land/bubbletea/v2"

// mouse acts on a click or a turn of the wheel while no layer is open (section
// 6.3 of specs/docs-tui.md). A click of the left button on a link follows it, on
// other text it puts the cursor there, and in the header it does what the part
// under it says. The wheel scrolls by three lines, and the back and forward
// buttons go back and forward.
func (v *Viewer) mouse(msg tea.Msg) tea.Cmd {
	return nil // Not implemented yet.
}
