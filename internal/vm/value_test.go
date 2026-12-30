package vm_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// valueTestValue is a value of a type that a test makes, to give it the traits
// that the test needs.
type valueTestValue struct {
	typ  *vm.Type
	name string
}

func (v *valueTestValue) String() string { return v.name }
func (v *valueTestValue) Type() *vm.Type { return v.typ }

func newValueTestValue(typeName string, traits vm.Traits) *valueTestValue {
	typ := vm.NewType("test." + typeName)
	typ.SetTraits(traits)
	return &valueTestValue{typ: typ, name: typeName}
}

func TestEvalOpOfTwoOfAKind(t *testing.T) {
	kinds := []struct {
		typ    *vm.Type
		values []vm.Value
	}{
		{vm.IntType, []vm.Value{vm.NewInt(7), vm.NewInt(2), vm.NewInt(0)}},
		{vm.FloatType, []vm.Value{vm.NewFloat(7), vm.NewFloat(2), vm.NewFloat(0)}},
		{vm.StrType, []vm.Value{vm.NewString("a"), vm.NewString("b"), vm.NewString("")}},
		{vm.BoolType, []vm.Value{vm.True, vm.False}},
	}
	ops := []vm.Op{
		vm.OpUMinus, vm.OpAdd, vm.OpSub, vm.OpMult, vm.OpDiv, vm.OpMod,
		vm.OpLT, vm.OpLE, vm.OpGT, vm.OpGE, vm.OpEq, vm.OpNE,
	}

	var m *vm.VM
	for _, kind := range kinds {
		eval := kind.typ.Traits().Op
		for _, op := range ops {
			t.Run(fmt.Sprintf("%v_%v", kind.typ, op), func(t *testing.T) {
				for _, left := range kind.values {
					for _, right := range kind.values {
						if op == vm.OpUMinus {
							right = nil
						}
						// No type is asked for !=, which is the negation of ==.
						tableOp := op
						if op == vm.OpNE {
							tableOp = vm.OpEq
						}

						want, wantErr := eval(nil, tableOp, left, right)
						got, err := m.EvalOp(op, left, right)

						switch {
						case wantErr == vm.ErrOperationNotSupported:
							require.ErrorIs(t, err, vm.ErrOperationNotSupported)
							text := fmt.Sprintf(
								"operation not supported between %v and %v", kind.typ, kind.typ)
							if op == vm.OpUMinus {
								text = fmt.Sprintf("operation not supported for %v", kind.typ)
							}
							require.EqualError(t, err, text)

						case wantErr != nil:
							require.Equal(t, wantErr, err)

						default:
							require.NoError(t, err)
							if op == vm.OpNE {
								want = vm.NewBool(want != vm.True)
							}
							require.Equal(t, want, got, "%v %v", left, right)
						}
					}
				}
			})
		}
	}
}

