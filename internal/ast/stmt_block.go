package ast

import (
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/token"
)

type StmtBlock struct {
	PosImpl

	Stmts ASTs

	scope scope.Scope
}

var _ Scope = (*StmtBlock)(nil)

func (b *StmtBlock) Scope() scope.Scope {
	return b.scope
}

func (b *StmtBlock) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		b.scope = scope.NewScope(scope.Block)

	case Emit:
		ctx.Emitter().BeginBlock()
	}
	ctx.RunPassChild(b, b.Stmts, pass)

	if pass == Emit {
		// A statement mark still pending here belongs to a statement that emitted
		// no instruction (such as `var x` with no initializer). Cancel it so that
		// it does not flag whatever is emitted after the block, for example the
		// jump that follows an `if` body or the implicit return of a function.
		ctx.Emitter().MarkStmt(token.Pos{})

		// The variables declared in the block go out of scope here.
		ctx.Emitter().EndBlock()
	}
}
