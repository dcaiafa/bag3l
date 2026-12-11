package ast

import "github.com/dcaiafa/bag3l/internal/token"

// Unit is a whole `.stubgen` file. Pos is the position of the `package`
// keyword, and Doc is the doc comment of the package declaration.
type Unit struct {
	Doc     *Doc
	Pos     token.Pos
	Package token.Token
	Decls   ASTs
}

func (u *Unit) RunPass(ctx *Context, pass Pass) {
	if pass == Check {
		ctx.Analysis.SetPackage(u.Package.Str)
	}

	ctx.RunPassChild(u, u.Decls, pass)
}
