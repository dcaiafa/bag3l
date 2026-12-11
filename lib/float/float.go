package float

import (
	"strconv"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen float.stubgen

func parse0(m *vm.VM, v string) (float64, error) {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, core.ParseError(err)
	}
	return f, nil
}
