package vm_test

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

var typeTestWriterType = vm.NewType("test.Writer")

func init() {
	typeTestWriterType.SetTraits(vm.Traits{
		Writer: func(_ *vm.VM, v vm.Value) (vm.Writer, error) {
			return v.(*typeTestWriter), nil
		},
	})
}

// typeTestWriter is a writer of a type of its own.
type typeTestWriter struct{}

func (w *typeTestWriter) String() string              { return "<writer>" }
func (w *typeTestWriter) Type() *vm.Type              { return typeTestWriterType }
func (w *typeTestWriter) Write(p []byte) (int, error) { return len(p), nil }

func TestTypeString(t *testing.T) {
	require.Equal(t, "Int", vm.IntType.String())
	require.Equal(t, "time.Time", vm.NewType("time.Time").String())
	require.Equal(t, "error.Error", vm.RootErrorType.String())
	require.Equal(t, "error.IO", vm.NewErrorType("error.IO", "I/O error", nil).String())
	require.Equal(t, `error.new("say \"no\"")`, vm.NewErrorType("", `say "no"`, nil).String())
	require.Equal(t, `error.new("")`, vm.NewErrorType("", "", nil).String())
}

func TestTypeOf(t *testing.T) {
	require.Same(t, vm.NilType, vm.TypeOf(nil))
	require.Equal(t, "Nil", vm.TypeName(nil))
	require.Same(t, vm.IntType, vm.TypeOf(vm.NewInt(1)))
	require.Same(t, vm.TypeType, vm.TypeOf(vm.IntType))
	require.Same(t, vm.TypeType, vm.TypeOf(vm.TypeType))
	require.Same(t, vm.TypeType, vm.TypeOf(vm.RootErrorType))
}

func TestTypeIsA(t *testing.T) {
	parent := vm.NewErrorType("", "parent", nil)
	child := vm.NewErrorType("", "child", parent)

	require.True(t, child.IsA(child))
	require.True(t, child.IsA(parent))
	require.True(t, child.IsA(vm.RootErrorType))
	require.False(t, parent.IsA(child))
	require.False(t, vm.IntType.IsA(vm.RootErrorType))
	require.False(t, (*vm.Type)(nil).IsA(vm.RootErrorType))

	require.True(t, child.IsErrorType())
	require.True(t, vm.RootErrorType.IsErrorType())
	require.False(t, vm.IntType.IsErrorType())
	require.Same(t, parent, child.Parent())
	require.Same(t, vm.RootErrorType, parent.Parent())
	require.Nil(t, vm.RootErrorType.Parent())
	require.Equal(t, "child", child.Desc())
}

func TestTypeIs(t *testing.T) {
	reader := vm.NewString("s").MakeReader()
	writer := &typeTestWriter{}
	iter := vm.NewIterator(nil, nil, 1)
	fn := vm.NewNativeFn(nil)
	errType := vm.NewErrorType("", "t", nil)
	withCtor := vm.NewType("test.Made")
	withCtor.SetConstructor(func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
		return nil, nil
	})

	values := []struct {
		name string
		v    vm.Value
		is   []*vm.Type
	}{
		{"nil", nil, []*vm.Type{vm.NilType}},
		{"int", vm.NewInt(1), []*vm.Type{vm.IntType}},
		{"string", vm.NewString("s"), []*vm.Type{vm.StrType}},
		{"list", vm.NewList(), []*vm.Type{vm.ListType, vm.IterableType}},
		{"map", vm.NewMap(), []*vm.Type{vm.MapType, vm.IterableType}},
		{"iterator", iter, []*vm.Type{vm.IterType, vm.IterableType}},
		{"reader", reader, []*vm.Type{vm.ReaderType}},
		{"writer", writer, []*vm.Type{typeTestWriterType, vm.WriterType}},
		{"function", fn, []*vm.Type{vm.FuncType, vm.CallableType}},
		{"type", vm.IntType, []*vm.Type{vm.TypeType, vm.CallableType}},
		{"error type", errType, []*vm.Type{vm.TypeType, vm.CallableType}},
		{"type with a constructor", withCtor, []*vm.Type{vm.TypeType, vm.CallableType}},
		{"error", vm.NewError(errType, "", nil), []*vm.Type{errType, vm.RootErrorType}},
	}
	types := []*vm.Type{
		vm.NilType, vm.BoolType, vm.IntType, vm.FloatType, vm.StrType, vm.ListType,
		vm.MapType, vm.RegexType, vm.FuncType, vm.TypeType, vm.IterType,
		vm.IterableType, vm.ReaderType, vm.WriterType, vm.CallableType,
		vm.RootErrorType, errType, typeTestWriterType,
	}

	for _, value := range values {
		t.Run(value.name, func(t *testing.T) {
			var got []*vm.Type
			for _, typ := range types {
				if typ.Is(value.v) {
					got = append(got, typ)
				}
			}
			require.ElementsMatch(t, value.is, got)
		})
	}
}

