package dapserver

import (
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/google/go-dap"
)

// This file converts the positions of the program to and from the positions a
// client uses, and nothing else: it depends on no other file of the package, so
// that every handler that reports or takes a position can use it.
//
// The position table of the compiler counts lines from 1 and columns as 1-based
// byte offsets in the line (specs/debugger.md section 6.1). DAP counts columns in
// UTF-16 code units, and the client says where it starts counting lines and
// columns (the linesStartAt1 and columnsStartAt1 of its initialize request, which
// Session.Client keeps). A line that has only ASCII before the column is the same
// in both, which is why a conversion that is wrong goes unnoticed until a
// character that is not ASCII comes before a statement on its line.
//
// The conversion reads the line from the retained source text, which the compiler
// keeps only when the debugger is enabled (specs/debugger.md section 6.3). A file
// whose text was not retained, or a line the file does not have, is converted as
// if every character were one byte and one UTF-16 code unit, which is right for
// ASCII and a harmless approximation for anything else.

// sourceLines gives the lines of the retained source files. It is safe for
// concurrent use. Create it with newSourceLines.
type sourceLines struct {
	text func(path string) (string, bool)

	mu     sync.Mutex
	starts map[string][]int // path -> byte offset of the start of each line, built when first needed.
}

// newSourceLines returns the lines of the files that text finds, by the path the
// compiler recorded. text returns false for a path it does not have, or whose text
// was not retained. The text of a file must not change.
func newSourceLines(text func(path string) (string, bool)) *sourceLines {
	return &sourceLines{text: text, starts: make(map[string][]int)}
}

// Line returns line (1-based) of file, without its line terminator, and false when
// the text of the file is not known or has no such line.
func (s *sourceLines) Line(file string, line int) (string, bool) {
	text, ok := s.text(file)
	if !ok {
		return "", false
	}
	starts := s.lineStarts(file, text)
	if line < 1 || line > len(starts) {
		return "", false
	}
	end := len(text)
	if line < len(starts) {
		end = starts[line] - 1 // Before the "\n".
	}
	return strings.TrimSuffix(text[starts[line-1]:end], "\r"), true
}

// lineStarts returns the offsets of the starts of the lines of text, which is the
// text of file. Finding a line without it costs a scan of the file, which a stack
// of thousands of frames would repeat for each.
func (s *sourceLines) lineStarts(file, text string) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	starts, ok := s.starts[file]
	if ok {
		return starts
	}
	starts = []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	s.starts[file] = starts
	return starts
}

// For returns the converter for a client that counts as the arguments of its
// initialize request say (Session.Client).
func (s *sourceLines) For(client dap.InitializeRequestArguments) clientColumns {
	return clientColumns{
		lines:           s,
		linesStartAt1:   client.LinesStartAt1,
		columnsStartAt1: client.ColumnsStartAt1,
	}
}

// clientColumns converts positions between the program's and one client's. It is a
// small value: make one per request with sourceLines.For.
//
// The program's positions are a line from 1, and a column that is a 1-based byte
// offset into the line, or 0 for none. The client's are a line and a column that
// start at 0 or at 1 as it chose, with the column in UTF-16 code units.
type clientColumns struct {
	lines           *sourceLines
	linesStartAt1   bool
	columnsStartAt1 bool
}

// ToClientLine converts a line of the program to the client's.
func (c clientColumns) ToClientLine(line int) int {
	if c.linesStartAt1 {
		return line
	}
	return line - 1
}

// FromClientLine converts a line of the client to the program's.
func (c clientColumns) FromClientLine(line int) int {
	if c.linesStartAt1 {
		return line
	}
	return line + 1
}

// firstColumn is the number the client gives the first column of a line.
func (c clientColumns) firstColumn() int {
	if c.columnsStartAt1 {
		return 1
	}
	return 0
}

// ToClientColumn converts byteCol, a 1-based byte column on line (1-based) of file,
// to the client's column. A byteCol below 1 means that the position has no column,
// and is the first column of the line: a stack frame that is not at the start of a
// statement is only known by its line.
func (c clientColumns) ToClientColumn(file string, line, byteCol int) int {
	if byteCol < 1 {
		return c.firstColumn()
	}
	text, ok := c.lines.Line(file, line)
	if !ok {
		return byteCol - 1 + c.firstColumn()
	}
	return utf16Before(text, byteCol-1) + c.firstColumn()
}

// FromClientColumn converts col, the client's column on line (1-based, the
// program's) of file, to a 1-based byte column. A column before the first one the
// client has, which is what a request that gave no column has (go-dap cannot tell it
// from a zero), is 0: no column. A column past the end of the line is past the end
// in bytes too, so that it still finds no statement start on the line.
func (c clientColumns) FromClientColumn(file string, line, col int) int {
	units := col - c.firstColumn()
	if units < 0 {
		return 0
	}
	text, ok := c.lines.Line(file, line)
	if !ok {
		return units + 1
	}
	return bytesOfUTF16(text, units) + 1
}

// utf16Before returns the number of UTF-16 code units that the first n bytes of s
// take, counting only the characters that end at or before n: an offset inside a
// character is taken to be before it. A byte that is not valid UTF-8 counts as one
// unit, as a decoder that substitutes U+FFFD for it would have it.
func utf16Before(s string, n int) int {
	units := 0
	for i := 0; i < len(s) && i < n; {
		r, size := utf8.DecodeRuneInString(s[i:])
		if i+size > n {
			break
		}
		units += utf16Len(r)
		i += size
	}
	return units
}

// bytesOfUTF16 returns the byte offset in s of the character at the given number of
// UTF-16 code units from its start. A count that falls between the two halves of a
// surrogate pair is the start of the character. A count past the end of s is past
// the end of s by as many bytes.
func bytesOfUTF16(s string, units int) int {
	i, u := 0, 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		w := utf16Len(r)
		if u+w > units {
			return i
		}
		u += w
		i += size
	}
	return len(s) + (units - u)
}

// utf16Len returns the number of UTF-16 code units of the rune r.
func utf16Len(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}
