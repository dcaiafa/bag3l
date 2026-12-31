package vm

import (
	"strconv"
)

type Int struct {
	v int64
}

func NewInt(v int64) Int { return Int{v} }

func (i Int) Int64() int64   { return i.v }
func (i Int) String() string { return strconv.FormatInt(i.v, 10) }
func (i Int) Type() *Type    { return IntType }

// evalInts evaluates a binary operator of two Ints.
func evalInts(op Op, l, r Int) (Value, error) {
	switch op {
	case OpAdd:
		return NewInt(l.Int64() + r.Int64()), nil
	case OpSub:
		return NewInt(l.Int64() - r.Int64()), nil
	case OpMult:
		return NewInt(l.Int64() * r.Int64()), nil
	case OpDiv:
		if r.Int64() == 0 {
			return nil, ErrDivideByZero
		}
		return NewInt(l.Int64() / r.Int64()), nil
	case OpMod:
		if r.Int64() == 0 {
			return nil, ErrDivideByZero
		}
		return NewInt(l.Int64() % r.Int64()), nil
	case OpLT:
		return NewBool(l.Int64() < r.Int64()), nil
	case OpLE:
		return NewBool(l.Int64() <= r.Int64()), nil
	case OpGT:
		return NewBool(l.Int64() > r.Int64()), nil
	case OpGE:
		return NewBool(l.Int64() >= r.Int64()), nil
	case OpEq:
		return NewBool(l.Int64() == r.Int64()), nil
	case OpNE:
		return NewBool(l.Int64() != r.Int64()), nil
	default:
		return nil, ErrOperationNotSupported
	}
}
