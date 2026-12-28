package stubtest_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/stub/stubtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// call calls the generated wrapper exported as name, the way the VM calls a
// native function. The implementations in stubtest never use the VM, so none
// is given. To cover another generator feature: declare a function in
// stubtest.stubgen, implement it trivially in stubtest.go, and call it here.
func call(t *testing.T, name string, nret int, args []vm.Value) ([]vm.Value, error) {
	t.Helper()
	for _, e := range stubtest.Exports {
		if e.N == name {
			return e.F(nil, args, nret)
		}
	}
	t.Fatalf("%q is not exported by stubtest", name)
	return nil, nil
}

// type is a keyword of the stubgen language, and still names a function.
func TestKeywordFuncName(t *testing.T) {
	t.Run("value", func(t *testing.T) {
		res, err := call(t, "type", 1, []vm.Value{vm.NewInt(1)})
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.IntType}, res)
	})

	t.Run("nil", func(t *testing.T) {
		res, err := call(t, "type", 1, []vm.Value{nil})
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NilType}, res)
	})

	t.Run("too_few_args", func(t *testing.T) {
		_, err := call(t, "type", 1, []vm.Value{})
		require.ErrorIs(t, err, stub.ErrInsufficientArgs)
	})

	t.Run("too_many_args", func(t *testing.T) {
		_, err := call(t, "type", 1, []vm.Value{vm.NewInt(1), vm.NewInt(2)})
		require.ErrorIs(t, err, stub.ErrTooManyArgs)
	})
}

// callType calls the type of a Token, as a program that calls it does. The
// constructors in stubtest never use the VM, so none is given.
func callType(args ...vm.Value) ([]vm.Value, error) {
	return stubtest.TokenType.Call(nil, args, 1)
}

// A type that the spec declares for a Go type of the package is exported under
// its name, as a value and not as a function: its constructor is no export of
// its own.
func TestTypeIsExported(t *testing.T) {
	var exported []export.Export
	for _, e := range stubtest.Exports {
		if e.N == "Token" {
			exported = append(exported, e)
		}
	}
	require.Len(t, exported, 1)
	require.Equal(t, export.Value, exported[0].T)
	require.Same(t, stubtest.TokenType, exported[0].V)
	require.Equal(t, "stubtest.Token", stubtest.TokenType.String())
	require.Same(t, stubtest.TokenType, vm.TypeOf(&stubtest.Token{}))
}

// A call of the type calls the overload of its constructor that takes the
// arguments.
func TestCallOfAType(t *testing.T) {
	t.Run("no_args", func(t *testing.T) {
		res, err := callType()
		require.NoError(t, err)
		require.Equal(t, []vm.Value{&stubtest.Token{}}, res)
	})

	t.Run("text", func(t *testing.T) {
		res, err := callType(vm.NewString("abc"))
		require.NoError(t, err)
		require.Equal(t, []vm.Value{&stubtest.Token{Text: "abc"}}, res)
	})

	t.Run("invalid_arg", func(t *testing.T) {
		_, err := callType(vm.NewInt(1))
		require.ErrorIs(t, err, stub.ErrInvalidArg)
	})

	t.Run("nil_arg", func(t *testing.T) {
		_, err := callType(nil)
		require.ErrorIs(t, err, stub.ErrInvalidArg)
	})

	t.Run("too_many_args", func(t *testing.T) {
		_, err := callType(vm.NewString("a"), vm.NewString("b"))
		require.ErrorIs(t, err, stub.ErrTooManyArgs)
	})
}

// A declaration after a keyword-named function in the same file still parses.
func TestFuncAfterKeywordFuncName(t *testing.T) {
	res, err := call(t, "upper", 1, []vm.Value{vm.NewString("abc")})
	require.NoError(t, err)
	require.Equal(t, []vm.Value{vm.NewString("ABC")}, res)
}

// A function declared with a variadic return ("...Any") gets the nret of the
// call and returns the values it builds, as many as the call needs. nret is 0
// for a call whose results are discarded.
func TestVariadicReturn(t *testing.T) {
	for _, nret := range []int{0, 1, 3} {
		t.Run(fmt.Sprintf("nret_%d", nret), func(t *testing.T) {
			res, err := call(t, "repeat", nret, []vm.Value{vm.NewString("x")})
			require.NoError(t, err)
			require.Len(t, res, nret)
			for _, v := range res {
				require.Equal(t, vm.NewString("x"), v)
			}
		})
	}
}

// The overloads of one function may differ in return shape: shape(Int)
// returns one value, shape(Str) as many as the call needs.
func TestVariadicReturnOverload(t *testing.T) {
	t.Run("fixed", func(t *testing.T) {
		res, err := call(t, "shape", 1, []vm.Value{vm.NewInt(7)})
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NewInt(8)}, res)
	})

	t.Run("variadic", func(t *testing.T) {
		res, err := call(t, "shape", 2, []vm.Value{vm.NewString("x")})
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NewString("x"), vm.NewString("x")}, res)
	})
}

// The wrapper of a variadic return returns the slice of the implementation
// unchanged: it neither pads it to nret nor truncates it. three always returns
// three values whatever nret is: more than nret 0 and 1 ask for, fewer than
// nret 5. The wrapper does not check nret either: the VM does (it rejects fewer
// values than nret).
func TestVariadicReturnUnchanged(t *testing.T) {
	want := []vm.Value{vm.NewInt(1), vm.NewInt(2), vm.NewInt(3)}
	for _, nret := range []int{0, 1, 5} {
		t.Run(fmt.Sprintf("nret_%d", nret), func(t *testing.T) {
			res, err := call(t, "three", nret, nil)
			require.NoError(t, err)
			require.Equal(t, want, res)
		})
	}
}

// The generator tries Any after every other type of an argument position. The
// overload of rank on Any? takes every call that the overloads on Token and Iter
// take, and more (it has a variadic tail), so it would shadow them if it came
// first. Each overload returns its own name.
func TestAnyIsTriedLast(t *testing.T) {
	list := vm.NewListWithSlice([]vm.Value{vm.NewInt(1), vm.NewInt(2)})

	tests := []struct {
		name string
		args []vm.Value
		want string
	}{
		{"token", []vm.Value{&stubtest.Token{}}, "Token"},
		{"list", []vm.Value{list}, "Iter"},
		{"iterator", []vm.Value{list.MakeIterator()}, "Iter"},
		{"nil", []vm.Value{nil}, "Any"},
		{"int", []vm.Value{vm.NewInt(1)}, "Any"},
		{
			"int_and_more_args",
			[]vm.Value{vm.NewInt(1), vm.NewInt(2), vm.NewString("x")},
			"Any",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := call(t, "rank", 1, tt.args)
			require.NoError(t, err)
			require.Equal(t, []vm.Value{vm.NewString(tt.want)}, res)
		})
	}

	// The overloads on Token and Iter take no more arguments, and a call that
	// one of them matches does not go on to the overload on Any?.
	t.Run("list_and_more_args", func(t *testing.T) {
		_, err := call(t, "rank", 1, []vm.Value{list, vm.NewInt(1)})
		require.ErrorIs(t, err, stub.ErrTooManyArgs)
	})

	t.Run("token_and_more_args", func(t *testing.T) {
		_, err := call(t, "rank", 1, []vm.Value{&stubtest.Token{}, vm.NewInt(1)})
		require.ErrorIs(t, err, stub.ErrTooManyArgs)
	})
}
