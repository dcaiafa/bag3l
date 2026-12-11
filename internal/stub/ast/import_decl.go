package ast

import "github.com/dcaiafa/bag3l/internal/token"

// ImportDecl is an `import` declaration. Pos is the position of the keyword.
// It has no Doc: a comment before an import documents nothing.
type ImportDecl struct {
	Pos    token.Pos
	Alias  string
	Import string
}

func (d *ImportDecl) RunPass(ctx *Context, pass Pass) {
	if pass == Check {
		err := ctx.Analysis.AddImport(d.Alias, d.Import)
		if err != nil {
			ctx.Failf(token.Pos{}, "%v", err)
			return
		}
	}
}