func TestEvalOpOfTypes(t *testing.T) {
	type call struct {
		who         string
		op          vm.Op
		left, right vm.Value
	}

	var calls []call
	operand := func(name string, res vm.Value, err error) *valueTestValue {
		return newValueTestValue(name, vm.Traits{
			Op: func(_ *vm.VM, op vm.Op, left, right vm.Value) (vm.Value, error) {
				calls = append(calls, call{name, op, left, right})
				return res, err
			},
		})
	}

	refusesA := operand("A", nil, vm.ErrOperationNotSupported)
	refusesB := operand("B", nil, vm.ErrOperationNotSupported)
	takes := operand("Takes", vm.NewInt(9), nil)
	inner := fmt.Errorf("inner: %w", vm.ErrOperationNotSupported)
	fails := operand("Fails", nil, inner)
	plain := newValueTestValue("Plain", vm.Traits{})

	var m *vm.VM
	eval := func(op vm.Op, left, right vm.Value) (vm.Value, []call, error) {
		calls = nil
		res, err := m.EvalOp(op, left, right)
		return res, calls, err
	}

	t.Run("left then right", func(t *testing.T) {
		res, calls, err := eval(vm.OpAdd, refusesA, takes)
		require.NoError(t, err)
		require.Equal(t, vm.NewInt(9), res)
		require.Equal(t, []call{
			{"A", vm.OpAdd, refusesA, takes},
			{"Takes", vm.OpAdd, refusesA, takes},
		}, calls)
	})

	t.Run("a type is asked once", func(t *testing.T) {
		_, calls, err := eval(vm.OpAdd, refusesA, refusesA)
		require.EqualError(t, err, "operation not supported between test.A and test.A")
		require.Len(t, calls, 1)
	})

	t.Run("a type with no Op", func(t *testing.T) {
		res, calls, err := eval(vm.OpSub, plain, takes)
		require.NoError(t, err)
		require.Equal(t, vm.NewInt(9), res)
		require.Equal(t, []call{{"Takes", vm.OpSub, plain, takes}}, calls)
	})

	t.Run("both refuse", func(t *testing.T) {
		_, _, err := eval(vm.OpLT, refusesA, refusesB)
		require.ErrorIs(t, err, vm.ErrOperationNotSupported)
		require.EqualError(t, err, "operation not supported between test.A and test.B")

		res, _, err := eval(vm.OpEq, refusesA, refusesB)
		require.NoError(t, err)
		require.Equal(t, vm.False, res)

		res, _, err = eval(vm.OpEq, refusesA, refusesA)
		require.NoError(t, err)
		require.Equal(t, vm.True, res)

		res, calls, err := eval(vm.OpNE, refusesA, refusesB)
		require.NoError(t, err)
		require.Equal(t, vm.True, res)
		require.Equal(t, []call{
			{"A", vm.OpEq, refusesA, refusesB},
			{"B", vm.OpEq, refusesA, refusesB},
		}, calls)
	})

	t.Run("an error that wraps the sentinel", func(t *testing.T) {
		_, calls, err := eval(vm.OpAdd, fails, takes)
		require.True(t, err == inner, "error: %v", err)
		require.Len(t, calls, 1)

		_, _, err = eval(vm.OpUMinus, fails, nil)
		require.True(t, err == inner, "error: %v", err)
	})

	t.Run("nil operand", func(t *testing.T) {
		_, calls, err := eval(vm.OpAdd, takes, nil)
		require.EqualError(t, err, "operation not supported between test.Takes and Nil")
		require.Empty(t, calls)

		res, calls, err := eval(vm.OpEq, nil, takes)
		require.NoError(t, err)
		require.Equal(t, vm.False, res)
		require.Empty(t, calls)

		res, _, err = eval(vm.OpEq, nil, nil)
		require.NoError(t, err)
		require.Equal(t, vm.True, res)
	})

	t.Run("unary minus", func(t *testing.T) {
		res, calls, err := eval(vm.OpUMinus, takes, nil)
		require.NoError(t, err)
		require.Equal(t, vm.NewInt(9), res)
		require.Equal(t, []call{{"Takes", vm.OpUMinus, takes, nil}}, calls)

		_, _, err = eval(vm.OpUMinus, plain, nil)
		require.EqualError(t, err, "operation not supported for test.Plain")
	})

	t.Run("== that does not give a Bool", func(t *testing.T) {
		_, _, err := eval(vm.OpNE, takes, takes)
		require.EqualError(t, err, `evaluation of Eq resulted in "Int" instead of Bool`)
	})
}

func TestToText(t *testing.T) {
	var m *vm.VM

	var asked []string
	var failing error
	textType := vm.NewType("test.Text")
	textType.SetTraits(vm.Traits{
		Str: func(_ *vm.VM, v vm.Value) (string, error) {
			name := v.String()
			asked = append(asked, name)
			if name == "b" {
				return "", failing
			}
			return "<" + name + ">", nil
		},
	})
	text := func(name string) vm.Value {
		return &valueTestValue{typ: textType, name: name}
	}

	t.Run("values", func(t *testing.T) {
		list := testList(nil, vm.NewString("s"), vm.NewInt(1), text("a"))
		mp := testMap("k", list)
		mp.Put(text("c"), vm.NewString("s"))

		got, err := m.ToText(mp)
		require.NoError(t, err)
		require.Equal(t, `{k: [<nil> s 1 <a>], [<c>]: "s"}`, got)
		require.Equal(t, `{k: [<nil> s 1 a], [c]: "s"}`, mp.String())

		got, err = m.ToText(nil)
		require.NoError(t, err)
		require.Equal(t, "<nil>", got)

		got, err = m.ToText(text("d"))
		require.NoError(t, err)
		require.Equal(t, "<d>", got)
	})

	t.Run("cycle", func(t *testing.T) {
		list := testList(nil)
		list.Put(0, testMap("l", list))

		got, err := m.ToText(list)
		require.NoError(t, err)
		require.Equal(t, "[{l: <cycle>}]", got)
	})

	failing = errors.New("no text")
	collections := map[string]vm.Value{
		"list": testList(text("a"), text("b"), text("c")),
		"map": func() vm.Value {
			mp := testMap("x", text("a"))
			mp.Put(vm.NewString("y"), text("b"))
			mp.Put(vm.NewString("z"), text("c"))
			return mp
		}(),
		"nested": testList(testList(text("a")), testList(text("b")), testList(text("c"))),
		"key": func() vm.Value {
			mp := vm.NewMap()
			mp.Put(text("a"), vm.NewInt(1))
			mp.Put(text("b"), text("c"))
			return mp
		}(),
	}
	for name, value := range collections {
		t.Run("error in a "+name, func(t *testing.T) {
			asked = nil
			_, err := m.ToText(value)
			require.True(t, err == failing, "error: %v", err)
			require.Equal(t, []string{"a", "b"}, asked)
		})
	}
}

