//go:build linux

package main_test

import (
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/require"
	"golang.org/x/term"
)

// These tests run bag3l --debug at a real terminal, a pseudo-terminal that the test types to and reads, and
// look at what the process does with it and at the state that it leaves it in. The screen of the TUI is made
// of the changes to the screen that came before, so the tests look for words that the first paint has, and
// for the escape sequences that enter and leave the alternate screen, and not for what is on the screen;
// the tests of package tui, which run the real application, say that.

const (
	altScreenOn  = "\x1b[?1049h"
	altScreenOff = "\x1b[?1049l"
)

// startTUI runs bag3l with args at a terminal of 120 by 40 cells, with the environment that the test gives
// besides the one of the test (TERM is xterm-256color unless it does), and the runtime directory of the
// debugger, which the test checks for what it left behind. It returns the terminal as it was before the
// process started.
func startTUI(t *testing.T, env []string, args ...string) (p *atATerminal, before *term.State, dir string) {
	t.Helper()
	master, slave := openPty(t)
	size := struct{ rows, cols, x, y uint16 }{rows: 40, cols: 120}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&size)))
	require.Zero(t, errno)
	before, err := term.GetState(int(slave.Fd()))
	require.NoError(t, err)

	dir = runtimeDir(t)
	p = &atATerminal{t: t, master: master, slave: slave, out: newOutput(), exited: make(chan struct{})}
	p.cmd = exec.Command(bag3lBin, args...)
	p.cmd.Env = append(os.Environ(), "TERM=xterm-256color", "XDG_RUNTIME_DIR="+dir)
	p.cmd.Env = append(p.cmd.Env, env...)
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
	return p, before, dir
}

// spinProgram runs until it is stopped.
const spinProgram = "func main() {\n\tvar i = 0\n\twhile true {\n\t\ti += 1\n\t}\n}\n"

// At a terminal, with no flag that asks for line mode, bag3l --debug runs the TUI: it takes the alternate screen,
// shows the stop at the entry, steps with a key, and quits with a question; and the terminal is as it was
// when it ends, and the debugger leaves nothing behind. The program is ended: the status is 0.
func TestDebugRunsTheTUIAtATerminal(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	p, before, dir := startTUI(t, nil, "--debug", program)

	p.await(altScreenOn)
	p.await("STOPPED entry")
	require.NotEqual(t, before, p.mode(), "raw while the TUI is up")

	p.type_("n")
	p.await("Step,") // The console says what the stop was.
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
	p.await(altScreenOff)
	require.Equal(t, before, p.mode(), "the terminal is as it was")
	requireNoLeftovers(t, dir)
}

// A signal that ends the debugger gives the terminal back first, and ends the debuggee and removes its
// directory: SIGTERM and SIGHUP are the status of the signal, and SIGQUIT, which the debugger takes as
// any program does, with the dump of its goroutines, is given the terminal back before that.
func TestDebugTUIGivesTheTerminalBackOnASignal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		status int // 0 where any status but 0 will do.
	}{
		{"SIGTERM", syscall.SIGTERM, 128 + int(syscall.SIGTERM)},
		{"SIGHUP", syscall.SIGHUP, 128 + int(syscall.SIGHUP)},
		{"SIGQUIT", syscall.SIGQUIT, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			program := writeFile(t, "prog.b3", ptyProgram, 0o644)
			p, before, dir := startTUI(t, nil, "--debug", program)
			p.await("STOPPED entry")
			require.NotEqual(t, before, p.mode(), "raw while the TUI is up")

			require.NoError(t, p.cmd.Process.Signal(tc.signal))
			status := p.wait()
			if tc.status != 0 {
				require.Equal(t, tc.status, status)
				requireNoLeftovers(t, dir)
			} else {
				require.NotZero(t, status)
			}
			p.await(altScreenOff)
			require.Equal(t, before, p.mode(), "the terminal is as it was")
		})
	}
}

