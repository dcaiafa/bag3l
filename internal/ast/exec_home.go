package ast

type ExecHome struct {
	PosImpl
	suggar AST
}

func (e *ExecHome) isExpr() {}

func (e *ExecHome) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		e.suggar = &FuncCallExpr{
			Target: &SimpleRef{
				ID: Ident{Name: "$home"},
			},
			RetN: 1,
		}
	}
	ctx.RunPassChild(e, e.suggar, pass)
}