// The text of an element can change the map that it is in, whose entries are
// written as they were.
func TestToTextOfAMapThatChanges(t *testing.T) {
	mp := vm.NewMap()
	deletes := newValueTestValue("Deletes", vm.Traits{
		Str: func(_ *vm.VM, v vm.Value) (string, error) {
			mp.Delete(vm.NewString("x"))
			return "deleted", nil
		},
	})
	mp.Put(vm.NewString("x"), deletes)
	mp.Put(vm.NewString("y"), vm.NewInt(2))

	var m *vm.VM
	got, err := m.ToText(mp)
	require.NoError(t, err)
	require.Equal(t, "{x: deleted, y: 2}", got)
}

func TestIndexByType(t *testing.T) {
	var m *vm.VM

	var calls []string
	index := func(_ *vm.VM, _, key vm.Value) (vm.Value, bool, error) {
		calls = append(calls, "index")
		if key != vm.NewString("k") {
			return nil, false, nil
		}
		return vm.NewInt(1), true, nil
	}
	has := func(_ *vm.VM, _, key vm.Value) (bool, error) {
		calls = append(calls, "has")
		return key == vm.NewString("k"), nil
	}
	setIndex := func(_ *vm.VM, _, _, _ vm.Value) error {
		calls = append(calls, "set_index")
		return nil
	}

	nothing := newValueTestValue("Nothing", vm.Traits{})
	indexed := newValueTestValue("Indexed", vm.Traits{Index: index})
	withHas := newValueTestValue("WithHas", vm.Traits{Index: index, Has: has})
	written := newValueTestValue("Written", vm.Traits{SetIndex: setIndex})

	k, x := vm.NewString("k"), vm.NewString("x")

	t.Run("not indexable", func(t *testing.T) {
		for _, optional := range []bool{false, true} {
			_, err := m.Index(nothing, k, optional)
			require.EqualError(t, err, "type test.Nothing is not indexable")
		}
		_, err := m.Index(written, k, false)
		require.EqualError(t, err, "type test.Written is not indexable")

		err = m.SetIndex(nothing, k, x)
		require.EqualError(t, err, "type test.Nothing is not indexable")
	})

	t.Run("index", func(t *testing.T) {
		got, err := m.Index(indexed, k, false)
		require.NoError(t, err)
		require.Equal(t, vm.NewInt(1), got)

		_, err = m.Index(indexed, x, false)
		require.EqualError(t, err, `cannot index value with key "x"`)

		got, err = m.Index(indexed, x, true)
		require.NoError(t, err)
		require.Nil(t, got)
	})

	t.Run("has is asked first for an optional index", func(t *testing.T) {
		calls = nil
		got, err := m.Index(withHas, x, true)
		require.NoError(t, err)
		require.Nil(t, got)
		require.Equal(t, []string{"has"}, calls)

		calls = nil
		got, err = m.Index(withHas, k, true)
		require.NoError(t, err)
		require.Equal(t, vm.NewInt(1), got)
		require.Equal(t, []string{"has", "index"}, calls)

		calls = nil
		_, err = m.Index(withHas, x, false)
		require.EqualError(t, err, `cannot index value with key "x"`)
		require.Equal(t, []string{"index"}, calls)
	})

	t.Run("assignment", func(t *testing.T) {
		err := m.SetIndex(indexed, k, x)
		require.EqualError(t, err, "test.Indexed is read-only")

		calls = nil
		require.NoError(t, m.SetIndex(written, k, x))
		require.Equal(t, []string{"set_index"}, calls)
	})

	t.Run("errors of the functions", func(t *testing.T) {
		boom := errors.New("boom")
		broken := newValueTestValue("Broken", vm.Traits{
			Index: func(_ *vm.VM, _, _ vm.Value) (vm.Value, bool, error) {
				return nil, false, boom
			},
			SetIndex: func(_ *vm.VM, _, _, _ vm.Value) error { return boom },
			Slice: func(_ *vm.VM, _, _, _ vm.Value) (vm.Value, error) {
				return nil, boom
			},
		})
		for _, optional := range []bool{false, true} {
			_, err := m.Index(broken, k, optional)
			require.True(t, err == boom, "error: %v", err)
		}
		require.True(t, m.SetIndex(broken, k, x) == boom)
		_, err := m.Slice(broken, nil, nil)
		require.True(t, err == boom, "error: %v", err)

		failsHas := newValueTestValue("FailsHas", vm.Traits{
			Index: index,
			Has: func(_ *vm.VM, _, _ vm.Value) (bool, error) {
				return false, boom
			},
		})
		_, err = m.Index(failsHas, k, true)
		require.True(t, err == boom, "error: %v", err)
	})

	t.Run("nil", func(t *testing.T) {
		_, err := m.Index(nil, k, false)
		require.EqualError(t, err, "cannot index nil value")

		got, err := m.Index(nil, k, true)
		require.NoError(t, err)
		require.Nil(t, got)

		err = m.SetIndex(nil, k, x)
		require.EqualError(t, err, "cannot assign: value is nil")

		_, err = m.Slice(nil, vm.NewInt(0), nil)
		require.EqualError(t, err, `cannot slice "Nil"`)
	})

	t.Run("lists and maps", func(t *testing.T) {
		list := testList(vm.NewInt(1), vm.NewInt(2))
		mp := testMap("k", vm.NewInt(1))

		for _, optional := range []bool{false, true} {
			got, err := m.Index(list, vm.NewInt(-1), optional)
			require.NoError(t, err)
			require.Equal(t, vm.NewInt(2), got)

			got, err = m.Index(mp, k, optional)
			require.NoError(t, err)
			require.Equal(t, vm.NewInt(1), got)

			_, err = m.Index(list, k, optional)
			require.EqualError(t, err, "cannot index List using key type Str")
		}

		for _, missing := range []struct{ container, key vm.Value }{
			{list, vm.NewInt(2)},
			{mp, x},
		} {
			_, err := m.Index(missing.container, missing.key, false)
			require.EqualError(t, err,
				fmt.Sprintf("cannot index value with key %q", missing.key))

			got, err := m.Index(missing.container, missing.key, true)
			require.NoError(t, err)
			require.Nil(t, got)
		}

		require.NoError(t, m.SetIndex(list, vm.NewInt(0), x))
		require.NoError(t, m.SetIndex(mp, x, k))
		require.Equal(t, "[x 2]", list.String())
		require.Equal(t, `{k: 1, x: "k"}`, mp.String())

		got, err := m.Slice(list, vm.NewInt(1), nil)
		require.NoError(t, err)
		require.Equal(t, "[2]", got.String())

		_, err = m.Slice(mp, vm.NewInt(0), nil)
		require.EqualError(t, err, `cannot slice "Map"`)
	})

	t.Run("slice", func(t *testing.T) {
		_, err := m.Slice(nothing, vm.NewInt(0), nil)
		require.EqualError(t, err, `cannot slice "test.Nothing"`)

		sliced := newValueTestValue("Sliced", vm.Traits{
			Slice: func(_ *vm.VM, _, begin, end vm.Value) (vm.Value, error) {
				return testList(begin, end), nil
			},
		})
		got, err := m.Slice(sliced, vm.NewInt(0), nil)
		require.NoError(t, err)
		require.Equal(t, "[0 <nil>]", got.String())
	})
}

