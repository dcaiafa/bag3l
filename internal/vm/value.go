package vm

import (
	"errors"
	"fmt"
	"io"
)

var ErrOperationNotSupported = errors.New("operation not supported")

type Traits uint32

const (
	TraitNone Traits = 0
	TraitEq   Traits = 1 << iota
)

type Value interface {
	String() string
	Type() *Type
	Traits() Traits
}

type Operable interface {
	Value
	EvalOp(op Op, right Value) (Value, error)
}

// FallbackEvaluator is an Operable that can also evaluate an operation as its right
// operand. FallbackEvalOp evaluates `left op v`, where v is the receiver. EvalOp calls
// it when the left operand does not support the operation.
type FallbackEvaluator interface {
	Operable
	FallbackEvalOp(op Op, left Value) (Value, error)
}

type Closer interface {
	Value
	io.Closer
}

// TypeName returns the text of the type of v.
func TypeName(v Value) string {
	return TypeOf(v).String()
}

type Callable interface {
	Value
	Call(m *VM, args []Value, nRet int) ([]Value, error)
}

type Indexable interface {
	Value
	Index(key Value) (Value, bool, error)
	SetIndex(key, value Value) error
}

type ValueRef struct {
	Ref *Value
}

func NewValueRef(ref *Value) ValueRef {
	return ValueRef{Ref: ref}
}

func (r ValueRef) String() string { return "&" + (*r.Ref).String() }
func (r ValueRef) Type() *Type    { return refType }
func (r ValueRef) Traits() Traits { return TraitNone }

func ToString(v Value) string {
	if v == nil {
		return "<nil>"
	}
	return v.String()
}

func CoerceToBool(v Value) bool {
	switch v := v.(type) {
	case Bool:
		return v.Bool()
	default:
		return v != nil
	}
}

func EvalOp(op Op, operand1, operand2 Value) (Value, error) {
	// These come before anything else so that no Operable ever sees them. They
	// are the last operators, so that all the others pay for one comparison only.
	if op >= OpMatch {
		switch op {
		case OpMatch:
			return evalMatch(operand1, operand2)
		case OpIs:
			return evalIs(operand1, operand2)
		default:
			return nil, unsupportedOperands(operand1, operand2)
		}
	}

	if operand1 != nil &&
		(operand2 != nil || op == OpUMinus) &&
		(operand1.Traits()&TraitEq != 0) {
		opWasNE := false
		if op == OpNE {
			opWasNE = true
			op = OpEq
		}
		res, err := operand1.(Operable).EvalOp(op, operand2)
		if err != nil {
			if errors.Is(err, ErrOperationNotSupported) {
				if fallback, ok := operand2.(FallbackEvaluator); ok {
					res, err = fallback.FallbackEvalOp(op, operand1)
				}
			}
			if err != nil {
				return nil, err
			}
		}
		if opWasNE {
			resb, ok := res.(Bool)
			if !ok {
				return nil, fmt.Errorf(
					"evaluation of Eq resulted in %q instead of Bool",
					TypeName(res))
			}
			res = NewBool(!resb.Bool())
		}
		return res, nil
	}

	switch op {
	case OpEq:
		return NewBool(operand1 == operand2), nil
	case OpNE:
		return NewBool(operand1 != operand2), nil
	default:
		return nil, unsupportedOperands(operand1, operand2)
	}
}

// unsupportedOperands is the error of an operator that its operands do not have.
func unsupportedOperands(operand1, operand2 Value) error {
	return fmt.Errorf(
		"operation not supported between %v and %v",
		TypeName(operand1), TypeName(operand2))
}

// evalIs evaluates OpIs.
func evalIs(value, typ Value) (Value, error) {
	t, ok := typ.(*Type)
	if !ok {
		return nil, fmt.Errorf(`the right side of "is" must be a type, not %v`, TypeName(typ))
	}
	return NewBool(t.Is(value)), nil
}

// evalMatch evaluates OpMatch. The rules of types and of regexes only add to ==,
// so a type still matches itself, besides the values that are of it. A Regex is
// never equal to a String, so without its rule such a pattern could not match a
// string.
func evalMatch(value, pattern Value) (Value, error) {
	t, isType := pattern.(*Type)
	if isType {
		return NewBool(value == pattern || t.Is(value)), nil
	}

	regex, isRegex := pattern.(*Regex)
	str, isString := value.(String)
	if isRegex && isString {
		return NewBool(regex.MatchString(str.String())), nil
	}
	return EvalOp(OpEq, value, pattern)
}
