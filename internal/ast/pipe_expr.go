package ast

import "github.com/dcaiafa/bag3l/internal/errlogger"

type PipeExpr struct {
	PosImpl

	Left  Expr
	Right Expr

	rewritten Call
}

func (e *PipeExpr) isExpr() {}

func (e *PipeExpr) SetRetN(logger errlogger.ErrLogger, n int) {
	e.rewritten.SetRetN(logger, n)
}

func (e *PipeExpr) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		e.rewrite(ctx)
	}

	ctx.RunPassChild(e, e.rewritten, pass)
}

func (e *PipeExpr) rewrite(ctx *Context) {
	if call, ok := e.Right.(Call); ok {
		call.SetPos(e.Pos())
		call.PrependArg(e.Left)
		e.rewritten = call
		e.Left = nil
		e.Right = nil
		return
	}

	e.rewritten = WithPos(e, &FuncCallExpr{
		Target: e.Right,
		Args:   Exprs{e.Left},
		RetN:   1,
	})

	e.Left = nil
	e.Right = nil
}
