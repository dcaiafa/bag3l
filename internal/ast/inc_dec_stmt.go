package ast

import "github.com/dcaiafa/bag3l/internal/token"

type IncDecOp int

const (
	IncDecOpUndefined IncDecOp = iota
	IncDecOpInc
	IncDecOpDec
)

type IncDecStmt struct {
	PosImpl
	LValue LValue
	Op     IncDecOp

	rewritten AST
}

func (s *IncDecStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		// a++   =>  a += 1
		var binOp Operator
		switch s.Op {
		case IncDecOpInc:
			binOp = BinOpPlus
		case IncDecOpDec:
			binOp = BinOpMinus
		default:
			panic("unreachable")
		}

		s.rewritten = WithPos(s, &AssignOpStmt{
			Op:     binOp,
			LValue: s.LValue,
			RValue: &LiteralExpr{
				Val: token.Token{
					Type: token.Int,
					Int:  1,
				},
			},
		})
	}

	ctx.RunPassChild(s, s.rewritten, pass)
}
