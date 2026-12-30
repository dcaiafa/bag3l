package ast

import "github.com/dcaiafa/bag3l/internal/token"

// ConstDecl is a `const` declaration. Pos is the position of the keyword.
type ConstDecl struct {
	Doc     *Doc
	Pos     token.Pos
	ID      Token
	TypeRef *TypeRef
	Value   *ConstValue
}

func (d *ConstDecl) RunPass(ctx *Context, pass Pass) {
	if pass == Check {
		ctx.Analysis.AddConst(d.ID.Str, d.TypeRef.ID.Str, d.Value.Expr)
	}
}
