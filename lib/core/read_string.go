package core

import (
	"io"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// ReadString reads from r and returns what it read as a string.
//
// If count is negative it reads until EOF, and closes r (if it is an
// io.Closer) even when the read fails. Otherwise it reads up to count
// bytes, fewer only if r ends first, and does not close r. In that case it
// fails with io.EOF if r is at EOF before the first byte, unless count is 0.
func ReadString(r vm.Reader, count int64) (string, error) {
	if count < 0 {
		defer CloseReader(r)
		data, err := io.ReadAll(r)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}

	buf := make([]byte, count)
	n, err := io.ReadAtLeast(r, buf, int(count))
	if err != nil && err != io.ErrUnexpectedEOF {
		return "", err
	}
	return string(buf[:n]), nil
}
