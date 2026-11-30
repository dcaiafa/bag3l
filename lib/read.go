package lib

import (
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func read(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	var err error

	if len(args) > 2 {
		return nil, errTooManyArgs
	}

	reader, err := getReaderArg(m, args, 0)
	if err != nil {
		return nil, err
	}

	count := int64(-1)

	if len(args) == 2 {
		count, err = getIntArg(args, 1)
		if err != nil {
			return nil, err
		}
	}

	s, err := core.ReadString(reader, count)
	if err != nil {
		return nil, err
	}

	return []vm.Value{vm.NewString(s)}, nil
}
