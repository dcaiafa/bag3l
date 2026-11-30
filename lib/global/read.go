package global

import (
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func read0(m *vm.VM, r vm.Reader, n int64) (string, error) {
	r = stub.ReaderOrEmpty(m, r)

	return core.ReadString(r, n)
}
