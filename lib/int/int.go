package int

import (
	"fmt"
	"strconv"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/global"
)

//go:generate go run ../../internal/stub/stubgen int.stubgen

// parse0 parses v as an integer in the given base, as strconv.ParseInt does. A v
// that is not one is an error.Parse. An invalid base is a mistake of the caller,
// not a property of v, so it is checked first and stays a plain error, the same
// one that strconv.ParseInt would return.
func parse0(m *vm.VM, v string, base int64) (int64, error) {
	if base != 0 && (base < 2 || base > 36) {
		return 0, &strconv.NumError{
			Func: "ParseInt",
			Num:  v,
			Err:  fmt.Errorf("invalid base %d", base),
		}
	}

	n, err := strconv.ParseInt(v, int(base), 64)
	if err != nil {
		return 0, core.ParseError(err)
	}
	return n, nil
}

func into0(m *vm.VM, v vm.Value) (int64, error) {
	return global.Int0(m, v)
}
