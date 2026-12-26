package vm_test

import (
	"regexp"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// OpMatch is == with one addition: a regex pattern matches a string that it
// finds a match in (specs/match.md, section 4.3).
func TestEvalOpMatch(t *testing.T) {
	regex := func(expr string) *vm.Regex {
		return vm.NewRegex(regexp.MustCompile(expr))
	}
	list := func() *vm.List {
		return vm.NewListWithSlice([]vm.Value{vm.NewInt(1), vm.NewInt(2)})
	}
	sameRegex := regex(`a`)
	sameList := list()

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
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := vm.EvalOp(vm.OpMatch, tc.value, tc.pattern)
			require.NoError(t, err)
			require.Equal(t, vm.NewBool(tc.want), res)
		})
	}
}
