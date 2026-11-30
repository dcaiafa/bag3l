package tui

// History is where the lines that the user types at the console are kept from one run of the debugger
// to the next (cmd/bag3l gives the file that spec 14.1 describes, the one that line mode's editor
// keeps its lines in as well). The Console pane starts its own history with the lines that Lines
// returns, and passes on each line that it adds to its own: a line that the user typed at the
// prompt of the Command state, which is what the history is made of (CommandMsg.Typed), and neither a
// blank one nor a repeat of the one before.
type History interface {
	// Lines returns the lines that were typed before, the oldest first.
	Lines() []string

	// Add keeps a line that was typed. It does not fail the console: what cannot be kept is the
	// History's to tell.
	Add(line string)
}
