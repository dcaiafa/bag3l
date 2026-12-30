package csv_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// textValue is a value of a type that has a Str of its own.
type textValue struct {
	typ *vm.Type
}

func newTextValue(str func(m *vm.VM) (string, error)) *textValue {
	typ := vm.NewType("test.Text")
	typ.SetTraits(vm.Traits{
		Str: func(m *vm.VM, _ vm.Value) (string, error) { return str(m) },
	})
	return &textValue{typ: typ}
}

func (v *textValue) String() string { return "<test.Text>" }
func (v *textValue) Type() *vm.Type { return v.typ }

// runValues runs prog, which finds values in the package "values", and returns
// what it wrote to stdout, and the error that it ended with.
func runValues(
	t *testing.T,
	values export.Exports,
	prog string,
) (string, error) {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("values", values)

	files := fs.NewMem()
	files.Put("main.b3", []byte("import \"values\"\n"+prog))
	c.SetFS(files)

	program, err := c.Compile("main.b3")
	require.NoError(t, err)

	out := &strings.Builder{}
	m := vm.NewVM(program)
	libio.SetStdout(m, out)
	err = m.Run(nil)

	return out.String(), err
}

func TestCsvEncodeTextOfType(t *testing.T) {
	v := newTextValue(func(*vm.VM) (string, error) { return "a,b", nil })

	out, err := runValues(t,
		export.Exports{{N: "v", T: export.Value, V: v}},
		`csv.encode([[values.v, 1]])`)
	require.NoError(t, err)
	require.Equal(t, "\"a,b\",1\n", out)
}

// An error of Str is returned as it is, and the iterator of the rows is closed.
func TestCsvEncodeTextError(t *testing.T) {
	errStr := errors.New("no text")
	v := newTextValue(func(*vm.VM) (string, error) { return "", errStr })

	rows := []vm.Value{vm.NewListWithSlice([]vm.Value{v})}
	it := vm.NewIterator(
		func(*vm.VM, []vm.Value, int) ([]vm.Value, error) { return rows, nil },
		nil, 1)

	out, err := runValues(t,
		export.Exports{{N: "it", T: export.Value, V: it}},
		`csv.encode(values.it)`)
	require.ErrorIs(t, err, errStr)
	require.Empty(t, out)
	require.True(t, it.IsClosed())
}

// Str can change the row that is being written: the row is written as it was.
func TestCsvEncodeRowThatChanges(t *testing.T) {
	tests := []struct {
		name   string
		change func(row *vm.List)
	}{
		{"grows", func(row *vm.List) { row.Add(vm.NewInt(3)) }},
		// No builtin makes a list shorter.
		{"shrinks", func(row *vm.List) { *row = *vm.NewList() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := vm.NewList()
			v := newTextValue(func(*vm.VM) (string, error) {
				tt.change(row)
				return "x", nil
			})
			row.Add(v)
			row.Add(vm.NewInt(2))

			out, err := runValues(t,
				export.Exports{{N: "row", T: export.Value, V: row}},
				`csv.encode([values.row])`)
			require.NoError(t, err)
			require.Equal(t, "x,2\n", out)
		})
	}
}
