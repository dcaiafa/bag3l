package ast

import (
	"fmt"
	"math"

	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// minIntMagnitude is the text of the magnitude of the minimum Int, which is one
// more than the maximum Int.
const minIntMagnitude = "9223372036854775808"

// LiteralExpr is a literal value.
//
// A number in the source has no sign: a minus before it is an operator. So the
// literal 9223372036854775808, the magnitude of the minimum Int, is represented
// by the minimum Int itself, which no other literal can be, and it is valid only
// once Negate has made it negative.
type LiteralExpr struct {
	PosImpl
	Val token.Token

	// negated is set once Negate has changed the sign of the literal. Until then,
	// a value of the minimum Int stands for its magnitude, which is out of range.
	negated bool
}

func (e *LiteralExpr) isExpr() {}

// Negate changes the sign of a number literal, which folds a minus into the
// literal. It fails if the literal is not a number, or if the result is not an
// Int.
func (e *LiteralExpr) Negate() error {
	switch e.Val.Type {
	case token.Int:
		if e.Val.Int == math.MinInt64 {
			if e.negated {
				// The minimum Int negated is its magnitude again.
				return fmt.Errorf("integer literal %v is out of range", minIntMagnitude)
			}
		} else {
			e.Val.Int = -e.Val.Int
		}
	case token.Float:
		e.Val.Float = -e.Val.Float
	default:
		return fmt.Errorf("literal is not a number")
	}
	e.negated = true
	return nil
}

func (e *LiteralExpr) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		if e.Val.Type == token.Int && e.Val.Int == math.MinInt64 && !e.negated {
			ctx.Failf(e.Pos(), "integer literal %v is out of range", minIntMagnitude)
		}

	case Emit:
		emitter := ctx.Emitter()

		switch e.Val.Type {
		case token.Nil:
			emitter.Emit(e.Pos(), vm.OpNil, 0, 0)

		case token.Int:
			if 0 <= e.Val.Int && e.Val.Int <= math.MaxUint16 {
				emitter.Emit(e.Pos(), vm.OpNewInt, uint32(e.Val.Int), 0)
			} else {
				literal := emitter.AddLiteral(vm.NewInt(e.Val.Int))
				emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(literal), 0)
			}

		case token.Float:
			literal := emitter.AddLiteral(vm.NewFloat(e.Val.Float))
			emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(literal), 0)

		case token.String:
			str := emitter.AddLiteral(vm.NewString(e.Val.Str))
			emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(str), 0)

		case token.Bool:
			var v uint16 = 0
			if e.Val.Bool {
				v = 1
			}
			emitter.Emit(e.Pos(), vm.OpNewBool, uint32(v), 0)

		default:
			panic("not implemented")
		}
	}
}
