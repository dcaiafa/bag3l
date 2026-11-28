//go:build unix && !linux

package launch

import "syscall"

// dieWithParent does nothing: these systems have no Pdeathsig, which is a gap of launch
// mode (see the package documentation).
func dieWithParent(attr *syscall.SysProcAttr) {}
