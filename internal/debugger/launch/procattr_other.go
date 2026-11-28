//go:build !unix

package launch

import (
	"errors"
	"syscall"
)

// supported is false: launch mode needs Unix sockets and process groups, and has no
// equivalent on this system yet (spec 21, "Windows").
const supported = false

func sysProcAttr() *syscall.SysProcAttr { return nil }

func signalGroup(pid int, sig syscall.Signal) error { return errors.ErrUnsupported }
