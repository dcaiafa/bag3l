package vm

import (
	"errors"
	"fmt"
	"slices"
)

// Object is a value of a type that a program created.
type Object struct {
	typ     *Type
	payload Value
}

var _ Value = (*Object)(nil)

func newObject(typ *Type, payload Value) *Object {
	return &Object{typ: typ, payload: payload}
}

func (o *Object) Type() *Type { return o.typ }

// String returns the name of the type in angle brackets. It runs no code of the
// program, so it is not what the str of the type gives.
func (o *Object) String() string { return "<" + o.typ.String() + ">" }

// Payload returns the value that o holds.
func (o *Object) Payload() Value { return o.payload }

// programType is a type that a program created, with the functions that the
// program gave it, nil for each one that the type does not have.
type programType struct {
	typ *Type

	newFn      Value
	strFn      Value
	callFn     Value
	indexFn    Value
	setIndexFn Value
	sliceFn    Value
	lenFn      Value
	hasFn      Value
	iterateFn  Value
	readerFn   Value
	closeFn    Value
	eqFn       Value
	cmpFn      Value
	addFn      Value
	subFn      Value
	mulFn      Value
	divFn      Value
	modFn      Value
	negFn      Value
}

// NewProgramType returns a new type with the text name, whose operations are
// done by functions of a program: traits maps the name of each operation to the
// function that does it, and a nil traits is a type with no operations. The map
// is read once, so changing it later changes nothing.
//
// A call of the type returns an *Object.
//
// It fails for an empty name, and for traits with a key that is not the name of
// an operation or with a value that is not callable.
func NewProgramType(name string, traits *Map) (*Type, error) {
	if name == "" {
		return nil, errors.New("Type: the name cannot be empty")
	}

	p := &programType{typ: NewType(name)}
	if traits != nil {
		err := p.read(traits)
		if err != nil {
			return nil, err
		}
	}

	p.typ.SetTraits(p.traits())
	p.typ.SetConstructor(p.construct)
	return p.typ, nil
}

// functions returns where to keep the function of each name that a program can
// give one for.
func (p *programType) functions() map[string]*Value {
	return map[string]*Value{
		"new":       &p.newFn,
		"str":       &p.strFn,
		"call":      &p.callFn,
		"index":     &p.indexFn,
		"set_index": &p.setIndexFn,
		"slice":     &p.sliceFn,
		"len":       &p.lenFn,
		"has":       &p.hasFn,
		"iterate":   &p.iterateFn,
		"reader":    &p.readerFn,
		"close":     &p.closeFn,
		"eq":        &p.eqFn,
		"cmp":       &p.cmpFn,
		"add":       &p.addFn,
		"sub":       &p.subFn,
		"mul":       &p.mulFn,
		"div":       &p.divFn,
		"mod":       &p.modFn,
		"neg":       &p.negFn,
	}
}

// read takes the functions of traits, and fails at the first entry, in the order
// of the map, that is not the name of an operation with a callable.
func (p *programType) read(traits *Map) error {
	functions := p.functions()

	var err error
	traits.ForEach(func(key, fn Value) bool {
		name, ok := key.(String)
		if !ok {
			err = fmt.Errorf(
				"Type: the name of a trait must be a Str, not %v", TypeName(key))
			return false
		}

		dst := functions[name.String()]
		if dst == nil {
			err = fmt.Errorf("Type: there is no trait %q", name.String())
			return false
		}

		if !IsCallable(fn) {
			err = fmt.Errorf(
				"Type: the trait %q must be a Callable, not %v",
				name.String(), TypeName(fn))
			return false
		}

		*dst = fn
		return true
	})
	return err
}

// traits returns the table of the type, which has the operations that there is a
// function for and no other.
func (p *programType) traits() Traits {
	var tr Traits

	if p.strFn != nil {
		tr.Str = p.str
	}
	if p.callFn != nil {
		tr.Call = p.call
	}
	if p.indexFn != nil {
		tr.Index = p.index
	}
	if p.setIndexFn != nil {
		tr.SetIndex = p.setIndex
	}
	if p.sliceFn != nil {
		tr.Slice = p.slice
	}
	if p.lenFn != nil {
		tr.Len = p.length
	}
	if p.hasFn != nil {
		tr.Has = p.has
	}
	if p.iterateFn != nil {
		tr.Iterate = p.iterate
	}
	if p.readerFn != nil {
		tr.Reader = p.reader
	}
	if p.closeFn != nil {
		tr.Close = p.close
	}

	operators := []Value{
		p.eqFn, p.cmpFn, p.addFn, p.subFn, p.mulFn, p.divFn, p.modFn, p.negFn,
	}
	if slices.ContainsFunc(operators, func(fn Value) bool { return fn != nil }) {
		tr.Op = p.evalOp
	}

	return tr
}

// construct is the call of the type. The payload of the new value is what the
// function new returns for the arguments, or the only argument when the type has
// no new.
func (p *programType) construct(m *VM, args []Value, _ int) ([]Value, error) {
	if p.newFn != nil {
		payload, err := callForValue(m, p.newFn, args...)
		if err != nil {
			return nil, err
		}
		return []Value{newObject(p.typ, payload)}, nil
	}

	if len(args) != 1 {
		return nil, fmt.Errorf(
			"%v takes one argument, its payload, and got %d", p.typ, len(args))
	}
	return []Value{newObject(p.typ, args[0])}, nil
}

func (p *programType) str(m *VM, v Value) (string, error) {
	res, err := callForValue(m, p.strFn, v)
	if err != nil {
		return "", err
	}
	s, ok := res.(String)
	if !ok {
		return "", p.wrongResult("str", "a Str", res)
	}
	return s.String(), nil
}

