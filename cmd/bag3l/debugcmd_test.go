package main_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

// These tests run bag3l --debug as a subprocess, as a script would: its standard input is
// the commands, its standard output is the transcript, which is not a terminal, so the
// output of the program is tagged out| and err|. The output of the program arrives on its
// own pipes, apart from the stops, so the tests do not assert the order between the two.

// startDebug runs bag3l --debug with args, with a runtime directory of its own, and returns
// the process with the pipe to its input. The test ends the input.
func startDebug(t *testing.T, runtimeDir string, args ...string) (*proc, io.WriteCloser) {
	t.Helper()
	p := &proc{
		cmd:    exec.Command(bag3lBin, append([]string{"--debug"}, args...)...),
		stdout: newOutput(),
		stderr: newOutput(),
		exited: make(chan struct{}),
	}
	p.cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtimeDir)
	p.cmd.Stdout = p.stdout
	p.cmd.Stderr = p.stderr
	stdin, err := p.cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, p.cmd.Start())
	go func() {
		_ = p.cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	return p, stdin
}

// runDebug runs bag3l --debug with the commands as its input until it ends, which it does
// when the commands do. It returns the process, which has ended, and the exit status.
func runDebug(t *testing.T, runtimeDir, commands string, args ...string) (*proc, int) {
	t.Helper()
	p, stdin := startDebug(t, runtimeDir, args...)
	_, err := io.WriteString(stdin, commands)
	require.NoError(t, err)
	require.NoError(t, stdin.Close())
	return p, p.wait(t)
}

