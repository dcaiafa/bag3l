package ast

type BreakStmt struct {
	PosImpl
}

func (s *BreakStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		ctx.Emitter().MarkStmt(s.Pos())

		breaker := exitToLoop(ctx, s.Pos())
		if breaker == nil {
			ctx.Failf(
				s.Pos(), "'break' can only be used from inside a 'while' or 'for' loop")
			return
		}
		breaker.EmitBreak(s.Pos(), ctx.Emitter())
	}
}
