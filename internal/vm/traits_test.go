package vm_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// traitsTestStream is a reader and a writer of the type that it is given, which
// records how often it is closed and fails to with closeErr.
type traitsTestStream struct {
	io.Reader
	strings.Builder
	typ      *vm.Type
	closed   int
	closeErr error
}

func (s *traitsTestStream) String() string { return "<stream>" }
func (s *traitsTestStream) Type() *vm.Type { return s.typ }

func (s *traitsTestStream) Close() error {
	s.closed++
	return s.closeErr
}

func traitsTestNames(tr vm.Traits) []string {
	var names []string
	v := reflect.ValueOf(tr)
	for i := range v.NumField() {
		if !v.Field(i).IsZero() {
			names = append(names, v.Type().Field(i).Name)
		}
	}
	return names
}

// traitsTestValues returns a value of each type of vm, by the name of the type.
func traitsTestValues() map[string]vm.Value {
	var ref vm.Value
	return map[string]vm.Value{
		"Nil":    nil,
		"Bool":   vm.True,
		"Int":    vm.NewInt(1),
		"Float":  vm.NewFloat(1),
		"Str":    vm.NewString("1"),
		"List":   vm.NewList(),
		"Map":    vm.NewMap(),
		"Regex":  vm.NewRegex(regexp.MustCompile("1")),
		"Func":   vm.NewNativeFn(nil),
		"Type":   vm.IntType,
		"Iter":   vm.NewIterator(nil, nil, 1),
		"Reader": vm.NewString("1").MakeReader(),
		"Writer": &traitsTestStream{typ: vm.WriterType},
		"error":  vm.NewError(vm.NewErrorType("", "t", nil), "", nil),
		"fault":  &vm.RuntimeError{Err: errors.New("x")},
		"ref":    vm.NewValueRef(&ref),
	}
}

func TestSetTraitsTwice(t *testing.T) {
	typ := vm.NewType("test.Twice")
	typ.SetTraits(vm.Traits{})

	require.PanicsWithValue(t, "vm: type test.Twice has traits already", func() {
		typ.SetTraits(vm.Traits{})
	})
	require.PanicsWithValue(t, "vm: type Int has traits already", func() {
		vm.IntType.SetTraits(vm.Traits{})
	})
	require.Panics(t, func() {
		vm.NewErrorType("", "t", nil).SetTraits(vm.Traits{})
	})
}

func TestTraitsOfTypes(t *testing.T) {
	values := traitsTestValues()
	number := []string{"Op"}
	errorNames := []string{"Index"}

	types := []struct {
		name string
		typ  *vm.Type
		want []string
	}{
		{"Nil", vm.NilType, nil},
		{"Bool", vm.BoolType, []string{"Op"}},
		{"Int", vm.IntType, number},
		{"Float", vm.FloatType, number},
		{"Str", vm.StrType, []string{"Index", "Slice", "Len", "Reader", "Op"}},
		{"List", vm.ListType, []string{"Str", "Index", "SetIndex", "Slice", "Len", "Iterate"}},
		{"Map", vm.MapType, []string{"Str", "Index", "SetIndex", "Len", "Has", "Iterate"}},
		{"Regex", vm.RegexType, nil},
		{"Func", vm.FuncType, []string{"Call"}},
		{"Type", vm.TypeType, []string{"Index", "Call"}},
		{"Iter", vm.IterType, []string{"Iterate", "Close"}},
		{"Reader", vm.ReaderType, []string{"Reader", "IsReader", "Close"}},
		{"Writer", vm.WriterType, []string{"Writer", "Call", "Close"}},
		{"Iterable", vm.IterableType, nil},
		{"Callable", vm.CallableType, nil},
		{"error.Error", vm.RootErrorType, errorNames},
		{"error", values["error"].Type(), errorNames},
		{"fault", values["fault"].Type(), errorNames},
		{"ref", values["ref"].Type(), nil},
	}

	for _, typ := range types {
		t.Run(typ.name, func(t *testing.T) {
			require.ElementsMatch(t, typ.want, traitsTestNames(typ.typ.Traits()))
		})
	}
}

