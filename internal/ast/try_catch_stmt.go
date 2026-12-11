package ast

import (
	"math"

	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type TryCatchStmt struct {
	PosImpl

	tryBlock AST

	// clauses are the catch clauses, in source order. There is at least one.
	clauses []*catchBlock

	// implicit is true for a try block the compiler synthesizes, as opposed to
	// one the user wrote: see NewImplicitTryCatchStmt.
	implicit bool
}

// CatchClause is one catch clause of a try statement, as the parser gives it to
// NewTryCatchStmt: `catch { ... }`, `catch e { ... }` or `catch e of T { ... }`.
type CatchClause struct {
	// Pos is the position of the clause: its `catch`.
	Pos token.Pos

	// Var is the variable that the error is bound to, nil if the clause has none,
	// which only a catch-all has. The blank identifier `_` is the same as none:
	// it declares nothing.
	Var *token.Token

	// Type is the expression for the error type that the clause catches, nil for
	// a catch-all.
	Type Expr

	Stmts AST
}

// NewTryCatchStmt returns a try statement with the given catch clauses, in source
// order. A catch-all clause (one with no Type) that is not the last is an error
// that the Check pass reports.
func NewTryCatchStmt(tryBlock AST, clauses []CatchClause) *TryCatchStmt {
	s := &TryCatchStmt{
		tryBlock: tryBlock,
	}
	for _, c := range clauses {
		s.clauses = append(s.clauses, newCatchBlock(c))
	}
	return s
}

// NewImplicitTryCatchStmt is NewTryCatchStmt for a try block that the compiler
// synthesizes around code of its own, which is what the rewrite of a `for` loop
// does. It has one catch-all clause and emits the same code. The difference is in
// the debug table of the function, which records the catch handler as implicit, so
// that a debugger does not mistake the block for the program's own error handling
// (see vm.VM.DebugWillCatch), and so that the unwinder offers a fault to this block
// and to no other. The handler closes the iterator and throws the error again.
func NewImplicitTryCatchStmt(
	tryBlock AST,
	catchVar *token.Token,
	catchStmts AST,
) *TryCatchStmt {
	s := NewTryCatchStmt(tryBlock, []CatchClause{{
		Var:   catchVar,
		Stmts: catchStmts,
	}})
	s.implicit = true
	return s
}

// RunPass runs the type expressions of the typed clauses first, in source order,
// then the try block, then the clauses. The expressions are children of the
// statement, so in every pass they run in the scope that encloses it, and the
// code of the statement is:
//
//	<type of clause 1> ... <type of clause n>      the typed clauses only
//	BeginTry/BeginTryOf  clause n                  one for each clause, last first,
//	...                                            so that the first clause ends
//	BeginTry/BeginTryOf  clause 1                  up on top of the try entries
//	<try block>
//	EndTry               end
//	<clause 1> Jump end
//	...
//	<clause n>
//	end:
//
// The Begin instructions pop the types in the reverse order they were pushed, and
// give each entry the number of entries that the statement has pushed before it
// (operand 2), which is how the VM tells where the statement's entries start.
func (s *TryCatchStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Check {
		s.check(ctx)
	}

	var emitter *vm.Emitter
	if pass == Emit {
		emitter = ctx.Emitter()
		emitter.MarkStmt(s.Pos())
	}

	for _, c := range s.clauses {
		if !c.IsCatchAll() {
			ctx.RunPassChild(s, c.Type(), pass)
		}
	}

	var handlers []*vm.Label
	var end *vm.Label
	if pass == Emit {
		end = emitter.NewLabel()
		handlers = make([]*vm.Label, len(s.clauses))
		for i := range handlers {
			handlers[i] = emitter.NewLabel()
		}

		for i := len(s.clauses) - 1; i >= 0; i-- {
			c := s.clauses[i]
			// The entry of a typed clause is the one that fails when its type is not
			// an error type, so it has the position of the clause.
			op, pos := vm.OpBeginTry, s.Pos()
			if !c.IsCatchAll() {
				op, pos = vm.OpBeginTryOf, c.Pos()
			}
			emitter.EmitJump(pos, op, handlers[i], uint16(len(s.clauses)-1-i))
		}
	}

	ctx.RunPassChild(s, s.tryBlock, pass)

	if pass == Emit {
		emitter.EmitJump(s.Pos(), vm.OpEndTry, end, 0)
	}

	for i, c := range s.clauses {
		if pass == Emit {
			emitter.ResolveLabel(handlers[i])
			if s.implicit {
				emitter.DeclareImplicitCatch()
			}
		}

		ctx.RunPassChild(s, c, pass)

		// Every clause but the last jumps over the ones that follow it.
		if pass == Emit && i < len(s.clauses)-1 {
			emitter.EmitJump(c.Pos(), vm.OpJump, end, 0)
		}
	}

	if pass == Emit {
		emitter.ResolveLabel(end)
	}
}

// check reports what makes the clauses invalid: a catch-all that is not last
// would make the clauses after it unreachable.
func (s *TryCatchStmt) check(ctx *Context) {
	// The number of entries that the statement has pushed before the one of a
	// clause is operand 2 of the instruction, which has 16 bits.
	if len(s.clauses) > math.MaxUint16 {
		ctx.Failf(s.Pos(), "too many catch clauses")
	}

	for i := 0; i < len(s.clauses)-1; i++ {
		if s.clauses[i].IsCatchAll() {
			ctx.Failf(
				s.clauses[i].Pos(),
				"a catch-all clause must be the last clause of its try")
		}
	}
}

type catchBlock struct {
	PosImpl

	catchVar *token.Token
	typ      Expr // nil for a catch-all clause
	stmts    AST

	scope    scope.Scope
	catchSym symbol.Symbol
}

var _ Scope = (*catchBlock)(nil)

func newCatchBlock(c CatchClause) *catchBlock {
	b := &catchBlock{
		catchVar: c.Var,
		typ:      c.Type,
		stmts:    c.Stmts,
	}
	b.SetPos(c.Pos)
	return b
}

func (b *catchBlock) Scope() scope.Scope {
	return b.scope
}

// IsCatchAll reports whether the clause catches every error, which is the case
// of a clause that has no type.
func (b *catchBlock) IsCatchAll() bool {
	return b.typ == nil
}

// Type returns the expression for the error type that the clause catches, nil for
// a catch-all.
func (b *catchBlock) Type() Expr {
	return b.typ
}

func (b *catchBlock) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		b.scope = scope.NewScope(scope.Block)

		// The blank identifier declares nothing, as in `var _`: the error is popped.
		if b.catchVar != nil && b.catchVar.Str != "_" {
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
