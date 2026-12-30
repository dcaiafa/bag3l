package vm

import (
	"errors"
	"fmt"
	"io"
)

var ErrOperationNotSupported = errors.New("operation not supported")

type Value interface {
	String() string
	Type() *Type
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

// ToString returns the String of v, "<nil>" for nil. It runs no code of the
// program.
func ToString(v Value) string {
	if v == nil {
		return "<nil>"
	}
	return v.String()
}

// ToText returns the text of v that a program writes: what the Str of its type
// gives, or String() for a type that has none. The text of nil is "<nil>".
func (m *VM) ToText(v Value) (string, error) {
	if v == nil {
		return "<nil>", nil
	}
	str := v.Type().traits.Str
	if str == nil {
		return v.String(), nil
	}
	return str(m, v)
}

func CoerceToBool(v Value) bool {
	switch v := v.(type) {
	case Bool:
		return v.Bool()
	default:
		return v != nil
	}
}

// EvalOp applies the operator op to its operands, as they are written; the right
// one of a unary minus is nil. The types of the operands say what op does. An
// operator that neither of them takes is a fault that wraps
// ErrOperationNotSupported, except for == and !=, which then compare identity.
func (m *VM) EvalOp(op Op, left, right Value) (Value, error) {
	// These come before anything else so that no type ever sees them. They are
	// the last operators, so that all the others pay for one comparison only.
	if op >= OpMatch {
		switch op {
		case OpMatch:
			return m.evalMatch(left, right)
		case OpIs:
			return evalIs(left, right)
		default:
			return nil, unsupportedOperands(left, right)
		}
	}

	// Two operands of one of these types are evaluated here, only for speed: the
	// result is the one that their type gives.
	switch l := left.(type) {
	case Int:
		r, ok := right.(Int)
		if ok {
			res, err := evalInts(op, l, r)
			if err != ErrOperationNotSupported {
				return res, err
			}
		}
	case Float:
		r, ok := right.(Float)
		if ok {
			res, err := evalFloats(op, l, r)
			if err != ErrOperationNotSupported {
				return res, err
			}
		}
	case String:
		r, ok := right.(String)
		if ok {
			res, err := evalStrs(op, l, r)
			if err != ErrOperationNotSupported {
				return res, err
			}
		}
	case Bool:
		r, ok := right.(Bool)
		if ok {
			res, err := evalBools(op, l, r)
			if err != ErrOperationNotSupported {
				return res, err
			}
		}
	}

	return m.evalOpByType(op, left, right)
}

// evalOpByType evaluates an arithmetic operator or a comparison with the Op of
// the types of the operands.
func (m *VM) evalOpByType(op Op, left, right Value) (Value, error) {
	if op == OpUMinus {
		eval := TypeOf(left).traits.Op
		if eval != nil {
			res, err := eval(m, op, left, nil)
			// Not errors.Is, here and in evalBinOpByType: an error that only wraps
			// the sentinel is the failure of an operator that was evaluated, such as
			// that of an operator in the body of another one.
			if err != ErrOperationNotSupported {
				return res, err
			}
		}
		return nil, fmt.Errorf("%w for %v", ErrOperationNotSupported, TypeName(left))
	}

	// != has no function of its own: it is the negation of ==.
	negate := op == OpNE
	if negate {
		op = OpEq
	}

	res, err := m.evalBinOpByType(op, left, right)
	if err != nil {
		return nil, err
	}

	if negate {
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

// evalBinOpByType asks the type of the left operand, and then that of the right
// one, to evaluate op, which is not OpNE. No type is asked when an operand is
// nil.
func (m *VM) evalBinOpByType(op Op, left, right Value) (Value, error) {
	if left != nil && right != nil {
		leftType := left.Type()
		eval := leftType.traits.Op
		if eval != nil {
			res, err := eval(m, op, left, right)
			if err != ErrOperationNotSupported {
				return res, err
			}
		}

		rightType := right.Type()
		eval = rightType.traits.Op
		if rightType != leftType && eval != nil {
			res, err := eval(m, op, left, right)
			if err != ErrOperationNotSupported {
				return res, err
			}
		}
	}

	if op == OpEq {
		return NewBool(left == right), nil
	}
	return nil, unsupportedOperands(left, right)
}

// unsupportedOperands is the error of an operator that its operands do not have.
func unsupportedOperands(left, right Value) error {
	return fmt.Errorf(
		"%w between %v and %v",
		ErrOperationNotSupported, TypeName(left), TypeName(right))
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
func (m *VM) evalMatch(value, pattern Value) (Value, error) {
	t, isType := pattern.(*Type)
	if isType {
		return NewBool(value == pattern || t.Is(value)), nil
	}

	regex, isRegex := pattern.(*Regex)
	str, isString := value.(String)
	if isRegex && isString {
		return NewBool(regex.MatchString(str.String())), nil
	}
	return m.EvalOp(OpEq, value, pattern)
}

// Index returns v[key]. It fails for a value that cannot be indexed, and for a
// key that v does not have. With optional, as for v[key]?, a nil v and a missing
// key give nil instead.
func (m *VM) Index(v, key Value, optional bool) (Value, error) {
	var res Value
	var found bool
	var err error

	// Lists and maps are indexed directly, only for speed: the result is the one
	// that their type gives.
	switch c := v.(type) {
	case *List:
		res, found, err = c.Index(key)

	case *Map:
		res, found, err = c.Index(key)

	case nil:
		if optional {
			return nil, nil
		}
		return nil, fmt.Errorf("cannot index nil value")

	default:
		traits := &v.Type().traits
		if traits.Index == nil {
			return nil, fmt.Errorf("type %v is not indexable", TypeName(v))
		}
		if optional && traits.Has != nil {
			has, err := traits.Has(m, v, key)
			if err != nil || !has {
				return nil, err
			}
		}
		res, found, err = traits.Index(m, v, key)
	}

	if err != nil {
		return nil, err
	}
	if !found && !optional {
		return nil, fmt.Errorf("cannot index value with key %q", key)
	}
	return res, nil
}

// SetIndex does v[key] = value. It fails for a value that cannot be indexed, and
// for one that can only be read.
func (m *VM) SetIndex(v, key, value Value) error {
	switch c := v.(type) {
	case *List:
		return c.SetIndex(key, value)

	case *Map:
		return c.SetIndex(key, value)

	case nil:
		return fmt.Errorf("cannot assign: value is nil")
	}

	traits := &v.Type().traits
	switch {
	case traits.SetIndex != nil:
		return traits.SetIndex(m, v, key, value)
	case traits.Index != nil:
		return fmt.Errorf("%v is read-only", TypeName(v))
	default:
		return fmt.Errorf("type %v is not indexable", TypeName(v))
	}
}

// Slice returns v[begin:end]. A nil end is the end of v.
func (m *VM) Slice(v, begin, end Value) (Value, error) {
	list, ok := v.(*List)
	if ok {
		return list.Slice(begin, end)
	}

	slice := TypeOf(v).traits.Slice
	if slice == nil {
		return nil, fmt.Errorf("cannot slice %q", TypeName(v))
	}
	return slice(m, v, begin, end)
}

// CloseValue closes v. It fails for a value that cannot be closed, nil included.
func (m *VM) CloseValue(v Value) error {
	closeValue := TypeOf(v).traits.Close
	if closeValue == nil {
		return fmt.Errorf("%v is not closeable", TypeName(v))
	}
	return closeValue(m, v)
}
