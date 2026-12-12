package ast

type FormatExpr struct {
	PosImpl
	Target Expr
	Format string
}

func (e *FormatExpr) isExpr() {}

func (e *FormatExpr) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		formatExpr := &FuncCallExpr{
			Target: &SimpleRef{
				ID: Ident{Name: "$format"},
			},
			Args: []Expr{
				e.Target,
				&LiteralExpr{
					Val: e.Format,
				},
			},
			RetN: 1,
		}
		e.Target = formatExpr
	}

	ctx.RunPassChild(e, e.Target, pass)
}
