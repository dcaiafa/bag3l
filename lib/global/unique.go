package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func unique0(m *vm.VM, iter vm.Iterator, keyExpr vm.Value) (_ *vm.List, err error) {
	iter = stub.IterOrEmpty(m, iter)
	defer core.CloseIter(m, iter, &err)

	var keyFn *core.PathExpr
	if keyExpr != nil {
		keyFn, err = core.ParseUnqualifiedPathExpr(keyExpr)
		if err != nil {
			return nil, err
		}
	}

	set := make(map[vm.Value]vm.Value)

	for {
		v, err := m.IterNext(iter, 1)
		if err != nil {
			return nil, err
		}
		if v == nil {
			break
		}
		key := v[0]
		if keyFn != nil {
			key, err = keyFn.Eval(m, v[0])
			if err != nil {
				return nil, err
			}
		}

		set[key] = v[0]
	}

	arr := vm.NewListWithSlice(make([]vm.Value, 0, len(set)))
	for _, v := range set {
		arr.Add(v)
	}

	return arr, nil
}
