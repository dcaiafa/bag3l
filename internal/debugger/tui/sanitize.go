package tui

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/sanitize"
)

// SanitizeText makes text from the debuggee, or from its files, safe to show (spec 16.4). Output
// lines, variable names and values, error messages, frame names and the lines of the source
// are all written by whoever wrote the debuggee, and the renderer parses the escape sequences
// in the strings that it draws: one CSI with more than 32 parameters panics the renderer of
// Bubble Tea with a version of github.com/charmbracelet/x/ansi before v0.11.10, and takes the
// whole interface with it. Whatever the version, text of the debuggee must not be able to
// change the title, move the cursor, switch the modes of the terminal, or color the interface.
//
// SanitizeText removes every escape sequence (CSI, OSC, DCS, SOS, PM and APC, and the others
// of two or three bytes), the other control characters (C0, DEL and C1) and the carriage
// return; turns a tab into four spaces; replaces each byte that is not valid UTF-8 with U+FFFD;
// and removes the newline too: the text is one line, so callers split lines first. An
// unterminated string sequence (an OSC with no end) is cut at its line. It removes the
// characters that change the direction of the text around them (U+202A to U+202E and U+2066 to
// U+2069) and the line and paragraph separators (U+2028, U+2029) as well, and leaves the
// zero-width characters, the joiner of emoji among them.
//
// Text of the debuggee must go through it before it is shown. The root model should call it where
// a session event becomes a message, once, so that no pane can forget to; Screen.Tabs does it for
// the titles of the panes. It returns s itself, without allocating, when there is nothing to
// change in it.
func SanitizeText(s string) string {
	return strings.ReplaceAll(sanitize.Text(s), "\n", "")
}
