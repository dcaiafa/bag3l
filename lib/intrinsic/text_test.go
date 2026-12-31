package intrinsic_test

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// textValue is a value of a type that has a Str of its own.
type textValue struct {
	typ *vm.Type
}

// newTextValue returns a value whose Str gives text and err.
func newTextValue(text string, err error) *textValue {
	typ := vm.NewType("test.Text")
	typ.SetTraits(vm.Traits{
		Str: func(*vm.VM, vm.Value) (string, error) { return text, err },
	})
	return &textValue{typ: typ}
}

func (v *textValue) String() string { return "<test.Text>" }
func (v *textValue) Type() *vm.Type { return v.typ }

// $concat and $format write the text that the Str of a type gives, and return
// its error as it is.
func TestTextOfType(t *testing.T) {
	errStr := errors.New("no text")

	natives := []struct {
		name string
		args func(v vm.Value) []vm.Value
		want string
	}{
		{"concat", func(v vm.Value) []vm.Value {
			return []vm.Value{vm.NewString("a "), v}
		}, "a text"},
		{"format", func(v vm.Value) []vm.Value {
			return []vm.Value{v, vm.NewString("%6s")}
		}, "  text"},
	}

	for _, n := range natives {
		t.Run(n.name, func(t *testing.T) {
			res, err := call(t, n.name, n.args(newTextValue("text", nil))...)
			require.NoError(t, err)
			require.Equal(t, []vm.Value{vm.NewString(n.want)}, res)

			_, err = call(t, n.name, n.args(newTextValue("", errStr))...)
			require.ErrorIs(t, err, errStr)
		})
	}
}
