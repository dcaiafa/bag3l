package global

import (
	cryptosha1 "crypto/sha1"
	"io"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func sha10(m *vm.VM, r vm.Reader) (_ string, err error) {
	r = stub.ReaderOrEmpty(m, r)
	defer func() {
		err = vm.CloseMadeReader(m.GetArg(0), r, err)
	}()

	h := cryptosha1.New()
	_, err = io.Copy(h, r)
	if err != nil {
		return "", err
	}

	return string(h.Sum(nil)), nil
}
