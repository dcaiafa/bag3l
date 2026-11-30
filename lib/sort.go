package lib

import (
	"math/rand"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func shuffle(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	if len(args) < 1 {
		return nil, errNotEnoughArgs
	}

	arr, err := core.ListFromIter(m, args[0])
	if err != nil {
		return nil, err
	}

	rand.Shuffle(arr.Len(), func(i, j int) {
		t := arr.Get(i)
		arr.Put(i, arr.Get(j))
		arr.Put(j, t)
	})

	return []vm.Value{arr}, nil
}
