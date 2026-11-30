package dapserver

import (
	"math"

	"github.com/google/go-dap"
)

// The code requests convert positions with the helper of exec_columns.go, through
// the two functions below, which add what these requests have of their own: a
// position of the program that has no column (0) has none for the client either,
// and a client's column of 0 or less is the absence of one.

// clientPos converts a position of the position table, on a file by its recorded
// path, to the client's. byteCol is the 1-based byte offset in the line, or 0 for a
// position that has no column, which stays 0.
func (g *codeGroup) clientPos(client dap.InitializeRequestArguments, file string, line, byteCol int) (clientLine, clientCol int) {
	cols := g.cols.For(client)
	clientLine = cols.ToClientLine(line)
	if byteCol < 1 {
		return clientLine, 0
	}
	return clientLine, cols.ToClientColumn(file, line, byteCol)
}

// serverPos is the inverse of clientPos: it converts a position of the client's to
// the position table's, a line and a 1-based byte column, which is 0 when the
// client gave none.
func (g *codeGroup) serverPos(client dap.InitializeRequestArguments, file string, line, col int) (serverLine, byteCol int) {
	cols := g.cols.For(client)
	serverLine = cols.FromClientLine(line)
	if col < 1 {
		return serverLine, 0
	}
	col = min(col, math.MaxInt32) // A client's number is not trusted to fit.
	return serverLine, cols.FromClientColumn(file, serverLine, col)
}
