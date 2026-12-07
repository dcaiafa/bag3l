package ast

type ContinueStmt struct {
	PosImpl
}

func (s *ContinueStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		ctx.Emitter().MarkStmt(s.Pos())

		var continuer BreakContinueEmitter
	Loop:
		for i := 0; i < ctx.Len(); i++ {
			switch ast := ctx.Peek(i).(type) {
			case BreakContinueEmitter:
				continuer = ast
				break Loop
			case *Func:
				break Loop
			}
		}
		if continuer == nil {
			ctx.Failf(
				s.Pos(), "'continue' can only be used from inside a 'while' or 'for' loop")
			return
		}
		continuer.EmitContinue(s.Pos(), ctx.Emitter())
	}
}
