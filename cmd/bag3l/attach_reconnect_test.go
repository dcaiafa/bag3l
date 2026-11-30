package main_test

import (
	"io"
	"net"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// cuttable is a proxy to an address that can cut the connections that it carries, as a network that fails
// does, and goes on accepting new ones.
type cuttable struct {
	ln net.Listener

	mu    sync.Mutex
	conns []net.Conn
}

func newCuttable(t *testing.T, target string) *cuttable {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	c := &cuttable{ln: ln}
	t.Cleanup(func() { _ = ln.Close(); c.cut() })
	go func() {
		for {
			down, err := ln.Accept()
			if err != nil {
				return
			}
			up, err := net.Dial("tcp", target)
			if err != nil {
				_ = down.Close()
				continue
			}
			c.mu.Lock()
			c.conns = append(c.conns, down, up)
			c.mu.Unlock()
			go func() { _, _ = io.Copy(up, down); _ = up.Close() }()
			go func() { _, _ = io.Copy(down, up); _ = down.Close() }()
		}
	}()
	return c
}

func (c *cuttable) addr() string { return c.ln.Addr().String() }

// cut closes the connections that the proxy carries.
func (c *cuttable) cut() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, nc := range c.conns {
		_ = nc.Close()
	}
	c.conns = nil
}

// In line mode too, the connection that is lost is told, and reconnect connects again, to the debuggee that
// kept its state: it tells where the program is stopped, the commands work, and quitting lets the program go on.
func TestAttachReconnectsInLineMode(t *testing.T) {
	t.Parallel()
	program := writeFile(t, "prog.b3", attachProgram, 0o644)
	tokenFile := writeFile(t, "token", "an-agreed-token\n", 0o600)
	debuggee := start(t, "--debug-listen=127.0.0.1:0", "--debug-token-file="+tokenFile, program)
	addr, _ := debuggee.startup(t)
	proxy := newCuttable(t, addr)

	attach := &proc{
		cmd:    exec.Command(bag3lBin, "--debug-attach="+proxy.addr(), "--token-file="+tokenFile),
		stdout: newOutput(),
		stderr: newOutput(),
		exited: make(chan struct{}),
	}
	attach.cmd.Stdout, attach.cmd.Stderr = attach.stdout, attach.stderr
	stdin, err := attach.cmd.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, attach.cmd.Start())
	go func() {
		_ = attach.cmd.Wait()
		close(attach.exited)
	}()
	t.Cleanup(func() {
		_ = attach.cmd.Process.Kill()
		<-attach.exited
	})
	stops := func(text string) bool { return strings.Count(text, "Entry, main () at") >= 2 }

	attach.stdout.await(t, attach.exited, "the stop at the entry", func(s string) bool { return strings.Contains(s, "Entry, main () at") })
	proxy.cut()
	attach.stdout.await(t, attach.exited, "the loss of the connection", func(s string) bool {
		return strings.Contains(s, "Lost the connection to the debuggee")
	})
	_, err = io.WriteString(stdin, "reconnect\n")
	require.NoError(t, err)
	attach.stdout.await(t, attach.exited, "the stop again", stops)
	require.Contains(t, attach.stdout.String(), "Connected to the debuggee again\n")

	_, err = io.WriteString(stdin, "next\nquit\n")
	require.NoError(t, err)
	require.NoError(t, stdin.Close())
	require.Equal(t, 0, attach.wait(t), "stderr: %q", attach.stderr.String())
	require.Contains(t, attach.stdout.String(), "Step, main () at")
	require.Equal(t, 0, debuggee.wait(t))
	require.Equal(t, "1\n", debuggee.stdout.String(), "the program went on when the debugger quit")
}
