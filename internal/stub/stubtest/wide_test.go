package stubtest_test

import (
	"errors"
	"io"
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/stub/stubtest"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// A Token has traits too, so that the tests can tell that the overload on its
// own type takes it. None of them must be asked for.
func init() {
	asked := errors.New("the trait of a Token was asked for")
	stubtest.TokenType.SetTraits(vm.Traits{
		Call: func(*vm.VM, vm.Value, []vm.Value, int) ([]vm.Value, error) {
			return nil, asked
		},
		Iterate: func(*vm.VM, vm.Value) (vm.Iterator, error) {
			return nil, asked
		},
		Reader: func(*vm.VM, vm.Value) (vm.Reader, error) {
			return nil, asked
		},
	})
}

// traitsValue is a value that implements no Go interface but vm.Value: what can
// be done with it is what the traits of its type say.
type traitsValue struct {
	typ *vm.Type
}

func newTraitsValue(traits vm.Traits) *traitsValue {
	typ := vm.NewType("stubtest_test.Value")
	typ.SetTraits(traits)
	return &traitsValue{typ: typ}
}

func (v *traitsValue) String() string { return "<value>" }
func (v *traitsValue) Type() *vm.Type { return v.typ }

type testWriter struct{}

func (w *testWriter) String() string              { return "<writer>" }
func (w *testWriter) Type() *vm.Type              { return vm.WriterType }
func (w *testWriter) Write(p []byte) (int, error) { return len(p), nil }

// What the traits of the values of these tests give.
var (
	givenIter = vm.NewIterator(
		func(*vm.VM, []vm.Value, int) ([]vm.Value, error) { return nil, nil },
		nil, 1)
	givenReader = vm.NewString("abc").MakeReader()
	givenWriter = &testWriter{}
)

func callTrait(*vm.VM, vm.Value, []vm.Value, int) ([]vm.Value, error) {
	return nil, nil
}

func iterateTrait(*vm.VM, vm.Value) (vm.Iterator, error) { return givenIter, nil }
func readerTrait(*vm.VM, vm.Value) (vm.Reader, error)    { return givenReader, nil }
func writerTrait(*vm.VM, vm.Value) (vm.Writer, error)    { return givenWriter, nil }

// callOne calls a wrapper that returns one value.
func callOne(t *testing.T, name string, args ...vm.Value) vm.Value {
	t.Helper()
	res, err := call(t, name, 1, args)
	require.NoError(t, err)
	require.Len(t, res, 1)
	return res[0]
}

func requireInvalidArg(t *testing.T, name string, args ...vm.Value) {
	t.Helper()
	_, err := call(t, name, 1, args)
	require.ErrorIs(t, err, stub.ErrInvalidArg)
}

// A value with several traits is taken by the first of its own type, Callable,
// Writer, Iter, Reader and Any that there is an overload on.
func TestOverloadOnWideTypes(t *testing.T) {
	list := vm.NewListWithSlice(nil)
	fn := vm.NewNativeFn(func(*vm.VM, []vm.Value, int) ([]vm.Value, error) {
		return nil, nil
	})

	tests := []struct {
		name string
		arg  vm.Value
		want string
	}{
		{"token", &stubtest.Token{}, "Token"},
		{
			"callable_and_writer",
			newTraitsValue(vm.Traits{Call: callTrait, Writer: writerTrait}),
			"Callable",
		},
		{
			"callable_and_iterable",
			newTraitsValue(vm.Traits{Call: callTrait, Iterate: iterateTrait}),
			"Callable",
		},
		{
			"writer_and_reader",
			newTraitsValue(vm.Traits{Writer: writerTrait, Reader: readerTrait}),
			"Writer",
		},
		{
			"iterable_and_readable",
			newTraitsValue(vm.Traits{Iterate: iterateTrait, Reader: readerTrait}),
			"Iter",
		},
		{"readable", newTraitsValue(vm.Traits{Reader: readerTrait}), "Reader"},
		{"no_traits", newTraitsValue(vm.Traits{}), "Any"},
		{"nil", nil, "Any"},
		{"func", fn, "Callable"},
		{"list", list, "Iter"},
		{"str", vm.NewString("abc"), "Reader"},
		{"int", vm.NewInt(1), "Any"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, vm.NewString(tt.want), callOne(t, "kind", tt.arg))
		})
	}
}

// Any does not take nil, also when it shares its argument with a wide type.
func TestOverloadOnWideTypeAndAny(t *testing.T) {
	callable := newTraitsValue(vm.Traits{Call: callTrait})
	require.Equal(t, vm.NewString("Callable"), callOne(t, "either", callable))
	require.Equal(t, vm.NewString("Any"), callOne(t, "either", vm.NewInt(1)))
	requireInvalidArg(t, "either", nil)
}

// nil goes to the overload that takes it, also when another is tried first.
func TestNilableWideTypeAfterAnotherOverload(t *testing.T) {
	both := newTraitsValue(vm.Traits{Iterate: iterateTrait, Reader: readerTrait})
	readable := newTraitsValue(vm.Traits{Reader: readerTrait})

	require.Equal(t, vm.NewString("Iter"), callOne(t, "source", both))
	require.Equal(t, vm.NewString("Reader"), callOne(t, "source", readable))
	require.Equal(t, vm.NewString("Reader"), callOne(t, "source", nil))
	requireInvalidArg(t, "source", vm.NewInt(1))
}

