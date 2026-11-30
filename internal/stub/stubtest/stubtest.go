// Package stubtest is a real stubgen package that exists to test the
// generator. Its declarations in stubtest.stubgen exercise generator features,
// its implementations are trivial, and stubtest_test.go calls the generated
// wrappers through Exports with hand-built arguments.
package stubtest

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

//go:generate go run ../stubgen stubtest.stubgen

func type0(m *vm.VM, v vm.Value) (string, error) {
	return vm.TypeName(v), nil
}

func upper0(m *vm.VM, s string) (string, error) {
	return strings.ToUpper(s), nil
}
