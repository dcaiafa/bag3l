package tests

import (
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

var rescuerType = vm.NewType("test.Rescuer")

// rescuer is a value whose operations call a function of the program, handle the
// error that it fails with, and give a result of their own.
type rescuer struct {
	fails vm.Value
}

func (r *rescuer) String() string { return "<rescuer>" }
func (r *rescuer) Type() *vm.Type { return rescuerType }

// Rescue returns "rescued" when the function failed, as it should.
func (r *rescuer) Rescue(m *vm.VM) vm.Value {
	_, err := m.Call(r.fails, []vm.Value{vm.NewInt(1), vm.NewInt(2)}, 1)
	if err == nil {
		return vm.NewString("did not fail")
	}
	return vm.NewString("rescued")
}

func init() {
	rescuerType.SetTraits(vm.Traits{
		Call: func(m *vm.VM, v vm.Value, _ []vm.Value, _ int) ([]vm.Value, error) {
			return []vm.Value{v.(*rescuer).Rescue(m)}, nil
		},
		Index: func(m *vm.VM, v, _ vm.Value) (vm.Value, bool, error) {
			return v.(*rescuer).Rescue(m), true, nil
		},
		SetIndex: func(m *vm.VM, v, _, _ vm.Value) error {
			v.(*rescuer).Rescue(m)
			return nil
		},
		Slice: func(m *vm.VM, v, _, _ vm.Value) (vm.Value, error) {
			return v.(*rescuer).Rescue(m), nil
		},
		Iterate: func(m *vm.VM, v vm.Value) (vm.Iterator, error) {
			return vm.MakeIterator(m, vm.NewListWithSlice([]vm.Value{
				v.(*rescuer).Rescue(m),
			}))
		},
		Op: func(m *vm.VM, _ vm.Op, left, _ vm.Value) (vm.Value, error) {
			return left.(*rescuer).Rescue(m), nil
		},
	})
}

// A native that handles an error of a function that it called goes on with the
// operand stack that it had, so the values of the expression around it are where
// they were.
func TestNativeHandlesAnErrorOfACall(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"call", `return ["a", r(), "z"]`, "[a rescued z]"},
		{"binary operator", `return ["a", r + 1, "z"]`, "[a rescued z]"},
		{"unary operator", `return ["a", -r, "z"]`, "[a rescued z]"},
		{"index", `return ["a", r.x, "z"]`, "[a rescued z]"},
		{"slice", `return ["a", r[1:2], "z"]`, "[a rescued z]"},
		{"expansion", `return ["a", r..., "z"]`, "[a rescued z]"},
		{"assignment", `
			var seen = []
			for i in range(3) {
				r.x = i
				list.append(seen, i)
			}
			return seen`, "[0 1 2]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := compiler.New()
			lib.RegisterAll(c)
			c.RegisterBuiltins("test", export.Exports{{
				N: "rescuer",
				T: export.Func,
				F: func(_ *vm.VM, args []vm.Value, _ int) ([]vm.Value, error) {
					return []vm.Value{&rescuer{fails: args[0]}}, nil
				},
			}})
			files := fs.NewMem()
			files.Put("main.b3", []byte(`
				import "list"
				import "test"
				var r = test.rescuer(func(a, b) {
					var c, d = 3, 4
					throw "boom"
				})
				func f() {
					`+tc.body+`
				}
				print("before", f(), "after")
			`))
			c.SetFS(files)
			prog, err := c.Compile("main.b3")
			require.NoError(t, err)

			m := vm.NewVM(prog)
			out := &strings.Builder{}
			libio.SetStdout(m, out)
			require.NoError(t, m.Run(nil))
			require.Equal(t, "before "+tc.want+" after\n", out.String())
		})
	}
}
