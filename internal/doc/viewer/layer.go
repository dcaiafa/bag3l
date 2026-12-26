package viewer

import tea "charm.land/bubbletea/v2"

// layer is what has the input in place of the page: an overlay, or the prompt of
// the search in the page (sections 6.3, 6.4 and 7.3 to 7.5 of
// specs/docs-tui.md).
//
// The viewer has at most one. It calls Resize before anything else, and again
// when the size of the screen changes. A layer is open until Key or Click returns
// false, and the viewer then drops it, or until something else closes it, such as
// a click outside its rows, and the viewer then calls Cancel and drops it.
//
// A layer acts on the viewer through the functions that it is made with, so that
// none of them knows the Viewer. It can open another page through one of them and
// return false in the same call.
type layer interface {
	// Resize gives the layer its room: its rows are w cells wide, and there are no
	// more than h of them, the frame included. The room can be smaller than what
	// the layer has to show, down to nothing.
	Resize(w, h int)

	// Key takes a key press, and returns false when the layer is done. Every key
	// comes here while it is open, "esc" and "ctrl+c" included, so the layer has to
	// close on those that are to close it. Only "ctrl+l" and "ctrl+z" never come,
	// which the viewer takes first. name is what tuikit.KeyName gives for msg.
	Key(name string, msg tea.KeyPressMsg) (open bool)

	// Paste takes what the terminal pasted.
	Paste(text string)

	// Click takes a click of the left button on a cell of the rows that View gave,
	// those of the frame included, and returns false when the layer is done. A
	// layer with no rows gets none: any click is outside of it.
	Click(x, y int) (open bool)

	// Wheel takes a turn of the mouse wheel: rows is how many rows to scroll, up
	// when negative.
	Wheel(rows int)

	// Cancel is called when something else closes the layer. It does what "esc"
	// does, such as putting back what the layer changed on the way. It is not
	// called after Key or Click returned false.
	Cancel()

	// View returns what the layer shows, which the viewer asks for each time that
	// it draws.
	View() layerView
}

// layerView is what a layer shows.
type layerView struct {
	// Rows are drawn over the page, from the row under the header and from the
	// first column, with their looks. A prompt has none.
	Rows []string
	// Status is the left of the status line, in place of what the page has there.
	Status string
	// Place is where the layer is scrolled to, as scrollPlace gives it. It is at the
	// right of the status line, in place of all that the page has there. A prompt
	// has none, and what the page has stays.
	Place  string
	Cursor layerCursor
}

// layerCursor is where the cursor of the terminal is. The zero one is hidden.
type layerCursor struct {
	Shown    bool
	InStatus bool // X is a cell of the status line; otherwise X and Y are of Rows.
	X, Y     int
}