func TestTraitsPredicates(t *testing.T) {
	require.False(t, vm.IsCallable(nil))
	require.False(t, vm.IsIterable(nil))
	require.False(t, vm.IsReadable(nil))
	require.False(t, vm.IsWritable(nil))
	require.False(t, vm.IsIndexable(nil))

	for name, value := range traitsTestValues() {
		t.Run(name, func(t *testing.T) {
			names := traitsTestNames(vm.TypeOf(value).Traits())
			require.Equal(t, slices.Contains(names, "Call"), vm.IsCallable(value))
			require.Equal(t, slices.Contains(names, "Iterate"), vm.IsIterable(value))
			require.Equal(t, slices.Contains(names, "Reader"), vm.IsReadable(value))
			require.Equal(t, slices.Contains(names, "Writer"), vm.IsWritable(value))
			require.Equal(t, slices.Contains(names, "Index"), vm.IsIndexable(value))
		})
	}
}

func TestNumberOp(t *testing.T) {
	i7, i2 := vm.NewInt(7), vm.NewInt(2)
	f7, f2 := vm.NewFloat(7), vm.NewFloat(2)

	arithmetic := []struct {
		op      vm.Op
		ofInts  vm.Value
		ofFloat vm.Value // nil: Float does not have the operator
	}{
		{vm.OpAdd, vm.NewInt(9), vm.NewFloat(9)},
		{vm.OpSub, vm.NewInt(5), vm.NewFloat(5)},
		{vm.OpMult, vm.NewInt(14), vm.NewFloat(14)},
		{vm.OpDiv, vm.NewInt(3), vm.NewFloat(3.5)},
		{vm.OpMod, vm.NewInt(1), nil},
		{vm.OpLT, vm.False, vm.False},
		{vm.OpLE, vm.False, vm.False},
		{vm.OpGT, vm.True, vm.True},
		{vm.OpGE, vm.True, vm.True},
		{vm.OpEq, vm.False, vm.False},
		{vm.OpNE, vm.True, vm.True},
	}

	pairs := []struct {
		left, right vm.Value
		isFloat     bool
	}{
		{i7, i2, false},
		{i7, f2, true},
		{f7, i2, true},
		{f7, f2, true},
	}

	for _, typ := range []*vm.Type{vm.IntType, vm.FloatType} {
		op := typ.Traits().Op

		for _, pair := range pairs {
			for _, c := range arithmetic {
				name := fmt.Sprintf("%v/%v_%v_%v", typ, pair.left.Type(), c.op, pair.right.Type())
				t.Run(name, func(t *testing.T) {
					want := c.ofInts
					if pair.isFloat {
						want = c.ofFloat
					}
					got, err := op(nil, c.op, pair.left, pair.right)
					if want == nil {
						require.True(t, err == vm.ErrOperationNotSupported, err)
						return
					}
					require.NoError(t, err)
					require.Equal(t, want, got)
				})
			}
		}

		got, err := op(nil, vm.OpUMinus, i7, nil)
		require.NoError(t, err)
		require.Equal(t, vm.NewInt(-7), got)

		got, err = op(nil, vm.OpUMinus, f7, nil)
		require.NoError(t, err)
		require.Equal(t, vm.NewFloat(-7), got)

		for _, divisor := range []vm.Value{vm.NewInt(0), vm.NewFloat(0)} {
			_, err = op(nil, vm.OpDiv, i7, divisor)
			require.Equal(t, vm.ErrDivideByZero, err)
		}
		_, err = op(nil, vm.OpMod, i7, vm.NewInt(0))
		require.Equal(t, vm.ErrDivideByZero, err)

		for _, unsupported := range []vm.Op{vm.OpUMinus, vm.OpMatch, vm.OpIs} {
			_, err = op(nil, unsupported, i7, i2)
			require.True(t, err == vm.ErrOperationNotSupported, err)
		}
	}
}

