package global_test

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// runSubO is like btesting.RunSubO but normalizes trailing whitespace per line
// before comparing. This is needed for functions like print_table whose
// tabwriter output includes trailing spaces.
func runSubO(t *testing.T, name string, prog string, expectedOutput string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		output := btesting.Run(t, prog)
		expected := normalizeOutput(expectedOutput)
		actual := normalizeOutput(output)
		if actual != expected {
			t.Fatalf("Expected output:\n%v\nActual:\n%v", expected, actual)
		}
	})
}

var trailingSpaceRe = regexp.MustCompile(`(?m)(^\s+)|(\s+$)`)

func normalizeOutput(v string) string {
	return trailingSpaceRe.ReplaceAllString(v, "")
}

// runSubLog is like btesting.RunSubO but compares what the program writes to
// stdout and to stderr together, in the order it writes it. It is for the
// functions that log to stderr, such as probe.
func runSubLog(t *testing.T, name string, prog string, expectedOutput string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		out := &strings.Builder{}
		m := vm.NewVM(btesting.CompileSource(t, prog))
		libio.SetStdout(m, out)
		libio.SetStderr(m, out)
		err := m.Run(nil)
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}
		expected := strings.Trim(expectedOutput, "\r\n\t ")
		actual := strings.Trim(out.String(), "\r\n\t ")
		if actual != expected {
			t.Fatalf("Expected output:\n%v\nActual:\n%v", expected, actual)
		}
	})
}

// testValue is a value of a type that a test makes, to give it the operations
// that the test chooses.
type testValue struct {
	typ *vm.Type

	// rank is for the operations that have to tell two values apart.
	rank int
}

func newTestValue(traits vm.Traits) *testValue {
	typ := vm.NewType("test.Value")
	typ.SetTraits(traits)
	return &testValue{typ: typ}
}

func (v *testValue) String() string { return "<test.Value>" }
func (v *testValue) Type() *vm.Type { return v.typ }

// newTestIter returns an iterator over values, which a test can ask whether it
// was closed.
func newTestIter(values ...vm.Value) vm.Iterator {
	next := func(*vm.VM, []vm.Value, int) ([]vm.Value, error) {
		if len(values) == 0 {
			return nil, nil
		}
		v := values[0]
		values = values[1:]
		return []vm.Value{v}, nil
	}
	return vm.NewIterator(next, nil, 1)
}

// testFunc returns a function of one result that runs fn.
func testFunc(fn func(m *vm.VM, args []vm.Value) (vm.Value, error)) vm.Value {
	return vm.NewNativeFn(
		func(m *vm.VM, args []vm.Value, _ int) ([]vm.Value, error) {
			res, err := fn(m, args)
			if err != nil {
				return nil, err
			}
			return []vm.Value{res}, nil
		})
}

// runValues runs prog, which finds values in the package "values". It returns
// what prog wrote to stdout and to stderr, together and in order, and the error
// that it ended with.
func runValues(
	t *testing.T,
	values map[string]vm.Value,
	prog string,
) (string, error) {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)

	var exports export.Exports
	for _, name := range slices.Sorted(maps.Keys(values)) {
		exports = append(exports,
			export.Export{N: name, T: export.Value, V: values[name]})
	}
	c.RegisterBuiltins("values", exports)

	files := fs.NewMem()
	files.Put("main.b3", []byte("import \"values\"\n"+prog))
	c.SetFS(files)

	program, err := c.Compile("main.b3")
	require.NoError(t, err)

	out := &strings.Builder{}
	m := vm.NewVM(program)
	libio.SetStdout(m, out)
	libio.SetStderr(m, out)
	err = m.Run(nil)

	return out.String(), err
}
