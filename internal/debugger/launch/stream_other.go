//go:build !unix

package launch

import "errors"

// readNonblock fails: launch mode does not work here (supported), and no stream is made.
func readNonblock(fd uintptr, p []byte) (int, error) {
	return 0, errors.ErrUnsupported
}
