package ast

import (
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type TryCatchStmt struct {
	PosImpl

	tryBlock   AST
	catchBlock *catchBlock

	// implicit is true for a try block the compiler synthesizes, as opposed to
	// one the user wrote: see NewImplicitTryCatchStmt.
	implicit bool
}

func NewTryCatchStmt(
	tryBlock AST,
	catchVar *token.Token,
	catchStmts AST,
) *TryCatchStmt {
	return &TryCatchStmt{
		tryBlock: tryBlock,
		catchBlock: &catchBlock{
			catchVar: catchVar,
			stmts:    catchStmts,
		},
	}
}

// NewImplicitTryCatchStmt is NewTryCatchStmt for a try block that the compiler
// synthesizes around code of its own, which is what the rewrite of a `for` loop
// does. It emits the same code. The difference is in the debug table of the
// function, which records the catch handler as implicit, so that a debugger does
// not mistake the block for the program's own error handling (see
// vm.VM.DebugWillCatch).
func NewImplicitTryCatchStmt(
	tryBlock AST,
	catchVar *token.Token,
	catchStmts AST,
) *TryCatchStmt {
	s := NewTryCatchStmt(tryBlock, catchVar, catchStmts)
	s.implicit = true
	return s
}

func (s *TryCatchStmt) RunPass(ctx *Context, pass Pass) {
	var beginCatch, endCatch *vm.Label

	if pass == Emit {
		e := ctx.Emitter()
		beginCatch = e.NewLabel()
		endCatch = e.NewLabel()
		e.MarkStmt(s.Pos())
		e.EmitJump(s.Pos(), vm.OpBeginTry, beginCatch, 0)
	}

	ctx.RunPassChild(s, s.tryBlock, pass)

	if pass == Emit {
		ctx.Emitter().EmitJump(s.Pos(), vm.OpEndTry, endCatch, 0)
	}

	if pass == Emit {
		ctx.Emitter().ResolveLabel(beginCatch)
		if s.implicit {
			ctx.Emitter().DeclareImplicitCatch()
		}
	}

	ctx.RunPassChild(s, s.catchBlock, pass)

	if pass == Emit {
		ctx.Emitter().ResolveLabel(endCatch)
	}
}

type catchBlock struct {
	PosImpl

	catchVar *token.Token
	stmts    AST

	scope    scope.Scope
	catchSym symbol.Symbol
}

var _ Scope = (*catchBlock)(nil)

func (b *catchBlock) Scope() scope.Scope {
	return b.scope
}

func (b *catchBlock) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		b.scope = scope.NewScope(scope.Block)

		if b.catchVar != nil {
			l := ctx.CurrentFunc().NewLocal()
			l.SetName(b.catchVar.Str)
			l.SetPos(b.catchVar.Pos)
			if !b.scope.PutSymbol(ctx, l) {
				return
			}
			b.catchSym = l
		}

	case Emit:
		// The catch variable is declared in a block of its own that surrounds the
		// catch statements.
		ctx.Emitter().BeginBlock()

		if b.catchSym != nil {
			// The thrown error is already on top of the stack; store it directly
			// into the catch variable.
			emitVariableInit(ctx, b.stmts.Pos(), b.catchSym)
			emitSymbolStore(b.stmts.Pos(), ctx.Emitter(), b.catchSym)
			declareLocal(ctx.Emitter(), b.catchSym)
		} else {
			ctx.Emitter().Emit(b.stmts.Pos(), vm.OpPop, 1, 0)
		}
	}

	ctx.RunPassChild(b, b.stmts, pass)

	if pass == Emit {
		ctx.Emitter().EndBlock()
	}
}
