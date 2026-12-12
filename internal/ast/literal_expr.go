package ast

import (
	"fmt"
	"math"
	"math/big"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type LiteralExpr struct {
	PosImpl

	// Val is the value of the literal. It holds one of: nil, bool, *big.Int,
	// float64 or string. Every integer is a *big.Int, never an int or an int64,
	// because a literal may be out of the range of an Int until it is folded
	// and checked. It is a pointer because a big.Int must not be copied by
	// value (the copy would share its storage). A *big.Int in Val is never
	// modified: code that folds a literal makes a new one.
	Val any
}

func (e *LiteralExpr) isExpr() {}

func (e *LiteralExpr) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		// This is the only place that checks the range of an integer literal:
		// the parser never does, because a minus above the literal may still
		// bring it into range.
		v, ok := e.Val.(*big.Int)
		if ok && !v.IsInt64() {
			ctx.Failf(e.Pos(), "integer literal %s is out of range", v.String())
		}

	case Emit:
		emitter := ctx.Emitter()

		switch v := e.Val.(type) {
		case nil:
			emitter.Emit(e.Pos(), vm.OpNil, 0, 0)

		case *big.Int:
			i := v.Int64()
			if 0 <= i && i <= math.MaxUint16 {
				emitter.Emit(e.Pos(), vm.OpNewInt, uint32(i), 0)
			} else {
				literal := emitter.AddLiteral(vm.NewInt(i))
				emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(literal), 0)
			}

		case float64:
			literal := emitter.AddLiteral(vm.NewFloat(v))
			emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(literal), 0)

		case string:
			str := emitter.AddLiteral(vm.NewString(v))
			emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(str), 0)

		case bool:
			var b uint16 = 0
			if v {
				b = 1
			}
			emitter.Emit(e.Pos(), vm.OpNewBool, uint32(b), 0)

		default:
			panic(fmt.Sprintf("unexpected literal type %T", v))
		}
	}
}
