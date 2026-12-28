package float

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/global"
)

//go:generate go run ../../internal/stub/stubgen float.stubgen

func parse0(m *vm.VM, v string) (float64, error) {
	return global.Float0(m, vm.NewString(v))
}
