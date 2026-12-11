package ast

import "github.com/dcaiafa/bag3l/internal/token"

// Doc is the doc comment of a declaration: the run of `//` comment lines right
// before it (see section 4.1 of specs/docs.md). The generator ignores it.
type Doc struct {
	// Text is the comment lines without the leading "//" and one following
	// space, joined with "\n".
	Text string

	// Pos is the position of the first line.
	Pos token.Pos
}

func (d *Doc) RunPass(ctx *Context, pass Pass) {
}