// A SIGINT from outside is Ctrl-C, which the terminal does not make a signal while the TUI has it raw: it
// pauses the program as the key does, and does not end the debugger, which quits when the user says so,
// with the status of a program that the debugger ended.
func TestDebugTUITakesSIGINTForCtrlC(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", spinProgram, 0o644)
	p, before, dir := startTUI(t, nil, "--debug", program)
	p.await("STOPPED entry")
	p.type_("c") // The program runs, and does not stop.
	p.await("RUNNING")

	require.NoError(t, p.cmd.Process.Signal(syscall.SIGINT))
	p.await("Paused,") // The console says what the stop was.
	select {
	case <-p.exited:
		t.Fatalf("the debugger ended on SIGINT; it wrote %q", p.out.String())
	default:
	}

	// The key does the same, as the terminal sends it.
	p.type_("c")
	p.await("RUNNING")
	p.type_("\x03")
	p.await("Paused,")
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
	require.Equal(t, before, p.mode(), "the terminal is as it was")
	requireNoLeftovers(t, dir)
}

// sgrColors finds the escape sequences that set a color in the text, which are the ones whose parameters
// have a foreground or a background color, 8, 16 or 24 bit, and sgrAttributes the ones that set bold, faint
// or reverse.
var sgrSequence = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

func sgrCounts(text string) (colors, attributes int) {
	for _, m := range sgrSequence.FindAllStringSubmatch(text, -1) {
		params := strings.Split(m[1], ";")
		for i := 0; i < len(params); i++ {
			p := params[i]
			switch p {
			case "38", "48", "58":
				colors++
				if i+1 < len(params) && params[i+1] == "5" {
					i += 2
				} else {
					i += 4
				}
			case "1", "2", "7":
				attributes++
			default:
				n, err := strconv.Atoi(p)
				if err == nil && (30 <= n && n <= 37 || 40 <= n && n <= 47 || 90 <= n && n <= 97 || 100 <= n && n <= 107) {
					colors++
				}
			}
		}
	}
	return colors, attributes
}

// The TUI draws in colors, and with NO_COLOR set to any text it draws none and keeps the attributes (bold,
// faint, reverse): a state is never told by a color alone.
func TestDebugTUIHonorsNoColor(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	for _, tc := range []struct {
		name  string
		env   []string
		color bool
	}{
		{"colors", []string{"COLORTERM=truecolor"}, true},
		{"NO_COLOR=1", []string{"COLORTERM=truecolor", "NO_COLOR=1"}, false},
		{"NO_COLOR=yes", []string{"COLORTERM=truecolor", "NO_COLOR=yes"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, _, _ := startTUI(t, tc.env, "--debug", program)
			p.await("STOPPED entry")
			p.type_("n")
			p.await("Step,")
			colors, attributes := sgrCounts(p.out.String())
			require.Positive(t, attributes, "the attributes are drawn")
			if tc.color {
				require.Positive(t, colors)
			} else {
				require.Zero(t, colors)
			}
			p.type_("q")
			p.type_("y")
			require.Equal(t, 0, p.wait())
		})
	}
}

