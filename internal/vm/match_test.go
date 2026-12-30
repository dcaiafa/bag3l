package vm_test

import (
	"regexp"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// OpMatch is == with two additions: a type pattern matches the values that are of
// the type, and a regex pattern matches a string that it finds a match in.
func TestEvalOpMatch(t *testing.T) {
	regex := func(expr string) *vm.Regex {
		return vm.NewRegex(regexp.MustCompile(expr))
	}
	list := func() *vm.List {
		return vm.NewListWithSlice([]vm.Value{vm.NewInt(1), vm.NewInt(2)})
	}
	sameRegex := regex(`a`)
	sameList := list()
	parent := vm.NewErrorType("parent", "a parent", nil)
	child := vm.NewErrorType("child", "a child", parent)

	tests := []struct {
		name    string
		value   vm.Value
		pattern vm.Value
		want    bool
	}{
		{"int and equal float", vm.NewInt(1), vm.NewFloat(1.0), true},
		{"int and string", vm.NewInt(1), vm.NewString("1"), false},
		{"nil and nil", nil, nil, true},
		{"nil and int", nil, vm.NewInt(1), false},
		{"int and nil", vm.NewInt(1), nil, false},
		{"anchored regex", vm.NewString("v12"), regex(`^v\d+$`), true},
		{"anchored regex and longer string", vm.NewString("x v12"), regex(`^v\d+$`), false},
		{"unanchored regex", vm.NewString("x v12"), regex(`v\d+`), true},
		{"int and regex", vm.NewInt(12), regex(`\d+`), false},
		{"nil and regex", nil, regex(`a`), false},
		{"regex and itself", sameRegex, sameRegex, true},
		{"regex and another of the same text", regex(`a`), regex(`a`), false},
		{"list and itself", sameList, sameList, true},
		{"list and another with equal elements", list(), list(), false},
		{"list and int", list(), vm.NewInt(1), false},
		{"value of the type", vm.NewInt(1), vm.IntType, true},
		{"error of a descendant", vm.NewError(child, "", nil), parent, true},
		{"error of a parent", vm.NewError(parent, "", nil), child, false},
		{"value with the capability", list(), vm.IterableType, true},
		{"value without the capability", vm.NewInt(1), vm.IterableType, false},
		{"type and itself", vm.IntType, vm.IntType, true},
		{"type and the type of types", vm.IntType, vm.TypeType, true},
		{"type and another type", vm.IntType, vm.StrType, false},
		{"value of another type", vm.NewInt(1), vm.FloatType, false},
		{"nil and Nil", nil, vm.NilType, true},
		{"nil and Int", nil, vm.IntType, false},
		{"type and a value of it", vm.IntType, vm.NewInt(1), false},
	}
	var m *vm.VM
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := m.EvalOp(vm.OpMatch, tc.value, tc.pattern)
			require.NoError(t, err)
			require.Equal(t, vm.NewBool(tc.want), res)
		})
	}
}

// An operator that EvalOp does not know is not taken for another one.
func TestEvalOpUnknown(t *testing.T) {
	var m *vm.VM
	_, err := m.EvalOp(vm.OpIs+1, vm.NewInt(1), vm.NewInt(1))
	require.EqualError(t, err, "operation not supported between Int and Int")
}
