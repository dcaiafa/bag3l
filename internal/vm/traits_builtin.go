package vm

import "fmt"

func init() {
	IntType.SetTraits(Traits{Op: evalNumbers})
	FloatType.SetTraits(Traits{Op: evalNumbers})
	BoolType.SetTraits(Traits{Op: boolOp})
	StrType.SetTraits(Traits{
		Index:  strIndex,
		Slice:  strSlice,
		Len:    strLen,
		Reader: strReader,
		Op:     strOp,
	})
	ListType.SetTraits(Traits{
		Str:      formatText,
		Index:    listIndex,
		SetIndex: listSetIndex,
		Slice:    listSlice,
		Len:      listLen,
		Iterate:  listIterate,
	})
	MapType.SetTraits(Traits{
		Str:      formatText,
		Index:    mapIndex,
		SetIndex: mapSetIndex,
		Len:      mapLen,
		Has:      mapHas,
		Iterate:  mapIterate,
	})
	FuncType.SetTraits(Traits{Call: funcCall})
	TypeType.SetTraits(Traits{Index: typeIndex, Call: typeCall})
	IterType.SetTraits(Traits{Iterate: iterIterate, Close: iterClose})
	ReaderType.SetTraits(Traits{
		Reader:   readerReader,
		IsReader: true,
		Close:    closerClose,
	})
	WriterType.SetTraits(Traits{
		Writer: writerWriter,
		Call:   writerCall,
		Close:  closerClose,
	})
	RootErrorType.SetTraits(errorTraits())
	faultType.SetTraits(errorTraits())
}

// errorTraits returns the table of the error types. It is not a variable: its
// functions refer to RootErrorType, so the initialization of the two could be a
// cycle.
func errorTraits() Traits {
	return Traits{Index: errorIndex}
}

// evalNumbers is the Op of Int and Float. Two Ints have the operators of Int,
// and an Int with a Float, in either order, those of Float.
func evalNumbers(_ *VM, op Op, left, right Value) (Value, error) {
	switch l := left.(type) {
	case Int:
		switch r := right.(type) {
		case Int:
			return evalInts(op, l, r)
		case Float:
			return evalFloats(op, NewFloat(float64(l.Int64())), r)
		case nil:
			if op == OpUMinus {
				return NewInt(-l.Int64()), nil
			}
		}

	case Float:
		switch r := right.(type) {
		case Float:
			return evalFloats(op, l, r)
		case Int:
			return evalFloats(op, l, NewFloat(float64(r.Int64())))
		case nil:
			if op == OpUMinus {
				return NewFloat(-l.Float64()), nil
			}
		}
	}

	return nil, ErrOperationNotSupported
}

func boolOp(_ *VM, op Op, left, right Value) (Value, error) {
	l, ok := left.(Bool)
	r, ok2 := right.(Bool)
	if !ok || !ok2 {
		return nil, ErrOperationNotSupported
	}
	return evalBools(op, l, r)
}

func strOp(_ *VM, op Op, left, right Value) (Value, error) {
	l, ok := left.(String)
	r, ok2 := right.(String)
	if !ok || !ok2 {
		return nil, ErrOperationNotSupported
	}
	return evalStrs(op, l, r)
}

func strIndex(_ *VM, v, key Value) (Value, bool, error) {
	return v.(String).Index(key)
}

// strSlice returns the bytes of a Str from the index begin up to the index end,
// which a nil end puts at the end of the string and a negative one counts back
// from it.
func strSlice(_ *VM, v, begin, end Value) (Value, error) {
	s := v.(String)
	if end == nil {
		end = NewInt(int64(s.Len()))
	}

	bi, ok := begin.(Int)
	ei, ok2 := end.(Int)
	if !ok || !ok2 {
		return nil, fmt.Errorf(
			"slice indices must be Int; instead they are %q and %q",
			TypeName(begin), TypeName(end))
	}

	from := int(bi.Int64())
	to := int(ei.Int64())

	if from < 0 {
		return nil, fmt.Errorf(
			"invalid slice begin index %v; begin index must be >= 0",
			from)
	}

	if to < 0 {
		to = s.Len() + to
	}
	if to > s.Len() {
		to = s.Len()
	}
	if to < from {
		from = 0
		to = 0
	}

	return NewString(s.String()[from:to]), nil
}

func strLen(_ *VM, v Value) (int, error) {
	return v.(String).Len(), nil
}

func strReader(_ *VM, v Value) (Reader, error) {
	return v.(String).MakeReader(), nil
}

func listIndex(_ *VM, v, key Value) (Value, bool, error) {
	return v.(*List).Index(key)
}

func listSetIndex(_ *VM, v, key, value Value) error {
	return v.(*List).SetIndex(key, value)
}

func listSlice(_ *VM, v, begin, end Value) (Value, error) {
	return v.(*List).Slice(begin, end)
}

func listLen(_ *VM, v Value) (int, error) {
	return v.(*List).Len(), nil
}

func listIterate(_ *VM, v Value) (Iterator, error) {
	return v.(*List).MakeIterator(), nil
}

func mapIndex(_ *VM, v, key Value) (Value, bool, error) {
	return v.(*Map).Index(key)
}

func mapSetIndex(_ *VM, v, key, value Value) error {
	return v.(*Map).SetIndex(key, value)
}

func mapLen(_ *VM, v Value) (int, error) {
	return v.(*Map).Len(), nil
}

func mapHas(_ *VM, v, key Value) (bool, error) {
	return v.(*Map).Has(key), nil
}

func mapIterate(_ *VM, v Value) (Iterator, error) {
	return v.(*Map).MakeIterator(), nil
}

func funcCall(m *VM, v Value, args []Value, nRet int) ([]Value, error) {
	return m.Call(v, args, nRet)
}

func typeIndex(_ *VM, v, key Value) (Value, bool, error) {
	return v.(*Type).Index(key)
}

func typeCall(m *VM, v Value, args []Value, nRet int) ([]Value, error) {
	return v.(*Type).Call(m, args, nRet)
}

func iterIterate(_ *VM, v Value) (Iterator, error) {
	return v.(Iterator), nil
}

func iterClose(m *VM, v Value) error {
	return m.IterClose(v.(Iterator))
}

func readerReader(_ *VM, v Value) (Reader, error) {
	return v.(Reader), nil
}

func writerWriter(_ *VM, v Value) (Writer, error) {
	return v.(Writer), nil
}

func writerCall(m *VM, v Value, args []Value, _ int) ([]Value, error) {
	return CallWriter(m, v.(Writer), args)
}

// closerClose is the Close of the readers and the writers, some of which have
// nothing to close.
func closerClose(_ *VM, v Value) error {
	return closeIfCloser(v)
}

func errorIndex(_ *VM, v, key Value) (Value, bool, error) {
	return v.(*RuntimeError).Index(key)
}
