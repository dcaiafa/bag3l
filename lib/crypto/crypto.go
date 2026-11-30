package crypto

//go:generate go run ../../internal/stub/stubgen crypto.stubgen

import (
	"crypto/rand"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

var defaultCharset = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

func generate_secret0(m *vm.VM, size int64, charset string) (string, error) {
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
			buf[i] = charset[int(buf[i])%len(defaultCharset)]
		}
	}
	return string(buf), nil
}
