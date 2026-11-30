package math

import (
	gomath "math"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func trunc0(m *vm.VM, v float64) (float64, error) {
	return gomath.Trunc(v), nil
}

func trunc1(m *vm.VM, v int64) (float64, error) {
	return trunc0(m, float64(v))
}
