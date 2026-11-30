package main_test

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// These tests run the bag3l command as a subprocess, and drive the debuggee with
// the DAP test client.

// waitTimeout is a safety net that turns a hang into a failure that says what was
// awaited. Nothing relies on it.
const waitTimeout = 30 * time.Second

// bag3lBin is the bag3l command, built once for the tests of this package.
var bag3lBin string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "bag3l-cli-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)

	bag3lBin = filepath.Join(dir, "bag3l")
	out, err := exec.Command("go", "build", "-o", bag3lBin, ".").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "building the bag3l command: %v\n%s", err, out)
		return 1
	}

	// The debugger reads a configuration file and writes a history file of the user: the processes that
	// the tests start have places of their own for both, and not those of whoever runs the tests.
	for name, sub := range map[string]string{"XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state"} {
		err = os.Setenv(name, filepath.Join(dir, sub))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return m.Run()
}

// output collects what a process writes, and lets a test wait for it.
type output struct {
	mu      sync.Mutex
	text    string
	changed chan struct{} // Closed, and replaced, by every write.
}

func newOutput() *output {
	return &output{changed: make(chan struct{})}
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.text += string(p)
	close(o.changed)
	o.changed = make(chan struct{})
	return len(p), nil
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text
}

// await waits until ok is true of the text, and returns the text. It fails the
// test if stop is closed first (the process has exited), or at the timeout.
func (o *output) await(t *testing.T, stop <-chan struct{}, what string, ok func(string) bool) string {
	t.Helper()
	timeout := time.After(waitTimeout)
	for {
		o.mu.Lock()
		text, changed := o.text, o.changed
		o.mu.Unlock()
		if ok(text) {
			return text
		}
		select {
		case <-changed:
		case <-stop:
			// Everything the process wrote has been collected by now.
			text = o.String()
			if ok(text) {
				return text
			}
			t.Fatalf("the process exited without %s; it wrote %q", what, text)
		case <-timeout:
			t.Fatalf("no %s after %v; the process wrote %q", what, waitTimeout, text)
		}
	}
}

// proc is a bag3l process.
type proc struct {
	cmd    *exec.Cmd
	stdout *output
	stderr *output
	exited chan struct{} // Closed when the process has exited.
}

// start runs bag3l with args. The process is killed when the test ends.
func start(t *testing.T, args ...string) *proc {
	t.Helper()
	return startWithInput(t, "", args...)
}

// startWithInput is start for a process whose standard input is the text, which a person
// would type; there is none if the text is empty.
func startWithInput(t *testing.T, input string, args ...string) *proc {
	t.Helper()
	p := &proc{
		cmd:    exec.Command(bag3lBin, args...),
		stdout: newOutput(),
		stderr: newOutput(),
		exited: make(chan struct{}),
	}
	if input != "" {
		p.cmd.Stdin = strings.NewReader(input)
	}
	p.cmd.Stdout = p.stdout
	p.cmd.Stderr = p.stderr
	require.NoError(t, p.cmd.Start())
	go func() {
		_ = p.cmd.Wait()
		close(p.exited)
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	return p
}

// wait waits for the process to exit, and returns its exit code.
func (p *proc) wait(t *testing.T) int {
	t.Helper()
	select {
	case <-p.exited:
	case <-time.After(waitTimeout):
		t.Fatalf("the process did not exit within %v\nstdout: %q\nstderr: %q",
			waitTimeout, p.stdout.String(), p.stderr.String())
	}
	return p.cmd.ProcessState.ExitCode()
}

var startupLine = regexp.MustCompile(`(?m)^bag3l: debugger listening on (\S+)(?: token=(\S+))?\n`)

// startup waits for the startup line of a debuggee, and returns the address it
// listens on and the token it printed, which is "" if it printed none.
func (p *proc) startup(t *testing.T) (addr, token string) {
	t.Helper()
	text := p.stderr.await(t, p.exited, "startup line", startupLine.MatchString)
	m := startupLine.FindStringSubmatch(text)
	return m[1], m[2]
}

// dial connects a DAP client to a debuggee.
func dial(t *testing.T, addr string) *daptest.Client {
	t.Helper()
	nc, err := net.DialTimeout("tcp", addr, 5*time.Second)
	require.NoError(t, err)
	return daptest.NewClient(t, nc)
}

// writeFile creates a file with the given mode in a directory of the test.
func writeFile(t *testing.T, name, text string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(text), mode))
	require.NoError(t, os.Chmod(path, mode)) // WriteFile's mode goes through the umask.
	return path
}

