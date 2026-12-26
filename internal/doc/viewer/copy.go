package viewer

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
)

// copyExample copies the program of the example that the line of the cursor is
// of, or the output when the line is in that, as the documentation has it
// (section 6.2 of specs/docs-tui.md).
func (v *Viewer) copyExample() tea.Cmd {
	code := v.window.Page().CodeAt(v.window.Cursor().Line)
	if code == nil {
		v.say("no example here")
		return nil
	}

	unit := "bytes"
	if len(code.Text) == 1 {
		unit = "byte"
	}
	return v.copyText(code.Text, fmt.Sprintf("copied %d %s", len(code.Text), unit))
}

// copyKey copies the key of the thing of the page, which --docs and --doc-get
// take (section 6.1 of specs/docs-tui.md). The home page is of no thing.
func (v *Viewer) copyKey() tea.Cmd {
	id := v.window.Page().ID()
	if id == "" {
		v.say("no key here")
		return nil
	}

	// A page is only made of a thing that the index has.
	thing, _ := v.index.Thing(id)
	return v.copyText(thing.Key(), "copied "+thing.Key())
}
