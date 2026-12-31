package core_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/dcaiafa/bag3l/lib/core"
)

// runPathNative runs fn as a native function called by a program, because only a
// running VM can call a function. fn runs on the goroutine of the VM, so it must
// not fail the test: it records what it saw for the test to check.
func runPathNative(t *testing.T, fn func(m *vm.VM)) {
	t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("nativetest", export.Exports{{
		N: "run",
		T: export.Func,
		F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			fn(m)
			return nil, nil
		},
	}})
	files := fs.NewMem()
	files.Put("main.b3", []byte("import \"nativetest\"\nnativetest.run()\n"))
	c.SetFS(files)

	prog, err := c.Compile("main.b3")
	require.NoError(t, err)
	err = vm.NewVM(prog).Run(nil)
	require.NoError(t, err)
}

// pathTypeFn is a function of a type that returns res and err, and counts its
// calls.
type pathTypeFn struct {
	res   vm.Value
	err   error
	calls int
}

func (f *pathTypeFn) Value() vm.Value {
	return vm.NewNativeFn(
		func(*vm.VM, []vm.Value, int) ([]vm.Value, error) {
			f.calls++
			if f.err != nil {
				return nil, f.err
			}
			return []vm.Value{f.res}, nil
		})
}

// newPathObject returns a value of a new type of a program, whose functions are
// those of traits.
func newPathObject(
	m *vm.VM,
	traits map[string]*pathTypeFn,
) (vm.Value, error) {
	byName := vm.NewMap()
	for name, fn := range traits {
		byName.Put(vm.NewString(name), fn.Value())
	}

	typ, err := vm.NewProgramType("T", byName)
	if err != nil {
		return nil, err
	}

	res, err := m.Call(typ, []vm.Value{nil}, 1)
	if err != nil {
		return nil, err
	}
	return res[0], nil
}

func evalPath(m *vm.VM, path string, v vm.Value) (vm.Value, error) {
	expr, _, err := core.ParsePathExpr(vm.NewString(path))
	if err != nil {
		return nil, err
	}
	return expr.Eval(m, v)
}

func TestPathExprEvalOfBuiltinTypes(t *testing.T) {
	list := vm.NewListWithSlice([]vm.Value{vm.NewInt(1)})
	mp := vm.NewMap()
	mp.Put(vm.NewString("a"), list)

	tests := []struct {
		name string
		path string
		v    vm.Value
		res  vm.Value
	}{
		{"found", ".a[0]", mp, vm.NewInt(1)},
		{"missing_member", ".b.c", mp, nil},
		{"missing_index", ".a[7]", mp, nil},
		{"index_error_of_a_list", ".a.b", mp, nil},
		{"index_error_of_a_str", ".a", vm.NewString("s"), nil},
		{"index_error_of_a_type", ".a", vm.ListType, nil},
		{"no_index", ".a", vm.NewInt(1), nil},
		{"nil", ".a", nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var res vm.Value
			var err error
			runPathNative(t, func(m *vm.VM) {
				res, err = evalPath(m, tt.path, tt.v)
			})
			require.NoError(t, err)
			require.Equal(t, tt.res, res)
		})
	}
}

func TestPathExprEvalOfProgramTypes(t *testing.T) {
	errTrait := errors.New("trait failed")

	tests := []struct {
		name string
		// index and has are the functions of the type, nil for one that it does
		// not have, and indexN and hasN how often the path calls them.
		index  *pathTypeFn
		has    *pathTypeFn
		res    vm.Value
		err    error
		indexN int
		hasN   int
	}{
		{name: "without_index"},
		{name: "index", index: &pathTypeFn{res: vm.True},
			res: vm.True, indexN: 1},
		{name: "index_fails", index: &pathTypeFn{err: errTrait},
			err: errTrait, indexN: 1},
		{name: "index_overflows", index: &pathTypeFn{err: vm.ErrStackOverflow},
			err: vm.ErrStackOverflow, indexN: 1},
		{name: "has", index: &pathTypeFn{res: vm.True},
			has: &pathTypeFn{res: vm.True}, res: vm.True, indexN: 1, hasN: 1},
		{name: "has_not", index: &pathTypeFn{err: errTrait},
			has: &pathTypeFn{res: vm.False}, hasN: 1},
		{name: "has_fails", index: &pathTypeFn{res: vm.True},
			has: &pathTypeFn{err: errTrait}, err: errTrait, hasN: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			traits := make(map[string]*pathTypeFn)
			if tt.index != nil {
				traits["index"] = tt.index
			}
			if tt.has != nil {
				traits["has"] = tt.has
			}

			var res vm.Value
			var setupErr, err error
			runPathNative(t, func(m *vm.VM) {
				var v vm.Value
				v, setupErr = newPathObject(m, traits)
				if setupErr == nil {
					res, err = evalPath(m, ".a", v)
				}
			})
			require.NoError(t, setupErr)
			require.ErrorIs(t, err, tt.err)
			require.Equal(t, tt.res, res)
			if tt.index != nil {
				require.Equal(t, tt.indexN, tt.index.calls)
			}
			if tt.has != nil {
				require.Equal(t, tt.hasN, tt.has.calls)
			}
		})
	}
}

// The rule is about the value that is indexed at each step, and not about the
// one that the path starts from.
func TestPathExprEvalOfMixedValues(t *testing.T) {
	errTrait := errors.New("trait failed")

	var inListRes, ofListRes vm.Value
	var setupErr, inListErr, ofListErr error
	runPathNative(t, func(m *vm.VM) {
		failing, err := newPathObject(m, map[string]*pathTypeFn{
			"index": {err: errTrait},
		})
		if err != nil {
			setupErr = err
			return
		}
		holding, err := newPathObject(m, map[string]*pathTypeFn{
			"index": {res: vm.NewList()},
		})
		if err != nil {
			setupErr = err
			return
		}

		list := vm.NewListWithSlice([]vm.Value{failing})
		inListRes, inListErr = evalPath(m, ".[0].a", list)
		ofListRes, ofListErr = evalPath(m, ".a.b", holding)
	})
	require.NoError(t, setupErr)

	require.ErrorIs(t, inListErr, errTrait)
	require.Nil(t, inListRes)

	require.NoError(t, ofListErr)
	require.Nil(t, ofListRes)
}