func TestTypeFields(t *testing.T) {
	parent := vm.NewErrorType("error.Parent", "the parent", nil)
	child := vm.NewErrorType("error.Child", "the child", parent)

	field := func(typ *vm.Type, name string) vm.Value {
		v, ok, err := typ.Index(vm.NewString(name))
		require.NoError(t, err)
		require.True(t, ok)
		return v
	}

	require.Same(t, parent, field(child, "parent"))
	require.Equal(t, vm.NewString("the child"), field(child, "description"))

	// The nil of the language, and not a nil *Type.
	require.True(t, field(vm.RootErrorType, "parent") == nil)
	require.True(t, field(vm.IntType, "parent") == nil)

	for _, bad := range []struct {
		key  vm.Value
		want string
	}{
		{vm.NewString("x"), `Int does not have field "x"`},
		{vm.NewString("description"), `Int does not have field "description"`},
		{vm.NewInt(1), `Int does not have field 1`},
	} {
		_, _, err := vm.IntType.Index(bad.key)
		require.EqualError(t, err, bad.want)
		require.True(t, vm.IsFault(err))
	}

	var m *vm.VM
	err := m.SetIndex(child, vm.NewString("parent"), nil)
	require.EqualError(t, err, "Type is read-only")
	require.True(t, vm.IsFault(err))
}

func TestTypeCall(t *testing.T) {
	t.Run("no constructor", func(t *testing.T) {
		_, err := vm.NewType("time.Time").Call(nil, nil, 1)
		require.EqualError(t, err, "type time.Time cannot be called")
		require.True(t, vm.IsFault(err))
	})

	t.Run("constructor", func(t *testing.T) {
		typ := vm.NewType("test.Made")
		ctor := func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
			return []vm.Value{args[0]}, nil
		}
		typ.SetConstructor(ctor)

		got, err := typ.Call(nil, []vm.Value{vm.NewInt(7)}, 1)
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NewInt(7)}, got)
		require.Panics(t, func() { typ.SetConstructor(ctor) })

		errType := vm.NewErrorType("", "failed", nil)
		require.Panics(t, func() { errType.SetConstructor(ctor) })
	})

	t.Run("error type", func(t *testing.T) {
		typ := vm.NewErrorType("", "failed", nil)
		got, err := typ.Call(nil, []vm.Value{vm.NewString("why"), vm.NewInt(1)}, 1)
		require.NoError(t, err)
		require.Len(t, got, 1)
		rerr, ok := got[0].(*vm.RuntimeError)
		require.True(t, ok)
		require.Same(t, typ, rerr.ErrType())
		require.Equal(t, "failed: why", rerr.Message())
		require.Equal(t, vm.NewInt(1), rerr.Data())
	})
}

func TestTypeOfAFault(t *testing.T) {
	fault := &vm.RuntimeError{Err: errors.New("boom")}

	require.Nil(t, fault.ErrType())
	require.Equal(t, "fault", vm.TypeOf(fault).String())
	require.False(t, vm.RootErrorType.Is(fault))
}
