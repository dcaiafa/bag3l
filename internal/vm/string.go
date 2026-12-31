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
