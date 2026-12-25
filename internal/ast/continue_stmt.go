package ast

type ContinueStmt struct {
	PosImpl
}

func (s *ContinueStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		ctx.Emitter().MarkStmt(s.Pos())

		continuer := exitToLoop(ctx, s.Pos())
		if continuer == nil {
			ctx.Failf(
				s.Pos(), "'continue' can only be used from inside a 'while' or 'for' loop")
			return
		}
		continuer.EmitContinue(s.Pos(), ctx.Emitter())
	}
}
