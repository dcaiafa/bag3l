package crypto

//go:generate go run ../../internal/stub/stubgen crypto.stubgen

import (
	"crypto/rand"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func generate_secret0(m *vm.VM, size int64, charset string) (string, error) {
	// make panics on a negative size. It is a wrong argument, like the ones
	// that a stub rejects: non-recoverable, so a try does not catch it.
	if size < 0 {
		return "", vm.MakeNonRecoverableError(
			fmt.Errorf("crypto.generate_secret: size cannot be negative: %d", size))
	}

	buf := make([]byte, size)
	_, err := rand.Read(buf)
	if err != nil {
		return "", err
	}

	if len(charset) > 0 {
		if len(charset) > 256 {
			return "", fmt.Errorf("charset cannot be larger than 256")
		}

		for i := range buf {
			buf[i] = charset[int(buf[i])%len(charset)]
		}
	}
	return string(buf), nil
}
