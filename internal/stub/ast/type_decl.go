package ast

import (
	"github.com/dcaiafa/bag3l/internal/stub/analysis"
	"github.com/dcaiafa/bag3l/internal/token"
)

// TypeDecl is a `type` declaration. Pos is the position of the keyword.
type TypeDecl struct {
	Doc    *Doc
	Pos    token.Pos
	ID     Token
	GoType *GoType
}

// RunPass does nothing: a type is declared by Declare, which comes before any
// pass over the declarations of the file.
func (d *TypeDecl) RunPass(ctx *Context, pass Pass) {}

// Declare makes the type known to the other declarations.
func (d *TypeDecl) Declare(ctx *Context) {
	typ := analysis.Type{
		Name: d.ID.Str,
		GoType: analysis.GoType{
			Ref:     d.GoType.Ref,
			Package: d.GoType.Package.Str,
			Name:    d.GoType.ID.Str,
		},
	}
	err := ctx.Analysis.AddGoType(typ)
	if err != nil {
		ctx.Failf(token.Pos{}, "%s", err.Error())
	}
}
