package global

import (
	"fmt"
	"io"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func discard0(m *vm.VM, v vm.Value) error {
	switch {
	case vm.IsIterable(v):
		iter, err := vm.MakeIterator(m, v)
		if err != nil {
			return err
		}
		for {
			r, err := m.IterNext(iter, 1)
			if err != nil {
				return err
			}
			if r == nil {
				return nil
			}
		}

	case vm.IsReadable(v):
		reader, err := vm.MakeReader(m, v)
		if err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, reader)
		// A v that is a reader itself stays open when it cannot be read. A reader
		// that was made from v has no other owner, so it is closed in any case.
		if err != nil && vm.TypeOf(v).Traits().IsReader {
			return err
		}
		return vm.CleanupError(err, core.CloseReader(reader))

	default:
		return fmt.Errorf(
			"arg #1 %v is not Reader or Iter",
			vm.TypeName(v))
	}
}
