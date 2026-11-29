//go:build unix

package launch

import (
	"errors"
	"syscall"
)

// readNonblock reads from the file descriptor of a pipe that the runtime has put in
// non-blocking mode (os.Pipe does): errWouldBlock if there is nothing to read, and 0 and no
// error at the end of the pipe.
func readNonblock(fd uintptr, p []byte) (int, error) {
	for {
		n, err := syscall.Read(int(fd), p)
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EAGAIN), errors.Is(err, syscall.EWOULDBLOCK):
			return 0, errWouldBlock
		case err != nil:
			return 0, err
		}
		return n, nil
	}
}
