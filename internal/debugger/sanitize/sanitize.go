package sanitize

import (
	"strings"
	"unicode/utf8"
)

// tab is what a tab in the text of the debuggee becomes (spec 16.4).
const tab = "    "

// Text makes text that comes from the debuggee or from its files fit to be shown on a
// terminal (spec 16.4): a debuggee must not be able to change the title, move the cursor,
// switch the modes of the terminal, color what the debugger shows or crash the renderer.
// Escape sequences are removed whole (CSI, OSC, DCS, SOS, PM and APC, and the others of two
// or three bytes), and so are the other control characters of C0 and C1, DEL and the
// carriage return; a tab becomes four spaces, and a byte that is not valid UTF-8 becomes
// U+FFFD. The newline is kept: it is how lines of text end. An unterminated string sequence
// (OSC and the like) is cut at the end of its line, so that it cannot swallow what follows.
//
// The characters that change the direction in which the text around them is shown are removed
// too: the embeddings and overrides (U+202A to U+202E) and the isolates (U+2066 to U+2069), with
// which a debuggee could make a line read as something other than what it is, and so are the
// line and paragraph separators (U+2028, U+2029), which a renderer may take for line breaks. The
// zero-width characters stay, the joiner among them: emoji and some scripts are made with it.
//
// Text returns s itself, without allocating, when there is nothing to change in it.
func Text(s string) string {
	if !needsSanitizing(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch {
		case r == utf8.RuneError && size == 1:
			b.WriteRune(utf8.RuneError)
		case r == '\n':
			b.WriteByte('\n')
		case r == '\t':
			b.WriteString(tab)
		case r == 0x1b:
			i = skipEscape(s, i)
		case r == 0x9b: // The C1 form of ESC [.
			i = skipCSI(s, i)
		case r == 0x90 || r == 0x98 || r == 0x9d || r == 0x9e || r == 0x9f: // DCS, SOS, OSC, PM, APC.
			i = skipString(s, i)
		case r < 0x20 || (0x7f <= r && r <= 0x9f):
			// A control character: dropped.
		case isBidiOrSeparator(r):
			// Dropped, as the control characters are.
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// needsSanitizing reports whether s has anything that Text would change: it is the fast path
// of the text that is plain, which almost all of it is, whether it is ASCII or not.
func needsSanitizing(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\n':
			// Kept.
		case c < 0x20 || c == 0x7f:
			return true
		case c >= 0x80:
			r, size := utf8.DecodeRuneInString(s[i:])
			if (r == utf8.RuneError && size == 1) || (0x80 <= r && r <= 0x9f) || isBidiOrSeparator(r) {
				return true
			}
			i += size - 1
		}
	}
	return false
}

// isBidiOrSeparator reports whether r is a bidirectional formatting character (the embeddings and
// overrides U+202A to U+202E, the isolates U+2066 to U+2069) or the line or paragraph separator
// (U+2028, U+2029): what Text removes besides the control characters.
func isBidiOrSeparator(r rune) bool {
	return (0x202a <= r && r <= 0x202e) || (0x2066 <= r && r <= 0x2069) || r == 0x2028 || r == 0x2029
}

// skipEscape returns the index after the escape sequence whose ESC is just before i.
func skipEscape(s string, i int) int {
	if i >= len(s) {
		return i
	}
	switch s[i] {
	case '[':
		return skipCSI(s, i+1)
	case ']', 'P', 'X', '^', '_':
		return skipString(s, i+1)
	}
	// Any other: intermediate bytes, and one final byte (ESC ( B, ESC 7, ESC M).
	for i < len(s) && 0x20 <= s[i] && s[i] <= 0x2f {
		i++
	}
	if i < len(s) && 0x30 <= s[i] && s[i] <= 0x7e {
		i++
	}
	return i
}

// skipCSI returns the index after the control sequence whose introducer ends just
// before i: parameter and intermediate bytes, and the final byte.
func skipCSI(s string, i int) int {
	for i < len(s) && 0x20 <= s[i] && s[i] <= 0x3f {
		i++
	}
	if i < len(s) && 0x40 <= s[i] && s[i] <= 0x7e {
		i++
	}
	return i
}

// skipString returns the index after the control string whose introducer ends just
// before i: up to BEL or ST (ESC \, or U+009C), which end it. A newline, or an escape
// sequence that is not ST, ends what is skipped, and is not part of it.
func skipString(s string, i int) int {
	for i < len(s) {
		switch {
		case s[i] == 0x07:
			return i + 1
		case s[i] == 0x1b:
			if i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
			return i
		case s[i] == '\n':
			return i
		case strings.HasPrefix(s[i:], "\u009c"):
			return i + len("\u009c")
		}
		i++
	}
	return i
}