// readExit reads what the debuggee tells a client that its program has ended, up
// to and including terminated, and returns the exit code of the exited event,
// which must come first.
func readExit(t *testing.T, c *daptest.Client) int {
	t.Helper()
	exited := false
	code := -1
	for {
		switch ev := c.Next().(type) {
		case *dap.ExitedEvent:
			require.False(t, exited, "two exited events")
			exited = true
			code = ev.Body.ExitCode
		case *dap.TerminatedEvent:
			require.True(t, exited, "terminated came before exited")
			return code
		case *dap.ThreadEvent:
			// A coroutine started or ended.
		default:
			t.Fatalf("unexpected message while waiting for the end of the program: %+v", ev)
		}
	}
}

// Without --debug-listen the process has no debugger: nothing listens, on the port
// a debuggee might have used or anywhere else.
func TestNoDebugFlagNoListener(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	wouldBe := ln.Addr().String()
	require.NoError(t, ln.Close())

	p := start(t, "-c", `print("up"); sleep(60)`)
	p.stdout.await(t, p.exited, "output", func(s string) bool { return s == "up\n" })

	nc, err := net.DialTimeout("tcp", wouldBe, time.Second)
	if err == nil {
		nc.Close()
	}
	require.Error(t, err, "something listens on %s", wouldBe)

	if runtime.GOOS == "linux" {
		require.Empty(t, listeningSockets(t, p.cmd.Process.Pid))
	}
	require.Empty(t, p.stderr.String())
}

// listeningSockets returns the sockets of the process that listen (Linux): the
// sockets it holds, found among the listening ones of its network namespace.
func listeningSockets(t *testing.T, pid int) []string {
	t.Helper()

	fdDir := fmt.Sprintf("/proc/%d/fd", pid)
	fds, err := os.ReadDir(fdDir)
	require.NoError(t, err)
	owned := make(map[string]bool)
	for _, fd := range fds {
		target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
		if err != nil {
			continue // Closed meanwhile.
		}
		inode, ok := strings.CutPrefix(target, "socket:[")
		if ok {
			owned[strings.TrimSuffix(inode, "]")] = true
		}
	}

	// The columns of /proc/net/tcp and tcp6 are sl, local_address, rem_address, st,
	// tx_queue:rx_queue, tr:tm->when, retrnsmt, uid, timeout, inode: st 0A is
	// LISTEN. Those of /proc/net/unix are Num, RefCount, Protocol, Flags, Type, St,
	// Inode, Path: the flag 0x10000 is SO_ACCEPTCON.
	var found []string
	for _, table := range []string{"tcp", "tcp6", "unix"} {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/%s", pid, table))
		if errors.Is(err, os.ErrNotExist) {
			continue // A kernel without IPv6 has no tcp6.
		}
		require.NoError(t, err)
		lines := strings.Split(string(raw), "\n")
		for _, line := range lines[1:] { // The first line is the header.
			f := strings.Fields(line)
			var listening bool
			var inode string
			switch {
			case table != "unix" && len(f) >= 10:
				listening, inode = f[3] == "0A", f[9]
			case table == "unix" && len(f) >= 7:
				var flags uint64
				_, err := fmt.Sscanf(f[3], "%x", &flags)
				listening, inode = err == nil && flags&0x10000 != 0, f[6]
			default:
				continue
			}
			if listening && owned[inode] {
				found = append(found, table+" "+line)
			}
		}
	}
	return found
}

// With --debug-listen the startup line says where to connect, and the program
// does not run until a client has attached and sent configurationDone.
func TestDebugListenWaitsForTheClient(t *testing.T) {
	t.Parallel()

	script := writeFile(t, "prog.b3", "!flag who {type:\"str\"}\nprint(\"ran\", who)\n", 0o644)
	p := start(t, "--debug-listen=0", script, "--who=me")
	addr, token := p.startup(t)
	require.Regexp(t, `^127\.0\.0\.1:[1-9][0-9]*$`, addr, "port 0 binds a free port on the loopback")
	require.Regexp(t, `^[0-9a-f]{32}$`, token)

	c := dial(t, addr)
	c.Connect(dapwire.AttachArguments{Token: token})

	status := c.Status()
	require.Equal(t, dapwire.StateWaiting, status.State)
	require.Equal(t, script, status.Program)
	require.Equal(t, []string{"--who=me"}, status.Args)
	require.Empty(t, p.stdout.String(), "the program ran before configurationDone")

	c.ConfigurationDone()
	require.Equal(t, 0, readExit(t, c))
	require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))

	require.Equal(t, 0, p.wait(t))
	require.Equal(t, "ran me\n", p.stdout.String())
	require.Equal(t, 1, strings.Count(p.stderr.String(), "\n"), "stderr: %q", p.stderr.String())
}

