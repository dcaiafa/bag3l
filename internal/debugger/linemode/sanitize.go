package linemode

import "github.com/dcaiafa/bag3l/internal/debugger/sanitize"

// Sanitize makes text that comes from the debuggee or from its files fit to be shown on a
// terminal (spec 16.4): a debuggee must not be able to change the title, move the cursor,
// switch the modes of the terminal or color what the debugger shows. Escape sequences are
// removed whole (CSI, OSC, DCS, SOS, PM and APC, and the others of two or three bytes), and
// so are the other control characters of C0 and C1, DEL and the carriage return; a tab
// becomes four spaces, and a byte that is not valid UTF-8 becomes U+FFFD. The newline is
// kept: it is how lines of text end. An unterminated string sequence (OSC and the like) is
// cut at the end of its line, so that it cannot swallow what follows. The characters that
// change the direction of the text around them (U+202A to U+202E, U+2066 to U+2069) and the
// line and paragraph separators (U+2028, U+2029) are removed too.
//
// It is sanitize.Text, which the TUI shares: the code is in internal/debugger/sanitize.
func Sanitize(s string) string {
	return sanitize.Text(s)
}
