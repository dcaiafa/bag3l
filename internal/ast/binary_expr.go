package ast

import "github.com/dcaiafa/bag3l/internal/vm"

type Operator int

const (
	BinOpPlus Operator = iota
	BinOpMinus
	BinOpMult
	BinOpDiv
	BinOpLT
	BinOpLE
	BinOpGT
	BinOpGE
	BinOpEq
	BinOpNE
	BinOpIs
)

type BinaryExpr struct {
	PosImpl
	Left  Expr
	Op    Operator
	Right Expr
}

func (e *BinaryExpr) isExpr() {}

func (e *BinaryExpr) RunPass(ctx *Context, pass Pass) {
	ctx.RunPassChild(e, e.Left, pass)
	ctx.RunPassChild(e, e.Right, pass)

	switch pass {
	case Check:
		// The names are only resolved once the operands have been checked.
		if e.Op == BinOpEq || e.Op == BinOpNE {
			checkTypeString(ctx, e.Left, e.Right)
			checkTypeString(ctx, e.Right, e.Left)
		}

	case Emit:
		ctx.Emitter().Emit(e.Pos(), vm.OpEvalBinOp, uint32(binOpAstToRuntime(e.Op)), 0)
	}
}

func binOpAstToRuntime(op Operator) vm.Op {
	switch op {
	case BinOpPlus:
		return vm.OpAdd
	case BinOpMinus:
		return vm.OpSub
	case BinOpMult:
		return vm.OpMult
	case BinOpDiv:
		return vm.OpDiv
	case BinOpLT:
		return vm.OpLT
	case BinOpLE:
		return vm.OpLE
	case BinOpGT:
		return vm.OpGT
	case BinOpGE:
		return vm.OpGE
	case BinOpEq:
		return vm.OpEq
	case BinOpNE:
		return vm.OpNE
	case BinOpIs:
		return vm.OpIs
	default:
		panic("invalid operator")
	}
}