func TestBoolAndStrOp(t *testing.T) {
	a, b := vm.NewString("a"), vm.NewString("b")

	cases := []struct {
		typ         *vm.Type
		op          vm.Op
		left, right vm.Value
		want        vm.Value // nil: the type does not have the operator
	}{
		{vm.BoolType, vm.OpEq, vm.True, vm.True, vm.True},
		{vm.BoolType, vm.OpEq, vm.True, vm.False, vm.False},
		{vm.BoolType, vm.OpNE, vm.True, vm.False, vm.True},
		{vm.BoolType, vm.OpAdd, vm.True, vm.False, nil},
		{vm.BoolType, vm.OpLT, vm.True, vm.False, nil},
		{vm.BoolType, vm.OpUMinus, vm.True, nil, nil},
		{vm.StrType, vm.OpAdd, a, b, vm.NewString("ab")},
		{vm.StrType, vm.OpLT, a, b, vm.True},
		{vm.StrType, vm.OpLE, a, b, vm.True},
		{vm.StrType, vm.OpGT, a, b, vm.False},
		{vm.StrType, vm.OpGE, a, b, vm.False},
		{vm.StrType, vm.OpEq, a, b, vm.False},
		{vm.StrType, vm.OpNE, a, b, vm.True},
		{vm.StrType, vm.OpSub, a, b, nil},
		{vm.StrType, vm.OpUMinus, a, nil, nil},
	}

	for _, c := range cases {
		t.Run(fmt.Sprintf("%v_%v", c.typ, c.op), func(t *testing.T) {
			got, err := c.typ.Traits().Op(nil, c.op, c.left, c.right)
			if c.want == nil {
				require.True(t, err == vm.ErrOperationNotSupported, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, c.want, got)
		})
	}
}

func TestOpRefusesOtherTypes(t *testing.T) {
	values := traitsTestValues()

	ops := []struct {
		typ   *vm.Type
		takes []string // the names of the values that the Op takes
	}{
		{vm.BoolType, []string{"Bool"}},
		{vm.IntType, []string{"Int", "Float"}},
		{vm.FloatType, []string{"Int", "Float"}},
		{vm.StrType, []string{"Str"}},
	}

	for _, c := range ops {
		op := c.typ.Traits().Op
		isNumber := c.typ == vm.IntType || c.typ == vm.FloatType

		for _, ownName := range c.takes {
			own := values[ownName]
			for otherName, other := range values {
				if slices.Contains(c.takes, otherName) {
					continue
				}
				for code := vm.OpUMinus; code <= vm.OpIs; code++ {
					name := fmt.Sprintf("%v/%v_%v_%v", c.typ, ownName, code, otherName)
					t.Run(name, func(t *testing.T) {
						_, err := op(nil, code, other, own)
						require.True(t, err == vm.ErrOperationNotSupported, err)

						// The negation of a number, which has a nil right.
						if isNumber && code == vm.OpUMinus && other == nil {
							return
						}
						_, err = op(nil, code, own, other)
						require.True(t, err == vm.ErrOperationNotSupported, err)
					})
				}
			}
		}
	}
}

func TestContainerTraits(t *testing.T) {
	list := vm.NewListWithSlice([]vm.Value{vm.NewInt(1), vm.NewInt(2)})
	dict := vm.NewMap()
	dict.Put(vm.NewString("a"), vm.NewInt(1))
	str := vm.NewString("ab")

	cases := []struct {
		v        vm.Value
		text     string // "": the type has no Str
		key      vm.Value
		atKey    vm.Value
		wantLen  int
		iterates bool
	}{
		{list, "[1 2]", vm.NewInt(1), vm.NewInt(2), 2, true},
		{dict, "{a: 1}", vm.NewString("a"), vm.NewInt(1), 1, true},
		{str, "", vm.NewInt(1), vm.NewInt('b'), 2, false},
	}

	for _, c := range cases {
		t.Run(vm.TypeName(c.v), func(t *testing.T) {
			tr := c.v.Type().Traits()

			if c.text != "" {
				text, err := tr.Str(nil, c.v)
				require.NoError(t, err)
				require.Equal(t, c.text, text)
			}

			got, ok, err := tr.Index(nil, c.v, c.key)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, c.atKey, got)

			n, err := tr.Len(nil, c.v)
			require.NoError(t, err)
			require.Equal(t, c.wantLen, n)

			if c.iterates {
				iter, err := tr.Iterate(nil, c.v)
				require.NoError(t, err)
				require.False(t, iter.IsClosed())
			}
		})
	}

	listTraits := vm.ListType.Traits()
	require.NoError(t, listTraits.SetIndex(nil, list, vm.NewInt(0), vm.NewInt(3)))
	require.Equal(t, vm.NewInt(3), list.Get(0))

	mapTraits := vm.MapType.Traits()
	require.NoError(t, mapTraits.SetIndex(nil, dict, vm.NewString("b"), vm.NewInt(2)))
	has, err := mapTraits.Has(nil, dict, vm.NewString("b"))
	require.NoError(t, err)
	require.True(t, has)
	has, err = mapTraits.Has(nil, dict, vm.NewString("c"))
	require.NoError(t, err)
	require.False(t, has)

	tail, err := listTraits.Slice(nil, list, vm.NewInt(1), nil)
	require.NoError(t, err)
	require.Equal(t, "[2]", tail.String())

	tail, err = vm.StrType.Traits().Slice(nil, str, vm.NewInt(1), nil)
	require.NoError(t, err)
	require.Equal(t, vm.NewString("b"), tail)

	reader, err := vm.StrType.Traits().Reader(nil, str)
	require.NoError(t, err)
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "ab", string(data))
}