// The flags that are line mode's own make the debugger run line mode at a terminal: --exec runs its commands
// and then reads more from the terminal, and --json writes the objects, with no screen in either.
func TestDebugAtATerminalLineModeFlags(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	for _, tc := range []struct {
		name string
		args []string
		want []string // What the process writes, in this order, before the input is ended.
	}{
		{"--exec", []string{"--debug", "-x", "continue", program}, []string{"Program exited with code 0", "(b3db) "}},
		{"--json", []string{"--debug", "--json", program}, []string{`{"type":"stopped"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, _, _ := startTUI(t, nil, tc.args...)
			for _, text := range tc.want {
				p.await(text)
			}
			p.type_("\x04") // Ctrl-D ends the input, once the prompt that reads it is up.
			p.wait()
			require.NotContains(t, p.out.String(), altScreenOn, "no screen")
		})
	}
}

// The commands of --init run in the console, before the user types: here they set a breakpoint and run to it.
func TestDebugTUIRunsTheInitFileInTheConsole(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	init := writeFile(t, "init.cmds", "break 3\ncontinue\n", 0o644)
	p, _, _ := startTUI(t, nil, "--debug", "--init", init, program)

	p.await("Breakpoint") // The console says that the program stopped at it.
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
}

// What the program writes goes to the Output pane, which shows it when it is brought to the front, and not to the
// terminal that the screen is on.
func TestDebugTUIShowsTheOutputOfTheProgramInThePane(t *testing.T) {
	t.Parallel()
	// The text is made when the program runs, so it is not in the source that the screen shows.
	program := writeFile(t, "prog.b3", "func main() {\n\tprint(\"hello-\" + \"from-the-program\")\n}\n", 0o644)
	p, _, _ := startTUI(t, nil, "--debug", program)
	p.await("STOPPED entry")
	p.type_("c")
	p.await("EXITED")
	require.NotContains(t, p.out.String(), "hello-from-the-program", "the output is for the pane, which is behind the console")

	p.type_("\x17") // Ctrl-w
	p.type_("8")    // The number of the Output pane in its title.
	p.await("hello-from-the-program")
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait(), "the program had exited with 0")
}

// When the program has exited the TUI stays, with the key that starts it again in the status bar, and the key
// starts the program again: a new process of the launcher, which stops at its entry.
func TestDebugTUIRestartsTheProgramThatExited(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", ptyProgram, 0o644)
	p, before, dir := startTUI(t, nil, "--debug", program)
	p.await("Entry,")
	p.type_("c")
	p.await("EXITED")
	p.await("restart") // The hint of the key, at the right of the status bar.

	p.type_("R")
	p.await("Entry,") // The new program stops at its entry, as the first did.
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
	require.Equal(t, before, p.mode(), "the terminal is as it was")
	requireNoLeftovers(t, dir)
}

// quartzProgram has a word that starts with q, the key that asks to quit in the Normal state.
const quartzProgram = "func main() {\n\tvar quartz = 1\n\tprint(quartz)\n}\n"

// The keys that a terminal sends in one write are read together, and the ones typed behind "/" are the
// search's: with the q of "quartz" handled in the Normal state the debugger would ask to quit, and the
// search would be for "uartz". The screen is made of changes, so Ctrl-L has it painted whole, and then the
// status bar is in the output as it reads.
func TestDebugTUIGivesTheKeysTypedBehindSlashToTheSearch(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", quartzProgram, 0o644)
	p, _, _ := startTUI(t, nil, "--debug", program)
	p.await("STOPPED entry")

	p.type_("/quartz\r")
	p.type_("\x0c")
	p.await("/quartz [2/2]")
	require.NotContains(t, p.out.String(), "Quit the debugger", "the q was typed and did not ask to quit")
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
}

// watchProgram has a variable called n, the key that steps over in the Normal state, and a value that
// nothing else on the screen has.
const watchProgram = "func main() {\n\tvar n = 4242\n\tprint(n)\n}\n"

// The same for "a" in the Watch pane: the n of "n + 1" is the text of the expression and does not step
// the program, and the Watch pane shows that n + 1 is 4243.
func TestDebugTUIGivesTheKeysTypedBehindAToTheWatch(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", watchProgram, 0o644)
	p, _, _ := startTUI(t, nil, "--debug", program)
	p.await("STOPPED entry")
	p.type_("n") // The declaration of n runs, and the program stops at the next line.
	p.await("Step,")
	p.type_("\x17") // Ctrl-w
	p.type_("3")    // The number of the Watch pane in its title.

	written := len(p.out.String())
	p.type_("an + 1\r")
	p.await("4243")
	require.NotContains(t, p.out.String()[written:], "Step,", "the n was typed and did not step")
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
}

// bag3l --debug-attach runs the TUI at a terminal too. The connection that is lost is on the status bar, with the key that
// connects again, and the key connects again, to the debuggee that kept its state: the session works, and
// quitting leaves the program running to its end, as the debuggee that the debugger left.
func TestAttachTUILosesTheConnectionAndReconnects(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", attachProgram, 0o644)
	tokenFile := writeFile(t, "token", "an-agreed-token\n", 0o600)
	debuggee := start(t, "--debug-listen=127.0.0.1:0", "--debug-token-file="+tokenFile, program)
	addr, _ := debuggee.startup(t)
	proxy := newCuttable(t, addr)

	p, before, _ := startTUI(t, nil, "--debug-attach="+proxy.addr(), "--token-file="+tokenFile)
	p.await("STOPPED entry")
	p.type_("n")
	p.await("Step,")

	proxy.cut()
	p.await("DISCONNECTED")
	p.await("reconnect") // The hint of the key.

	p.type_("R")
	p.await("Connected") // The console says so, and the debuggee tells the stop again.
	p.type_("n")
	p.await("Step,")
	p.type_("q")
	p.type_("y")
	require.Equal(t, 0, p.wait())
	require.Equal(t, before, p.mode(), "the terminal is as it was")
	require.Equal(t, 0, debuggee.wait(t))
	require.Equal(t, "1\n", debuggee.stdout.String(), "the program went on when the debugger quit")
}
