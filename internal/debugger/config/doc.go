// Package config reads the configuration file of the debugger, debugger.yaml, and keeps its
// history file (specs/debugger.md section 14.1 is the reference for the format of both).
//
// The file has five optional sections: keys (the key map), colors (the theme), layout (the layout
// the TUI starts with), error_filters (the error filters a session starts with) and startup
// (commands to run first), and one optional setting, inline_values (whether the Source pane of the
// TUI shows its inline values from the start). Load reads it and Parse reads the text, and both return a Config, which is
// plain data: nothing in it is a type of the TUI or of the session that applies it. The package does
// not import the TUI, so that the code that applies a section is not the code that reads it, and each
// value is checked as far as it can be checked here:
//
//   - the shape of the file: a mapping of sections, each of the kind that it is, with no field that
//     nothing reads (a misspelled one is an error and not a setting that has no effect), and no field
//     given twice;
//   - the names that are fixed: the groups and the panes of a binding, the layouts, the roles of the
//     theme, the error filters;
//   - the values: a color is one that the terminal can show, and a startup command parses as a
//     command of the command language (cmdlang).
//
// What is left to whoever applies a section is what only it knows: whether an action exists, what a
// key sequence is, whether the keys conflict (tui.CheckUserConfig checks them). A value has the Pos of
// where it was read, and Pos.Errorf makes an *Error at it, so that those messages say the file, the
// line and the keys too.
//
// Every mistake in a file has a message of the form "FILE:LINE: PATH: what is wrong", where PATH is
// the keys that lead to the value ("keys[2].keys[0]", "colors.match.fg", "startup[0]"), and Parse
// reports all that it finds and not only the first. A file that does not exist is not a mistake.
//
// History is the other half: the file of the commands that the user typed, shared by the line mode
// and the console of the TUI.
package config
