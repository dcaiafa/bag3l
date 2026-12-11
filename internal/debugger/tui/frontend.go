package tui

// Selection is what decides whether a debugger mode (bag3l --debug, bag3l --debug-attach) runs the TUI or
// line mode (specs/debugger.md sections 4 and 17): what the standard streams are, and which of the flags
// that ask for line mode were given.
type Selection struct {
	// InputIsTerminal and OutputIsTerminal say that the standard input and the standard output are
	// terminals. The TUI reads the keys from the one and draws on the other, so it needs both.
	InputIsTerminal  bool
	OutputIsTerminal bool

	// NoTUI is --no-tui.
	NoTUI bool

	// Exec says that --exec or -x was given: the commands that the user wrote are to run and the
	// debugger is to end with them, as a script does, which the TUI does not do.
	Exec bool

	// JSON is --json, which is line mode's: one object for each result and event, and no screen.
	JSON bool
}

// UseTUI reports whether the debugger runs the TUI, which it does when both the standard input and the
// standard output are terminals and none of --no-tui, --exec (-x) and --json is given. Otherwise it runs
// line mode. --init does not make a difference: the TUI runs the commands of the file in its console, before
// the first prompt.
func (s Selection) UseTUI() bool {
	return s.InputIsTerminal && s.OutputIsTerminal && !s.NoTUI && !s.Exec && !s.JSON
}
