package vm

import (
	"fmt"
	"strconv"
)

type Float struct {
	v float64
}

func NewFloat(v float64) Float { return Float{v} }

func (f Float) Float64() float64 { return f.v }
func (f Float) String() string   { return strconv.FormatFloat(f.v, 'g', -1, 64) }
func (f Float) Type() *Type      { return FloatType }
func (f Float) Traits() Traits   { return TraitEq }

func (f Float) EvalOp(op Op, operand Value) (Value, error) {
	if op == OpUMinus {
		return NewFloat(-f.v), nil
	}

	operandFloat, ok := operand.(Float)
	if !ok {
		if operandInt, ok := operand.(Int); ok {
			operandFloat = NewFloat(float64(operandInt.Int64()))
		} else if op == OpEq {
			return NewBool(false), nil
		} else {
			return nil, ErrOperationNotSupported
		}
	}

	switch op {
	case OpAdd:
		return NewFloat(f.v + operandFloat.Float64()), nil
	case OpSub:
		return NewFloat(f.v - operandFloat.Float64()), nil
	case OpMult:
		return NewFloat(f.v * operandFloat.Float64()), nil
	case OpDiv:
		if operandFloat.Float64() == 0 {
			return nil, ErrDivideByZero
		}
		return NewFloat(f.v / operandFloat.Float64()), nil
	case OpLT:
		return NewBool(f.v < operandFloat.Float64()), nil
	case OpLE:
		return NewBool(f.v <= operandFloat.Float64()), nil
	case OpGT:
		return NewBool(f.v > operandFloat.Float64()), nil
	case OpGE:
		return NewBool(f.v >= operandFloat.Float64()), nil
	case OpEq:
		return NewBool(f.v == operandFloat.Float64()), nil
	default:
		return nil, ErrOperationNotSupported
	}
}

// ToInt returns f without its fraction. It fails when an Int cannot hold the
// result: Go leaves that conversion to the machine, so its value would differ from
// one to another.
func (f Float) ToInt() (Int, error) {
	// The bounds are powers of two, which a float64 holds exactly. The maximum Int
	// is not one: as a float64 it rounds up to 1<<63, which is out of range. A NaN
	// fails both comparisons.
	if !(f.v >= -(1<<63) && f.v < 1<<63) {
		return NewInt(0), fmt.Errorf("the Float %v is not in the range of an Int", f)
	}
	return NewInt(int64(f.v)), nil
}
