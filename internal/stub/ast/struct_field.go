package ast

import "github.com/dcaiafa/bag3l/internal/token"

// StructField is a field of a `struct` declaration. Pos is the position of the
// field's name.
type StructField struct {
	Doc  *Doc
	Pos  token.Pos
	Name string
	Type *TypeRef
}

func (f *StructField) RunPass(ctx *Context, pass Pass) {
	ctx.RunPassChild(f, f.Type, pass)
}
