package vm

import (
	"strconv"
)

var (
	True  = Bool{true}
	False = Bool{false}
)

type Bool struct {
	v bool
}

func NewBool(v bool) Bool {
	if v {
		return True
	} else {
		return False
	}
}

func (b Bool) Bool() bool     { return b.v }
func (b Bool) String() string { return strconv.FormatBool(b.v) }
func (b Bool) Type() *Type    { return BoolType }

// evalBools evaluates a binary operator of two Bools.
func evalBools(op Op, l, r Bool) (Value, error) {
	switch op {
	case OpEq:
		return NewBool(l.Bool() == r.Bool()), nil
	case OpNE:
		return NewBool(l.Bool() != r.Bool()), nil
	default:
		return nil, ErrOperationNotSupported
	}
}
