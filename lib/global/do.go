package global

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func do0(m *vm.VM, iter vm.Iterator, fn vm.Callable) (err error) {
	defer core.CloseIter(m, iter, &err)

	for {
		var v []vm.Value
		v, err = m.IterNext(iter, iter.IterNRet())
		if err != nil {
			return err
		}
		if v == nil {
			return nil
		}
		_, err = m.Call(fn, v, 0)
		if err != nil {
			return err
		}
	}
}
