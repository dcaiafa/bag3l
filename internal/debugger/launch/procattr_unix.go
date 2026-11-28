//go:build unix

package launch

import "syscall"

// supported says that the system has what launching a debuggee needs: Unix sockets and
// process groups.
const supported = true

// sysProcAttr puts the debuggee in a process group of its own, so that the Ctrl-C of a
// terminal, which goes to the group in front, never reaches it (spec 14), and so that a
// signal can go to it and to what it started, together.
func sysProcAttr() *syscall.SysProcAttr {
	attr := &syscall.SysProcAttr{Setpgid: true}
	dieWithParent(attr)
	return attr
}

// signalGroup sends sig to the process group that pid leads.
func signalGroup(pid int, sig syscall.Signal) error {
	return syscall.Kill(-pid, sig)
}
