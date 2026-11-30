package global

import (
	"math/rand"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func shuffle0(m *vm.VM, v vm.Value) (*vm.List, error) {
	arr, err := core.ListFromIter(m, v)
	if err != nil {
		return nil, err
	}

	rand.Shuffle(arr.Len(), func(i, j int) {
		t := arr.Get(i)
		arr.Put(i, arr.Get(j))
		arr.Put(j, t)
	})

	return arr, nil
}
