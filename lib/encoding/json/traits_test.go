package json_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/encoding/json"
	"github.com/stretchr/testify/require"
)

// textValue is a value of a type that has a Str of its own.
type textValue struct {
	typ *vm.Type
}

func newTextValue(str func() (string, error)) *textValue {
	typ := vm.NewType("test.Text")
	typ.SetTraits(vm.Traits{
		Str: func(*vm.VM, vm.Value) (string, error) { return str() },
	})
	return &textValue{typ: typ}
}

func (v *textValue) String() string { return "<test.Text>" }
func (v *textValue) Type() *vm.Type { return v.typ }

// encode calls the builtin that Exports has as name with v.
func encode(t *testing.T, name string, v vm.Value) ([]vm.Value, error) {
	t.Helper()
	i := slices.IndexFunc(json.Exports, func(e export.Export) bool {
		return e.N == name
	})
	require.GreaterOrEqual(t, i, 0)
	return json.Exports[i].F(nil, []vm.Value{v}, 1)
}

// A value that has no JSON form of its own is written as the string of the text
// that the Str of its type gives. An error of Str is returned as it is, however
// deep the value is.
func TestJsonEncodeTextOfType(t *testing.T) {
	errStr := errors.New("no text")

	good := newTextValue(func() (string, error) { return `a "text"`, nil })
	bad := newTextValue(func() (string, error) { return "", errStr })

	wrap := func(v vm.Value) vm.Value {
		m := vm.NewMap()
		m.Put(vm.NewString("k"), vm.NewListWithSlice([]vm.Value{v}))
		return m
	}

	for _, name := range []string{"encode", "pretty"} {
		t.Run(name, func(t *testing.T) {
			res, err := encode(t, name, good)
			require.NoError(t, err)
			require.Equal(t, []vm.Value{vm.NewString(`"a \"text\""`)}, res)

			_, err = encode(t, name, bad)
			require.Equal(t, errStr, err)

			_, err = encode(t, name, wrap(bad))
			require.Equal(t, errStr, err)
		})
	}
}

// Str can delete the entry of the map that is being written.
func TestJsonEncodeMapThatChanges(t *testing.T) {
	m := vm.NewMap()
	v := newTextValue(func() (string, error) {
		m.Delete(vm.NewString("a"))
		return "x", nil
	})
	m.Put(vm.NewString("a"), v)
	m.Put(vm.NewString("b"), vm.NewInt(2))

	res, err := json.ToJSON(nil, m, "", "")
	require.NoError(t, err)
	require.Equal(t, `{"a":"x","b":2}`, string(res))
	require.Equal(t, `{b: 2}`, m.String())
}
