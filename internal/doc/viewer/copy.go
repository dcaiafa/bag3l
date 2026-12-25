package viewer

import tea "charm.land/bubbletea/v2"

// copyExample copies the program of the example under the cursor, or the output
// when the cursor is in that, as the documentation has it (section 6.2 of
// specs/docs-tui.md).
func (v *Viewer) copyExample() tea.Cmd {
	v.say("not implemented yet")
	return nil
}

// copyKey copies the key of the thing of the page, which --docs and --doc-get
// take (section 6.1 of specs/docs-tui.md).
func (v *Viewer) copyKey() tea.Cmd {
	v.say("not implemented yet")
	return nil
}
