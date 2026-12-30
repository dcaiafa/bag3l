package vm

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

type String struct {
	v string
}

var (
	_ Readable  = String{}
	_ Indexable = String{}
)

func NewString(v string) String { return String{v} }

func (s String) String() string { return s.v }
func (s String) Type() *Type    { return StrType }
func (s String) Len() int       { return len(s.v) }

func (s String) Index(key Value) (Value, bool, error) {
	switch key := key.(type) {
	case Int:
		idx := int(key.Int64())
		if idx < 0 {
			idx = len(s.v) + idx
		}
		if idx < 0 || idx >= len(s.v) {
			return nil, false, nil
		}
		return NewInt(int64(s.v[idx])), true, nil

	default:
		return nil, false, fmt.Errorf(
			"cannot index Str using key of type %v",
			TypeName(key))
	}
}

func (s String) SetIndex(key, value Value) error {
	return fmt.Errorf("cannot modify Str")
}

// Slice returns the bytes of s from the index b up to the index e, which a nil e
// puts at the end of s and a negative one counts back from it.
func (s String) Slice(b, e Value) (Value, error) {
	if e == nil {
		e = NewInt(int64(len(s.v)))
	}

	bi, ok := b.(Int)
	ei, ok2 := e.(Int)
	if !ok || !ok2 {
		return nil, fmt.Errorf(
			"slice indices must be Int; instead they are %q and %q",
			TypeName(b), TypeName(e))
	}

	begin := int(bi.Int64())
	end := int(ei.Int64())

	if begin < 0 {
		return nil, fmt.Errorf(
			"invalid slice begin index %v; begin index must be >= 0",
			begin)
	}

	if end < 0 {
		end = len(s.v) + end
	}
	if end > len(s.v) {
		end = len(s.v)
	}
	if end < begin {
		begin = 0
		end = 0
	}

	return NewString(s.v[begin:end]), nil
}

func (s String) EvalOp(op Op, operand Value) (Value, error) {
	operandStr, ok := operand.(String)
	if !ok {
		if op == OpEq {
			return NewBool(false), nil
		}
		return nil, ErrOperationNotSupported
	}

	return evalStrs(op, s, operandStr)
}

// evalStrs evaluates a binary operator of two Strs.
func evalStrs(op Op, l, r String) (Value, error) {
	switch op {
	case OpAdd:
		return NewString(l.String() + r.String()), nil
	case OpLT:
		return NewBool(l.String() < r.String()), nil
	case OpLE:
		return NewBool(l.String() <= r.String()), nil
	case OpGT:
		return NewBool(l.String() > r.String()), nil
	case OpGE:
		return NewBool(l.String() >= r.String()), nil
	case OpEq:
		return NewBool(l.String() == r.String()), nil
	case OpNE:
		return NewBool(l.String() != r.String()), nil
	default:
		return nil, ErrOperationNotSupported
	}
}

func (s String) ToInt() (Int, error) {
	res, err := strconv.ParseInt(s.v, 0, 64)
	if err != nil {
		return NewInt(0), err
	}
	return NewInt(res), nil
}

func (s String) MakeReader() Reader {
	return &stringReader{
		Reader: strings.NewReader(s.v),
	}
}

type stringReader struct {
	io.Reader
}

func (r *stringReader) String() string { return "<reader>" }
func (r *stringReader) Type() *Type    { return ReaderType }
