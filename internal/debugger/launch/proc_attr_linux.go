//go:build linux

package launch

import "syscall"

// dieWithParent has the kernel kill the debuggee when the thread that started it ends,
// which is when the debugger dies, however it dies (spec 4, "Launch"): see process.run.
func dieWithParent(attr *syscall.SysProcAttr) {
	attr.Pdeathsig = syscall.SIGKILL
}
