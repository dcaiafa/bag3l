package ast

type WhileStmt struct {
	PosImpl

	Predicate Expr
	Block     *StmtBlock

	loop *Loop
}

func (s *WhileStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		s.loop = &Loop{
			PosImpl:   s.PosImpl,
			Predicate: s.Predicate,
			Block:     s.Block,
		}

		s.Predicate = nil
		s.Block = nil
	}

	if pass == Emit {
		// The statement start is the first instruction of the predicate, which is
		// where the loop jumps back to, so it is reached on every iteration.
		ctx.Emitter().MarkStmt(s.Pos())
	}

	ctx.RunPassChild(s, s.loop, pass)
}
