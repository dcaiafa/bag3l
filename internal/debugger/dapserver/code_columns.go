package dapserver

import (
	"github.com/google/go-dap"
)

// This file is the minimal conversion that the code requests need between the
// coordinates of the position table (a line from 1, and a column that is a
// 1-based offset in bytes into the line) and the client's: a line and a column
// counted from the base the client declared in initialize, and a column in UTF-16
// code units (spec 13.3). The general helper of the execution requests does the
// same and more, and replaces this file: the rest of the package knows how a
// position is converted only through clientPos and serverPos, and makes the
// columns of a file with newFileColumns.

// fileColumns converts the positions of one source file, which it reads the lines
// of. A nil *fileColumns is a file whose text is not known: a column is taken to
// be in bytes, which is what it is for ASCII text.
type fileColumns struct {
	text   string
	starts []int // The offset in text at which each line starts.
}

func newFileColumns(text string) *fileColumns {
	starts := []int{0}
	for i := range len(text) {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return &fileColumns{text: text, starts: starts}
}

// lineText returns the text of a line, from 1, without its newline.
func (f *fileColumns) lineText(line int) (string, bool) {
	if f == nil || line < 1 || line > len(f.starts) {
		return "", false
	}
	text := f.text[f.starts[line-1]:]
	if line < len(f.starts) {
		text = f.text[f.starts[line-1] : f.starts[line]-1]
	}
	return text, true
}

// clientPos converts a position of the position table to the client's. byteCol is
// the 1-based byte offset in the line, or 0 for a position that has no column, which
// stays 0. The client's column is the number of UTF-16 code units before the
// position, from the client's base; a position past the end of the line is counted
// a unit to a byte.
func (f *fileColumns) clientPos(client dap.InitializeRequestArguments, line, byteCol int) (clientLine, clientCol int) {
	clientLine = line
	if !client.LinesStartAt1 {
		clientLine--
	}
	if byteCol < 1 {
		return clientLine, 0
	}

	offset := byteCol - 1
	units := offset
	text, ok := f.lineText(line)
	if ok {
		prefix := text[:min(offset, len(text))]
		units = offset - len(prefix)
		for _, r := range prefix {
			units++
			if r >= 0x10000 {
				units++
			}
		}
	}
	if client.ColumnsStartAt1 {
		units++
	}
	return clientLine, units
}

// serverPos is the inverse of clientPos: it converts a position of the client's to
// the position table's, a line and a 1-based byte column, which is 0 when the
// client gave none (a column of 0 is the absence of one). A column that is inside a
// character is the character's start, and one past the end of the line is a byte to
// a unit past it.
func (f *fileColumns) serverPos(client dap.InitializeRequestArguments, line, col int) (serverLine, byteCol int) {
	serverLine = line
	if !client.LinesStartAt1 {
		serverLine++
	}
	if col < 1 {
		return serverLine, 0
	}

	units := col
	if client.ColumnsStartAt1 {
		units--
	}
	units = min(units, 1<<31) // A client's number is not trusted to fit.
	text, ok := f.lineText(serverLine)
	if !ok {
		return serverLine, units + 1
	}
	n := 0
	for i, r := range text {
		width := 1
		if r >= 0x10000 {
			width = 2
		}
		if units < n+width {
			return serverLine, i + 1
		}
		n += width
	}
	return serverLine, len(text) + 1 + (units - n)
}