func TestTypeAndErrorTraits(t *testing.T) {
	errType := vm.NewErrorType("", "the type", nil)

	got, ok, err := vm.TypeType.Traits().Index(nil, errType, vm.NewString("description"))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, vm.NewString("the type"), got)

	made, err := vm.TypeType.Traits().Call(nil, errType, []vm.Value{vm.NewString("detail")}, 1)
	require.NoError(t, err)
	require.Len(t, made, 1)

	got, ok, err = errType.Traits().Index(nil, made[0], vm.NewString("message"))
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, vm.NewString("the type: detail"), got)
}

func TestStreamTraits(t *testing.T) {
	iter := vm.NewIterator(nil, nil, 1)
	same, err := vm.IterType.Traits().Iterate(nil, iter)
	require.NoError(t, err)
	require.Same(t, iter, same)
	require.NoError(t, vm.IterType.Traits().Close(nil, iter))
	require.True(t, iter.IsClosed())

	stream := &traitsTestStream{typ: vm.ReaderType}
	reader, err := vm.ReaderType.Traits().Reader(nil, stream)
	require.NoError(t, err)
	require.Same(t, stream, reader)

	for _, typ := range []*vm.Type{vm.ReaderType, vm.WriterType} {
		closeValue := typ.Traits().Close

		closer := &traitsTestStream{typ: typ}
		require.NoError(t, closeValue(nil, closer))
		require.Equal(t, 1, closer.closed)

		closed := &traitsTestStream{typ: typ, closeErr: fmt.Errorf("close: %w", os.ErrClosed)}
		require.NoError(t, closeValue(nil, closed))

		errClose := errors.New("close failed")
		failing := &traitsTestStream{typ: typ, closeErr: errClose}
		require.Equal(t, errClose, closeValue(nil, failing))

		require.NoError(t, closeValue(nil, vm.NewString("no Close").MakeReader()))
	}
}

func TestWriter(t *testing.T) {
	stream := &traitsTestStream{typ: vm.WriterType}

	writer, err := vm.MakeWriter(nil, stream)
	require.NoError(t, err)
	require.Same(t, stream, writer)

	for _, c := range []struct {
		v    vm.Value
		want string
	}{
		{nil, `type "Nil" is not writable`},
		{vm.NewInt(1), `type "Int" is not writable`},
	} {
		_, err = vm.MakeWriter(nil, c.v)
		require.EqualError(t, err, c.want)
		require.ErrorIs(t, err, vm.ErrIsNotWritable)
		require.True(t, vm.IsFault(err))
	}

	source := &traitsTestStream{typ: vm.ReaderType, Reader: strings.NewReader("abc")}
	rets, err := vm.WriterType.Traits().Call(nil, stream, []vm.Value{source}, 1)
	require.NoError(t, err)
	require.Equal(t, []vm.Value{vm.NewInt(3)}, rets)
	require.Equal(t, "abc", stream.Builder.String())
	require.Equal(t, 1, source.closed)

	rets, err = vm.CallWriter(nil, stream, []vm.Value{nil})
	require.NoError(t, err)
	require.Equal(t, []vm.Value{vm.NewInt(0)}, rets)

	for _, args := range [][]vm.Value{nil, {nil, nil}, {vm.NewInt(1)}} {
		_, err = vm.CallWriter(nil, stream, args)
		require.Equal(t, vm.ErrWriterCallUsage, err)
	}
}

func TestCallWriterReturnsTheErrorOfMakeReader(t *testing.T) {
	typ := vm.NewType("test.Unreadable")
	typ.SetTraits(vm.Traits{
		Reader: func(*vm.VM, vm.Value) (vm.Reader, error) {
			return nil, errors.New("no reader")
		},
	})
	source := &traitsTestStream{typ: typ}
	// The value is wrapped so that it is not a reader of Go: only its table makes
	// it readable.
	value := struct{ vm.Value }{source}

	_, want := vm.MakeReader(nil, value)
	require.Error(t, want)

	_, err := vm.CallWriter(nil, io.Discard, []vm.Value{value})
	require.Equal(t, want, err)
}