func TestWideTypeArgument(t *testing.T) {
	callable := newTraitsValue(vm.Traits{Call: callTrait})
	writable := newTraitsValue(vm.Traits{Writer: writerTrait})
	iterable := newTraitsValue(vm.Traits{Iterate: iterateTrait})
	readable := newTraitsValue(vm.Traits{Reader: readerTrait})

	tests := []struct {
		name string
		arg  vm.Value
		want vm.Value
	}{
		// A callable is not converted.
		{"echo_callable", callable, callable},
		{"echo_writer", writable, givenWriter},
		{"echo_iter", iterable, givenIter},
		{"echo_reader", readable, givenReader},
		{"maybe_reader", readable, givenReader},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Same(t, tt.want, callOne(t, tt.name, tt.arg))
			requireInvalidArg(t, tt.name, newTraitsValue(vm.Traits{}))
		})
	}

	for _, name := range []string{
		"echo_callable", "echo_writer", "echo_iter", "echo_reader",
	} {
		t.Run(name+"_nil", func(t *testing.T) {
			requireInvalidArg(t, name, nil)
		})
	}
}

func TestNilableWideTypeArgument(t *testing.T) {
	require.Nil(t, callOne(t, "maybe_reader", nil))
}

// The default nil of a Reader that is not nilable is converted as a value is,
// and a program cannot pass it.
func TestDefaultOfWideType(t *testing.T) {
	reader, ok := callOne(t, "default_reader").(vm.Reader)
	require.True(t, ok)
	n, err := reader.Read(make([]byte, 8))
	require.Equal(t, 0, n)
	require.Equal(t, io.EOF, err)

	requireInvalidArg(t, "default_reader", nil)
}

// The errors of the conversions are returned as they are.
func TestWideTypeConversionError(t *testing.T) {
	want := errors.New("cannot convert")
	value := newTraitsValue(vm.Traits{
		Iterate: func(*vm.VM, vm.Value) (vm.Iterator, error) { return nil, want },
		Reader:  func(*vm.VM, vm.Value) (vm.Reader, error) { return nil, want },
		Writer:  func(*vm.VM, vm.Value) (vm.Writer, error) { return nil, want },
	})

	for _, name := range []string{
		"echo_writer", "echo_iter", "echo_reader", "maybe_reader", "readers",
		"refuse",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := call(t, name, 1, []vm.Value{value})
			require.Same(t, want, err)
		})
	}
}

func TestVariadicWideType(t *testing.T) {
	c1 := newTraitsValue(vm.Traits{Call: callTrait})
	c2 := newTraitsValue(vm.Traits{Call: callTrait})
	readable := newTraitsValue(vm.Traits{Reader: readerTrait})

	elems := func(t *testing.T, name string, args ...vm.Value) []vm.Value {
		t.Helper()
		list, ok := callOne(t, name, args...).(*vm.List)
		require.True(t, ok)
		values := make([]vm.Value, list.Len())
		for i := range values {
			values[i] = list.Get(i)
		}
		return values
	}

	t.Run("none", func(t *testing.T) {
		require.Empty(t, elems(t, "callables"))
		require.Empty(t, elems(t, "readers"))
	})

	t.Run("several", func(t *testing.T) {
		got := elems(t, "callables", c1, c2)
		require.Len(t, got, 2)
		require.Same(t, c1, got[0])
		require.Same(t, c2, got[1])

		got = elems(t, "readers", readable, readable)
		require.Len(t, got, 2)
		require.Same(t, givenReader, got[0])
		require.Same(t, givenReader, got[1])
	})

	t.Run("does_not_fit", func(t *testing.T) {
		requireInvalidArg(t, "callables", c1, vm.NewInt(1))
		requireInvalidArg(t, "callables", nil)
		requireInvalidArg(t, "readers", readable, vm.NewInt(1))
		requireInvalidArg(t, "readers", nil)
	})
}

// The arguments are converted from left to right, and none after one that fails.
func TestWideTypeConversionOrder(t *testing.T) {
	var asked []string
	iterable := func(err error) vm.Value {
		return newTraitsValue(vm.Traits{
			Iterate: func(*vm.VM, vm.Value) (vm.Iterator, error) {
				asked = append(asked, "iterate")
				return givenIter, err
			},
		})
	}
	readable := func(err error) vm.Value {
		return newTraitsValue(vm.Traits{
			Reader: func(*vm.VM, vm.Value) (vm.Reader, error) {
				asked = append(asked, "reader")
				return givenReader, err
			},
		})
	}

	t.Run("both", func(t *testing.T) {
		asked = nil
		callOne(t, "pair", iterable(nil), readable(nil))
		require.Equal(t, []string{"iterate", "reader"}, asked)
	})

	t.Run("first_fails", func(t *testing.T) {
		asked = nil
		want := errors.New("no iterator")
		_, err := call(t, "pair", 1, []vm.Value{iterable(want), readable(nil)})
		require.Same(t, want, err)
		require.Equal(t, []string{"iterate"}, asked)
	})

	t.Run("second_fails", func(t *testing.T) {
		asked = nil
		want := errors.New("no reader")
		_, err := call(t, "pair", 1, []vm.Value{iterable(nil), readable(want)})
		require.Same(t, want, err)
		require.Equal(t, []string{"iterate", "reader"}, asked)
	})

	// No argument is converted before the overload is chosen.
	t.Run("second_does_not_fit", func(t *testing.T) {
		asked = nil
		requireInvalidArg(t, "pair", iterable(nil), vm.NewInt(1))
		require.Empty(t, asked)
	})
}

// The error of a function that returns nothing else comes out, after its
// argument is converted.
func TestWideTypeArgumentOfFuncWithoutResults(t *testing.T) {
	_, err := call(t, "refuse", 0, []vm.Value{vm.NewListWithSlice(nil)})
	require.Same(t, stubtest.ErrRefused, err)
}
