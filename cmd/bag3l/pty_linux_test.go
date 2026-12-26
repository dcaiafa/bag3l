//go:build linux

package main_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

// These tests run bag3l at a real terminal, a pseudo-terminal that the test types to and reads,
// and look at the mode that the terminal is in.

// openPty returns the master of a new pseudo-terminal, which the test reads and types to,
// and its slave, which is the terminal of the process under test.
func openPty(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal to run at: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })

	var unlock int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock)))
	require.Zero(t, errno)
	var number uint32
	_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&number)))
	require.Zero(t, errno)

	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = slave.Close() })
	return master, slave
}

// atATerminal is a bag3l process that has a terminal for its input and its output.
type atATerminal struct {
	t      *testing.T
	master *os.File
	slave  *os.File
	before *term.State // The mode before the process started, when startCmdAtATerminal did it.
	cmd    *exec.Cmd
	out    *output
	exited chan struct{}
	mark   int // What was written before it has been looked at.

	drainOnce sync.Once
	drainDone chan struct{} // See drained.
}

// ptySize is the size of a terminal, in cells. The zero value leaves a terminal as it was
// opened, which is 0 by 0.
type ptySize struct {
	Rows uint16
	Cols uint16
}

// startAtATerminal runs bag3l with args at a terminal, which is its controlling terminal.
func startAtATerminal(t *testing.T, args ...string) *atATerminal {
	t.Helper()
	return startCmdAtATerminal(t, exec.Command(bag3lBin, args...), ptySize{})
}

// startCmdAtATerminal runs cmd at a terminal of the size, which is its controlling terminal
// and its standard input, output and error.
func startCmdAtATerminal(t *testing.T, cmd *exec.Cmd, size ptySize) *atATerminal {
	t.Helper()
	master, slave := openPty(t)
	if size != (ptySize{}) {
		winsize := struct{ rows, cols, x, y uint16 }{rows: size.Rows, cols: size.Cols}
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&winsize)))
		require.Zero(t, errno)
	}
	before, err := term.GetState(int(slave.Fd()))
	require.NoError(t, err)
	p := &atATerminal{t: t, master: master, slave: slave, before: before, out: newOutput(), exited: make(chan struct{})}

	p.cmd = cmd
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = slave, slave, slave
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	require.NoError(t, p.cmd.Start())
	go func() {
		_ = p.cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
		<-p.drained() // It reads the terminal, which the test closes next.
	})

	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if n > 0 {
				_, _ = p.out.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	return p
}

// drained returns a channel that is closed when the process has exited and what it wrote to the
// terminal has been read. The exit alone does not say that: the goroutine that reads the terminal can
// be behind it, and the terminal has no end of file while the test holds its other side.
func (p *atATerminal) drained() <-chan struct{} {
	p.drainOnce.Do(func() {
		p.drainDone = make(chan struct{})
		go func() {
			defer close(p.drainDone)
			<-p.exited
			conn, err := p.master.SyscallConn()
			for err == nil {
				pending, failed := int32(0), false
				err = conn.Control(func(fd uintptr) {
					_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCINQ, uintptr(unsafe.Pointer(&pending)))
					failed = errno != 0
				})
				if err != nil || failed || pending == 0 {
					break
				}
				time.Sleep(time.Millisecond)
			}
			// What the reader took with its last read is in the output a moment after.
			time.Sleep(20 * time.Millisecond)
		}()
	})
	return p.drainDone
}

// type_ types the keys.
func (p *atATerminal) type_(keys string) {
	p.t.Helper()
	_, err := p.master.WriteString(keys)
	require.NoError(p.t, err)
}

// await waits until the process has written text after the mark, and moves the mark to the
// end of it.
func (p *atATerminal) await(text string) {
	p.t.Helper()
	got := p.out.await(p.t, p.drained(), text, func(written string) bool {
		return strings.Contains(written[p.mark:], text)
	})
	p.mark += strings.Index(got[p.mark:], text) + len(text)
}

// mode returns the mode that the terminal is in.
func (p *atATerminal) mode() *term.State {
	p.t.Helper()
	state, err := term.GetState(int(p.slave.Fd()))
	require.NoError(p.t, err)
	return state
}

// wait waits for the process to exit, and returns its exit code.
func (p *atATerminal) wait() int {
	p.t.Helper()
	select {
	case <-p.exited:
	case <-time.After(waitTimeout):
		p.t.Fatalf("the process did not exit within %v; it wrote %q", waitTimeout, p.out.String())
	}
	return p.cmd.ProcessState.ExitCode()
}

// ptyProgram is what the debugger is run on: it stops at its entry, at the first line of main.
const ptyProgram = "func main() {\n\tvar zebra = 10\n\tprint(zebra)\n}\n"

// At a terminal the commands are read by the line editor: the terminal is raw while the
// prompt is up, Tab completes the name of a command and an expression of the stopped
// program, the line that is typed is run, and Ctrl-D ends the input, which leaves the
// terminal as it was.
func TestDebugAtATerminal(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	p := startAtATerminal(t, "--debug", "--no-tui", program)
	before := p.mode() // The terminal as the user has it: the process has not made it raw yet.

	p.await("(b3db) ")
	require.NotEqual(t, before, p.mode(), "raw at the prompt")

	p.type_("stat\t")
	p.await("status")
	p.type_("\r")
	p.await("State: stopped (entry)")
	p.await("(b3db) ")

	p.type_("next\r") // zebra is in scope once its declaration has run.
	p.await("Step, main () at ")
	p.await("(b3db) ")
	p.type_("print zeb\t")
	p.await("print zebra")
	p.type_("\x03") // Ctrl-C: the line is dropped, without being run.
	p.await("^C")
	p.await("(b3db) ")

	p.type_("\x04")
	require.Equal(t, 0, p.wait())
	require.Equal(t, before, p.mode(), "the terminal is as it was")
}

// A signal that ends the process while the terminal is raw leaves it as it was: debug
// takes SIGTERM to end the debuggee first, and the status is the one of the signal.
func TestDebugAtATerminalSignal(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	p := startAtATerminal(t, "--debug", "--no-tui", program)
	before := p.mode()

	p.await("(b3db) ")
	require.NotEqual(t, before, p.mode(), "raw at the prompt")

	require.NoError(t, p.cmd.Process.Signal(syscall.SIGTERM))
	require.Equal(t, 128+int(syscall.SIGTERM), p.wait())
	require.Equal(t, before, p.mode(), "the terminal is as it was")
}
