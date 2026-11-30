package ast

import "github.com/dcaiafa/bag3l/internal/vm"

type DeferStmt struct {
	PosImpl

	deferred *deferred
}

func NewDeferStmt(callExpr *FuncCallExpr) *DeferStmt {
	return &DeferStmt{
		deferred: newDeferred(callExpr),
	}
}

func (s *DeferStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		// The thunk is synthesized and has no tokens of its own. It is declared
		// where the `defer` is. The parser positions the statement after it
		// creates it, so this is the first point at which the position is known.
		s.deferred.SetDeclPos(s.Pos())
	}

	if pass == Emit {
		// The thunk is emitted first, into its own function. The statement start
		// is the first instruction after it in this function: the code that
		// builds the closure.
		ctx.Emitter().MarkStmt(s.Pos())
	}

	ctx.RunPassChild(s, s.deferred, pass)

	if pass == Emit {
		ctx.Emitter().Emit(s.Pos(), vm.OpDefer, 0, 0)
	}
}

type deferred struct {
	Func
}

func newDeferred(callExpr *FuncCallExpr) *deferred {
	d := new(deferred)
	d.Block = &StmtBlock{
		Stmts: ASTs{
			// The deferred call runs in the thunk, where it is the only statement.
			// Give it the position of the call so that it has a statement start.
			WithPos(callExpr, &ExprStmt{Expr: callExpr}),
		},
	}
	d.DebugName = "$defer"
	d.IsClosure = true
	d.Kind = vm.FnKindDeferThunk
	return d
}

func (d *deferred) RunPass(ctx *Context, pass Pass) {
	d.Func.RunPass(ctx, pass)
}