// With --debug-nowait the program runs at once, without a client, and the process
// does not wait for one when it has ended.
func TestDebugNowaitRunsImmediately(t *testing.T) {
	t.Parallel()

	p := start(t, "--debug-listen=0", "--debug-nowait", "-c", `print("ran")`)
	require.Equal(t, 0, p.wait(t))
	require.Equal(t, "ran\n", p.stdout.String())
	require.Regexp(t, `^bag3l: debugger listening on 127\.0\.0\.1:\d+ token=[0-9a-f]{32}\n$`, p.stderr.String())
}

// A flag that is wrong ends the command before the program runs and before a
// listener opens.
func TestDebugFlagErrors(t *testing.T) {
	t.Parallel()

	shared := writeFile(t, "shared-token", "secret\n", 0o644)
	missing := filepath.Join(t.TempDir(), "no-such-file")
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"nowait without listen", []string{"--debug-nowait"}, "--debug-nowait requires --debug-listen"},
		{"token file without listen", []string{"--debug-token-file", shared}, "--debug-token-file requires --debug-listen"},
		{"empty address", []string{"--debug-listen="}, "empty address"},
		{"address without a port", []string{"--debug-listen=localhost"}, "missing port"},
		{"empty token file path", []string{"--debug-listen=0", "--debug-token-file="}, "empty path"},
		{"missing token file", []string{"--debug-listen=0", "--debug-token-file=" + missing}, "no such file"},
		{"token file open to the group", []string{"--debug-listen=0", "--debug-token-file=" + shared}, "group or others"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := start(t, slices.Concat(tc.args, []string{"-c", `print("ran")`})...)
			require.Equal(t, 2, p.wait(t))
			require.Contains(t, p.stderr.String(), tc.want)
			require.NotContains(t, p.stderr.String(), "listening")
			require.Empty(t, p.stdout.String())
		})
	}
}

// When the program ends, a client that is attached is told (exited, terminated)
// before the process closes the connection, and the process stays up for it to
// disconnect: closing at once could lose data that is still in the TCP buffers.
func TestDebugAttachedClientReceivesTheExit(t *testing.T) {
	t.Parallel()

	t.Run("client disconnects", func(t *testing.T) {
		t.Parallel()
		tokenFile := writeFile(t, "token", "token-from-a-file\n", 0o600)
		p := start(t, "--debug-listen=0", "--debug-token-file="+tokenFile, "-c", `print("ran")`)
		addr, token := p.startup(t)
		require.Empty(t, token, "the token is printed only when the debuggee made it")

		c := dial(t, addr)
		c.Connect(dapwire.AttachArguments{Token: "token-from-a-file"})
		c.ConfigurationDone()
		require.Equal(t, 0, readExit(t, c))

		// The process is still there, serving the client.
		require.IsType(t, &dap.DisconnectResponse{}, c.Disconnect(false))
		require.ErrorIs(t, c.ExpectClosed(), io.EOF)
		require.Equal(t, 0, p.wait(t))
		require.Equal(t, "ran\n", p.stdout.String())
	})

	t.Run("client stays", func(t *testing.T) {
		t.Parallel()
		p := start(t, "--debug-listen=0", "-c", `print("ran")`)
		addr, token := p.startup(t)

		c := dial(t, addr)
		c.Connect(dapwire.AttachArguments{Token: token})
		c.ConfigurationDone()
		require.Equal(t, 0, readExit(t, c))

		// The client says nothing: the process closes the connection itself, after a
		// grace period, and ends.
		require.ErrorIs(t, c.ExpectClosed(), io.EOF)
		require.Equal(t, 0, p.wait(t))
		require.Equal(t, "ran\n", p.stdout.String())
	})
}
