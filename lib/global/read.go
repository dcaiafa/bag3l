package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func read0(m *vm.VM, r vm.Reader, n int64) (string, error) {
	r = stub.ReaderOrEmpty(m, r)

	s, err := core.ReadString(r, n)
	// ReadString closes r itself when n is negative.
	if n >= 0 {
		err = vm.CloseMadeReader(m.GetArg(0), r, err)
	}
	if err != nil {
		return "", err
	}
	return s, nil
}