func TestIterateAndReadByType(t *testing.T) {
	var m *vm.VM
	boom := errors.New("boom")

	broken := newValueTestValue("BrokenSource", vm.Traits{
		Iterate: func(_ *vm.VM, _ vm.Value) (vm.Iterator, error) { return nil, boom },
		Reader:  func(_ *vm.VM, _ vm.Value) (vm.Reader, error) { return nil, boom },
	})
	nothing := newValueTestValue("NoSource", vm.Traits{})

	_, err := vm.MakeIterator(m, broken)
	require.True(t, err == boom, "error: %v", err)
	_, err = vm.MakeReader(m, broken)
	require.True(t, err == boom, "error: %v", err)

	_, err = vm.MakeIterator(m, nothing)
	require.ErrorIs(t, err, vm.ErrIsNotIterable)
	require.EqualError(t, err, `value of type "test.NoSource" is not iterable`)
	_, err = vm.MakeReader(m, nothing)
	require.ErrorIs(t, err, vm.ErrIsNotReadable)
	require.EqualError(t, err, `type "test.NoSource" is not readable`)

	reader, err := vm.MakeReader(m, nil)
	require.NoError(t, err)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Empty(t, data)
}

func TestCloseValue(t *testing.T) {
	var m *vm.VM

	require.EqualError(t, m.CloseValue(vm.NewInt(1)), "Int is not closeable")
	require.EqualError(t, m.CloseValue(nil), "Nil is not closeable")

	boom := errors.New("boom")
	closed := 0
	closeable := newValueTestValue("Closeable", vm.Traits{
		Close: func(_ *vm.VM, _ vm.Value) error {
			closed++
			return boom
		},
	})
	require.True(t, m.CloseValue(closeable) == boom)
	require.Equal(t, 1, closed)
}