// runtimeDir makes the directory that the debugger makes its private one in: a short
// path, since the path of a socket cannot be long.
func runtimeDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("launch mode needs Unix sockets and process groups")
	}
	dir, err := os.MkdirTemp("/tmp", "b3t-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// requireNoLeftovers fails the test if the debugger left its private directory behind.
func requireNoLeftovers(t *testing.T, runtimeDir string) {
	t.Helper()
	entries, err := os.ReadDir(runtimeDir)
	require.NoError(t, err)
	require.Empty(t, entries, "the debugger did not remove its private directory")
}

// A program that prints, and starts a process that writes on the same standard error: the
// output of both is captured, each on its stream. The debuggee writes a line when it begins
// to listen, which is not the program's, and is not shown. The program ends with 0, and so
// does the debugger, and nothing is left behind.
func TestLaunchCapturesOutput(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", `func main() {
	print("from print")
	exec.exec(["sh", "-c", "echo from-process >&2"]) | exec.with_stderr(io.err()) | discard
	print("done")
}
`, 0o644)
	dir := runtimeDir(t)
	p, status := runDebug(t, dir, "continue\nquit\n", program)
	require.Equal(t, 0, status, "stderr: %q", p.stderr.String())

	out := p.stdout.String()
	require.Contains(t, out, "out|from print\n")
	require.Contains(t, out, "err|from-process\n")
	require.Contains(t, out, "out|done\n")
	require.Contains(t, out, "Program exited with code 0\n")
	require.NotContains(t, out, "debugger listening")
	require.Empty(t, p.stderr.String())
	requireNoLeftovers(t, dir)
}

// The exit status is the exit code of the program: 0, or 1 for an error. The code of -c is
// a program as well. An error that nothing catches stops the program at the raise site
// first (the uncaught filter is on by default, spec 9.4), and the second continue lets it
// end.
func TestLaunchExitCode(t *testing.T) {
	t.Parallel()

	failing := writeFile(t, "failing.b3", "func main() {\n\tthrow \"boom\"\n}\n", 0o644)
	tests := []struct {
		name     string
		args     []string
		commands string
		want     int
	}{
		{"normal end", []string{"-c", `print("fine")`}, "continue\nquit\n", 0},
		{"error", []string{failing}, "continue\ncontinue\nquit\n", 1},
		{"error in code", []string{"-c", `throw "boom"`}, "continue\ncontinue\nquit\n", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := runtimeDir(t)
			p, status := runDebug(t, dir, tc.commands, tc.args...)
			require.Equal(t, tc.want, status, "stdout: %q\nstderr: %q", p.stdout.String(), p.stderr.String())
			require.Contains(t, p.stdout.String(), "Program exited with code "+strconv.Itoa(tc.want)+"\n")
			requireNoLeftovers(t, dir)
		})
	}
}

// A debugger that ends a program that is alive (quit, or the end of the input) has no exit
// code to report, and its status is 0.
func TestLaunchQuitWhileAlive(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", "func main() {\n\tprint(1)\n}\n", 0o644)
	for _, commands := range []string{"quit\n", ""} {
		dir := runtimeDir(t)
		p, status := runDebug(t, dir, commands, program)
		require.Equal(t, 0, status, "commands %q, stderr: %q", commands, p.stderr.String())
		require.Contains(t, p.stdout.String(), "Entry, main () at ")
		requireNoLeftovers(t, dir)
	}
}

const restartProgram = "func main() {\n\tprint(\"start\")\n\tvar n = 1\n\tprint(n)\n}\n"

// restart starts the program again in a new debuggee, and the breakpoints that were set
// are set in it: each run stops at the same breakpoint, after the same output. It works
// from a stop, and after the program has exited.
func TestLaunchRestartReappliesBreakpoints(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", restartProgram, 0o644)
	dir := runtimeDir(t)
	commands := "break 4\ncontinue\nrestart\ncontinue\ncontinue\nrestart\ncontinue\nquit\n"
	p, status := runDebug(t, dir, commands, program)
	require.Equal(t, 0, status, "stderr: %q", p.stderr.String())

	out := p.stdout.String()
	require.Equal(t, 3, strings.Count(out, "Entry, main () at "), "the program is stopped at its entry after each restart")
	require.Equal(t, 3, strings.Count(out, "Breakpoint 1, main () at "), "the breakpoint was hit in every run")
	require.Equal(t, 3, strings.Count(out, "out|start\n"), "the program ran three times")
	require.Equal(t, 1, strings.Count(out, "Program exited with code 0\n"))
	require.NotContains(t, out, "Lost the connection")
	requireNoLeftovers(t, dir)
}

// A program that reads its standard input gets what stdin sends it, and --stdin=FILE gives
// it a file to read, which stdin cannot write to.
func TestLaunchStdin(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", `func main() {
	print("waiting")
	var line = io.in() | str.lines() | first()
	print("got:", line)
}
`, 0o644)

	t.Run("stdin command", func(t *testing.T) {
		t.Parallel()
		dir := runtimeDir(t)
		p, status := runDebug(t, dir, "break 3\ncontinue\nstdin hello there\ncontinue\nquit\n", program)
		require.Equal(t, 0, status, "stderr: %q", p.stderr.String())
		require.Contains(t, p.stdout.String(), "Sent 12 bytes to the standard input of the debuggee\n")
		require.Contains(t, p.stdout.String(), "out|got: hello there\n")
		requireNoLeftovers(t, dir)
	})

	t.Run("file", func(t *testing.T) {
		t.Parallel()
		input := writeFile(t, "input.txt", "from a file\n", 0o644)
		dir := runtimeDir(t)
		p, status := runDebug(t, dir, "stdin refused\ncontinue\nquit\n", "--stdin="+input, program)
		require.Equal(t, 0, status, "stderr: %q", p.stderr.String())
		require.Contains(t, p.stdout.String(), "out|got: from a file\n")
		require.Contains(t, p.stdout.String(), "Error: stdin: the standard input of the debuggee is the file ")
		requireNoLeftovers(t, dir)
	})
}

// What the program writes is shown whole whatever the size of the reads of its pipe: a
// character that two reads split is not shown as two bad ones.
func TestLaunchOutputKeepsCharactersWhole(t *testing.T) {
	t.Parallel()

	const n = 100000
	dir := runtimeDir(t)
	p, status := runDebug(t, dir, "continue\nquit\n", "-c", `print(str.repeat("€", `+strconv.Itoa(n)+`))`)
	require.Equal(t, 0, status, "stderr: %q", p.stderr.String())
	// The entry stop shows a line of the program, which has one of them too.
	var shown int
	for line := range strings.Lines(p.stdout.String()) {
		if strings.HasPrefix(line, "out|") {
			shown += strings.Count(line, "\u20ac")
		}
	}
	require.Equal(t, n, shown)
	require.False(t, strings.ContainsRune(p.stdout.String(), utf8.RuneError), "a character was cut in two")
	requireNoLeftovers(t, dir)
}

// A program that does not compile is shown the errors of the compiler, as bag3l shows them
// when it runs the program, and the debugger ends with the status that bag3l would, 2,
// without a session.
func TestLaunchCompileError(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "bad.b3", "func main() {\n\tprint(nosuchname)\n}\n", 0o644)
	dir := runtimeDir(t)
	// No command is written: the debugger can end before it reads one, and the write
	// would then fail with a broken pipe.
	p, stdin := startDebug(t, dir, program)
	require.NoError(t, stdin.Close())
	status := p.wait(t)
	require.Equal(t, 2, status)
	require.Contains(t, p.stderr.String(), `Symbol "nosuchname" not found`)
	require.Contains(t, p.stderr.String(), "ended before the debugger could attach to it: exit status 2")
	require.Empty(t, p.stdout.String())
	requireNoLeftovers(t, dir)
}

// The socket of the debuggee is in a directory whose path is short enough for it: one that
// is not is passed over for another, and nothing is left in it.
func TestLaunchLongRuntimeDir(t *testing.T) {
	t.Parallel()

	long := filepath.Join(runtimeDir(t), strings.Repeat("a", 50), strings.Repeat("b", 50))
	require.NoError(t, os.MkdirAll(long, 0o700))
	p, status := runDebug(t, long, "quit\n", "-c", "print(1)")
	require.Equal(t, 0, status, "stderr: %q", p.stderr.String())
	require.Contains(t, p.stdout.String(), "Entry, ")
	requireNoLeftovers(t, long)
}

// With --no-stop the program starts running at once, and is not stopped at its entry.
func TestLaunchNoStop(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "prog.b3", "func main() {\n\tprint(\"got:\", io.in() | str.lines() | first())\n}\n", 0o644)
	dir := runtimeDir(t)
	p, stdin := startDebug(t, dir, "--no-stop", program)
	_, err := io.WriteString(stdin, "stdin go\n")
	require.NoError(t, err)
	p.stdout.await(t, p.exited, "the output of the program", func(s string) bool { return strings.Contains(s, "out|got: go\n") })
	_, err = io.WriteString(stdin, "quit\n")
	require.NoError(t, err)
	require.Equal(t, 0, p.wait(t), "stderr: %q", p.stderr.String())
	require.NotContains(t, p.stdout.String(), "Entry, ")
	requireNoLeftovers(t, dir)
}

// A debugger that is told to end by SIGTERM, which a terminal that goes away does with
// SIGHUP too, ends its debuggee and removes its directory first, and ends with the status
// of a process that a signal ended. The command that waits for the program, which the
// signal cuts short, does not fail: it is not shown as if it had.
func TestLaunchTerminationCleansUp(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "sleepy.b3", "func main() {\n\tprint(\"up\")\n\tsleep(60)\n}\n", 0o644)
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		dir := runtimeDir(t)
		p, stdin := startDebug(t, dir, program)
		p.stdout.await(t, p.exited, "the stop at the entry", func(s string) bool { return strings.Contains(s, "Entry, ") })
		_, err := io.WriteString(stdin, "continue\n")
		require.NoError(t, err)
		p.stdout.await(t, p.exited, "the output of the program", func(s string) bool { return strings.Contains(s, "out|up\n") })
		debuggee := 0
		if runtime.GOOS == "linux" {
			debuggee = findProcess(t, "--debug-listen=unix:"+dir+"/")
		}

		require.NoError(t, p.cmd.Process.Signal(sig))
		require.Equal(t, 128+int(sig), p.wait(t), "stderr: %q", p.stderr.String())
		require.NotContains(t, p.stdout.String(), "Error:", "the end of the wait is no failure of the command")
		requireNoLeftovers(t, dir)
		if debuggee != 0 {
			require.False(t, running(debuggee), "the debuggee is still there")
		}
	}
}

// Ctrl-C is for the debugger, and means pause: the program stops where it is, and goes on
// being there. The signal command sends a signal to the debuggee, which ends its program
// like it ends one that is not debugged.
func TestLaunchCtrlCPausesAndSignal(t *testing.T) {
	t.Parallel()

	program := writeFile(t, "sleepy.b3", "func main() {\n\tprint(\"up\")\n\tsleep(60)\n}\n", 0o644)
	dir := runtimeDir(t)
	p, stdin := startDebug(t, dir, program)
	p.stdout.await(t, p.exited, "the stop at the entry", func(s string) bool { return strings.Contains(s, "Entry, ") })

	_, err := io.WriteString(stdin, "continue\n")
	require.NoError(t, err)
	p.stdout.await(t, p.exited, "the output of the program", func(s string) bool { return strings.Contains(s, "out|up\n") })
	// A Ctrl-C that comes while the debugger has not yet taken the program for running
	// does not pause it: it is sent until it does.
	for deadline := time.Now().Add(waitTimeout); !strings.Contains(p.stdout.String(), "Paused, "); {
		select {
		case <-p.exited:
			t.Fatalf("the debugger ended without pausing the program; it wrote %q", p.stdout.String())
		default:
		}
		require.True(t, time.Now().Before(deadline), "the program was not paused; the debugger wrote %q", p.stdout.String())
		require.NoError(t, p.cmd.Process.Signal(os.Interrupt))
		time.Sleep(50 * time.Millisecond)
	}

	_, err = io.WriteString(stdin, "signal SIGTERM\n")
	require.NoError(t, err)
	p.stdout.await(t, p.exited, "the exit", func(s string) bool { return strings.Contains(s, "Program exited with code 1\n") })
	require.Contains(t, p.stdout.String(), "Sent SIGTERM to the debuggee\n")

	_, err = io.WriteString(stdin, "quit\n")
	require.NoError(t, err)
	require.Equal(t, 1, p.wait(t), "the program ended with 1 before quit")
	requireNoLeftovers(t, dir)
}

// The debuggee is in a process group of its own, which the Ctrl-C of a terminal does not
// reach, and dies with the debugger, even if the debugger is killed and has no chance to
// do anything (Linux).
func TestLaunchDebuggeeDiesWithTheDebugger(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the system ends the debuggee of a debugger that dies with Pdeathsig, which Linux has")
	}
	t.Parallel()

	program := writeFile(t, "sleepy.b3", "func main() {\n\tsleep(60)\n}\n", 0o644)
	dir := runtimeDir(t)
	p, _ := startDebug(t, dir, program)
	p.stdout.await(t, p.exited, "the stop at the entry", func(s string) bool { return strings.Contains(s, "Entry, ") })

	debuggee := findProcess(t, "--debug-listen=unix:"+dir+"/")
	require.NotEqual(t, p.cmd.Process.Pid, debuggee)
	require.NotEqual(t, processGroup(t, p.cmd.Process.Pid), processGroup(t, debuggee), "the debuggee is in the group of the debugger")
	require.True(t, running(debuggee))

	require.NoError(t, p.cmd.Process.Kill())
	<-p.exited
	deadline := time.Now().Add(waitTimeout)
	for running(debuggee) {
		if time.Now().After(deadline) {
			t.Fatalf("the debuggee (process %d) is still there after the debugger was killed", debuggee)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// findProcess returns the process whose command line has text, which there is one of.
func findProcess(t *testing.T, text string) int {
	t.Helper()
	dirs, err := filepath.Glob("/proc/[0-9]*")
	require.NoError(t, err)
	var found []int
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(d, "cmdline"))
		if err != nil {
			continue // It ended meanwhile.
		}
		if bytes.Contains(bytes.ReplaceAll(raw, []byte{0}, []byte{' '}), []byte(text)) {
			pid, err := strconv.Atoi(filepath.Base(d))
			require.NoError(t, err)
			found = append(found, pid)
		}
	}
	require.Len(t, found, 1, "the processes with %q in their command line", text)
	return found[0]
}

// procStat returns the state and the process group of a process, from /proc/PID/stat
// ("pid (name) state parent group ..."), and false if there is no such process.
func procStat(pid int) (state string, group int, ok bool) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", 0, false
	}
	fields := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:]))
	if len(fields) < 3 {
		return "", 0, false
	}
	group, err = strconv.Atoi(fields[2])
	return fields[0], group, err == nil
}

func processGroup(t *testing.T, pid int) int {
	t.Helper()
	_, group, ok := procStat(pid)
	require.True(t, ok, "process %d is gone", pid)
	return group
}

// running reports whether the process is there: one that has ended and is not waited for
// yet (a zombie), which is what the debuggee of a killed debugger is until init waits for
// it, is not.
func running(pid int) bool {
	state, _, ok := procStat(pid)
	return ok && state != "Z"
}

// The debugger is chosen by flags of bag3l: --debug (or -d) launches the program, and --debug-attach attaches
// to one. Each mode rejects what it has no use for, and the flags of the debugger are errors without one.
// Each of these ends with status 2 before anything is started.
func TestDebuggerFlagsAreChecked(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", "print(1)\n", 0o644)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--debug"}, "--debug needs a program to run"},
		{[]string{"-d", "--no-tui"}, "--debug needs a program to run"},
		{[]string{"--debug", "--debug-attach=127.0.0.1:1", program}, "--debug and --debug-attach cannot be used together"},
		{[]string{"--debug", "--debug-listen=0", program}, "--debug-listen cannot be used with --debug"},
		{[]string{"--debug", "-p", "cpu.prof", program}, "-p cannot be used with --debug"},
		{[]string{"--debug", "--token=t", program}, "--token requires --debug-attach"},
		{[]string{"--debug-attach=127.0.0.1:1", "--stdin=f"}, "--stdin requires --debug"},
		{[]string{"--debug-attach=127.0.0.1:1", "--token=t", program}, `unexpected argument "` + program + `"`},
		{[]string{"--debug-attach=127.0.0.1:1", "-c", "print(1)"}, "-c cannot be used with --debug-attach"},
		{[]string{"--debug-attach="}, "--debug-attach: empty address"},
		{[]string{"--no-tui", program}, "--no-tui requires --debug or --debug-attach"},
		{[]string{"-x", "continue", program}, "--exec requires --debug or --debug-attach"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Parallel()
			stdout, stderr, status := runWithEnv(t, nil, "", tc.args...)
			require.Equal(t, 2, status, "stderr: %q", stderr)
			require.Empty(t, stdout)
			require.Contains(t, stderr, tc.want)
		})
	}
}

// -d is --debug, and takes the short flags that follow it, as -dx CMDS.
func TestShortDebugFlag(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", "print(1 + 1)\n", 0o644)
	stdout, stderr, status := runWithEnv(t, nil, "", "-dx", "continue", program)
	require.Equal(t, 0, status, "stderr: %q", stderr)
	require.Contains(t, stdout, "out|2")
	require.Contains(t, stdout, "Program exited with code 0")
}
