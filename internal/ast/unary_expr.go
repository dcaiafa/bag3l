package ast

import (
	"math/big"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type UnaryOp int

const (
	UnaryOpUndefined UnaryOp = iota
	UnaryOpNot
	UnaryOpPlus
	UnaryOpMinus

	// UnaryOpNop is the operator of a UnaryExpr that fold has already applied
	// to a literal. It emits nothing, and it keeps the node in the tree so
	// that literalOf can see through it and fold the operator above it.
	UnaryOpNop
)

type UnaryExpr struct {
	PosImpl
	Term Expr
	Op   UnaryOp

	// Bare is true for an operator that the source writes before its operand with
	// no parentheses around the two, so that it can be read as applying to more
	// than it does.
	Bare bool
}

func (e *UnaryExpr) isExpr() {}

func (e *UnaryExpr) RunPass(ctx *Context, pass Pass) {
	ctx.RunPassChild(e, e.Term, pass)

	switch pass {
	case Rewrite:
		e.fold(ctx)
	case Emit:
		switch e.Op {
		case UnaryOpNot:
			ctx.Emitter().Emit(e.Pos(), vm.OpNot, 0, 0)
		case UnaryOpPlus, UnaryOpNop:
			// nop
		case UnaryOpMinus:
			ctx.Emitter().Emit(e.Pos(), vm.OpUnaryMinus, 0, 0)
		default:
			panic("not reached")
		}
	}
}

// fold applies a plus or a minus to a literal at compile time, so that the
// range check of LiteralExpr sees the final value: the minimum Int can only be
// written as the negation of a literal that is out of range by itself. It runs
// in Rewrite and not in Check because Check runs the child first, and it would
// reject the literal before the minus above it could fold. Folding is
// idempotent: a node that is already a UnaryOpNop does nothing.
func (e *UnaryExpr) fold(ctx *Context) {
	if e.Op != UnaryOpMinus && e.Op != UnaryOpPlus {
		return
	}
	lit := literalOf(e.Term)
	if lit == nil {
		return
	}

	if e.Op == UnaryOpPlus {
		// Plus does nothing to any value at run time, so it is valid on every
		// kind of literal.
		e.Term = lit
		e.Op = UnaryOpNop
		return
	}

	var neg any
	switch v := lit.Val.(type) {
	case *big.Int:
		// The literal may be shared, so it is never negated in place.
		neg = new(big.Int).Neg(v)
	case float64:
		neg = -v
	case string:
		ctx.Failf(e.Pos(), "cannot negate a Str")
		return
	case bool:
		ctx.Failf(e.Pos(), "cannot negate a Bool")
		return
	case nil:
		ctx.Failf(e.Pos(), "cannot negate nil")
		return
	default:
		panic("not reached")
	}

	// The new literal takes the position of the operator, so that an error
	// about the folded value points at the minus.
	e.Term = WithPos(e, &LiteralExpr{Val: neg})
	e.Op = UnaryOpNop
}

// literalOf returns the literal that e is, looking through the UnaryExpr nodes
// that fold has already reduced to a UnaryOpNop, or nil if e is not a literal.
// Seeing through them is what lets -(-5) fold to 5: the inner node is left in
// the tree as a Nop around the literal -5.
func literalOf(e Expr) *LiteralExpr {
	for {
		switch x := e.(type) {
		case *LiteralExpr:
			return x
		case *UnaryExpr:
			if x.Op != UnaryOpNop {
				return nil
			}
			e = x.Term
		default:
			return nil
		}
	}
}