func (p *programType) call(m *VM, v Value, args []Value, nRet int) ([]Value, error) {
	// args is a part of the operand stack, so the arguments of the function are
	// put together in a slice of their own.
	return m.Call(p.callFn, append([]Value{v}, args...), nRet)
}

// index says that the key was found: a function that has no value for a key
// fails instead.
func (p *programType) index(m *VM, v, key Value) (Value, bool, error) {
	res, err := callForValue(m, p.indexFn, v, key)
	if err != nil {
		return nil, false, err
	}
	return res, true, nil
}

func (p *programType) setIndex(m *VM, v, key, value Value) error {
	_, err := m.Call(p.setIndexFn, []Value{v, key, value}, 0)
	return err
}

func (p *programType) slice(m *VM, v, begin, end Value) (Value, error) {
	return callForValue(m, p.sliceFn, v, begin, end)
}

func (p *programType) length(m *VM, v Value) (int, error) {
	res, err := callForValue(m, p.lenFn, v)
	if err != nil {
		return 0, err
	}
	n, ok := res.(Int)
	if !ok {
		return 0, p.wrongResult("len", "an Int", res)
	}
	if n.Int64() < 0 {
		return 0, fmt.Errorf(
			`%v: "len" must not be negative, and it is %d`, p.typ, n.Int64())
	}
	return int(n.Int64()), nil
}

func (p *programType) has(m *VM, v, key Value) (bool, error) {
	res, err := callForValue(m, p.hasFn, v, key)
	if err != nil {
		return false, err
	}
	b, ok := res.(Bool)
	if !ok {
		return false, p.wrongResult("has", "a Bool", res)
	}
	return b.Bool(), nil
}

func (p *programType) iterate(m *VM, v Value) (Iterator, error) {
	res, err := callForValue(m, p.iterateFn, v)
	if err != nil {
		return nil, err
	}
	// The result is tested by what it is, and not with IsIterable, which v itself
	// passes: making an iterator of v would call iterate again, forever, each
	// call having returned, so that no check of the depth would ever stop it.
	switch res.(type) {
	case Iterator, *List, *Map:
		return MakeIterator(m, res)
	default:
		return nil, p.wrongResult("iterate", "an Iter, a List or a Map", res)
	}
}

func (p *programType) reader(m *VM, v Value) (Reader, error) {
	res, err := callForValue(m, p.readerFn, v)
	if err != nil {
		return nil, err
	}
	// Not IsReadable, for the reason that iterate does not ask IsIterable.
	_, isStr := res.(String)
	if !isStr && !ReaderType.Is(res) {
		return nil, p.wrongResult("reader", "a Reader or a Str", res)
	}
	return MakeReader(m, res)
}

func (p *programType) close(m *VM, v Value) error {
	_, err := m.Call(p.closeFn, []Value{v}, 0)
	return err
}

// evalOp is the Op of the type. eq and cmp take two values of the type only,
// while an arithmetic operator takes what its function takes.
//
// An operator is refused with ErrOperationNotSupported itself, and only when no
// function is called: the error of a function is returned as it is.
func (p *programType) evalOp(m *VM, op Op, left, right Value) (Value, error) {
	switch op {
	case OpEq:
		return p.equal(m, left, right)

	case OpLT, OpLE, OpGT, OpGE:
		return p.compare(m, op, left, right)

	case OpUMinus:
		if p.negFn == nil {
			return nil, ErrOperationNotSupported
		}
		return callForValue(m, p.negFn, left)
	}

	fn := p.arithmetic(op)
	if fn == nil {
		return nil, ErrOperationNotSupported
	}
	return callForValue(m, fn, left, right)
}

// arithmetic returns the function of a binary arithmetic operator, nil if the
// type has none.
func (p *programType) arithmetic(op Op) Value {
	switch op {
	case OpAdd:
		return p.addFn
	case OpSub:
		return p.subFn
	case OpMult:
		return p.mulFn
	case OpDiv:
		return p.divFn
	case OpMod:
		return p.modFn
	default:
		return nil
	}
}

func (p *programType) equal(m *VM, left, right Value) (Value, error) {
	if p.eqFn == nil || TypeOf(left) != p.typ || TypeOf(right) != p.typ {
		return nil, ErrOperationNotSupported
	}
	// A value is equal to itself, whatever eq would say.
	if left == right {
		return True, nil
	}

	res, err := callForValue(m, p.eqFn, left, right)
	if err != nil {
		return nil, err
	}
	b, ok := res.(Bool)
	if !ok {
		return nil, p.wrongResult("eq", "a Bool", res)
	}
	return b, nil
}

func (p *programType) compare(m *VM, op Op, left, right Value) (Value, error) {
	if p.cmpFn == nil || TypeOf(left) != p.typ || TypeOf(right) != p.typ {
		return nil, ErrOperationNotSupported
	}

	res, err := callForValue(m, p.cmpFn, left, right)
	if err != nil {
		return nil, err
	}
	order, ok := res.(Int)
	if !ok {
		return nil, p.wrongResult("cmp", "an Int", res)
	}
	// left compares with right as the order does with zero.
	return evalInts(op, order, NewInt(0))
}

// wrongResult is the error of the function name, which returned got and not
// what want says.
func (p *programType) wrongResult(name, want string, got Value) error {
	return fmt.Errorf(
		"%v: %q must return %s, not %v", p.typ, name, want, TypeName(got))
}

// callForValue calls fn for one result.
func callForValue(m *VM, fn Value, args ...Value) (Value, error) {
	rets, err := m.Call(fn, args, 1)
	if err != nil {
		return nil, err
	}
	return rets[0], nil
}
