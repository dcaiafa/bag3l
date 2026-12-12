package dapserver_test

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver"
	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/dbgtest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// newOnAddr creates a server on a real address, with the token generated.
func newOnAddr(t *testing.T, addr string, tokenFile string) (*dapserver.Server, *syncBuffer) {
	t.Helper()
	stderr := &syncBuffer{}
	srv, err := dapserver.New(dapserver.Config{
		Engine:    newFakeEngine(debugger.StateWaiting),
		Addr:      addr,
		TokenFile: tokenFile,
		Stderr:    stderr,
		Logf:      t.Logf,
		Sleep:     func(context.Context, time.Duration) {},
	})
	require.NoError(t, err)
	t.Cleanup(func() { srv.Close() })
	return srv, stderr
}

// A real TCP server end to end: the address and the token come from the startup
// line, as a client that launched the debuggee would read them.
func TestServeOverRealTCP(t *testing.T) {
	daptest.CheckLeaks(t)
	srv, stderr := newOnAddr(t, "127.0.0.1:0", "")
	require.NoError(t, srv.Start())

	m := startupLine.FindStringSubmatch(stderr.Lines()[0])
	require.NotNil(t, m)
	addr, token := m[1], m[3]
	require.Equal(t, srv.Addr().String(), addr)

	nc, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	c := daptest.NewClient(t, nc)
	caps := c.Connect(dapwire.AttachArguments{Token: token})
	require.True(t, caps.SupportsConfigurationDoneRequest)
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
	c.ConfigurationDone()
	c.Disconnect(false)
	require.Error(t, c.ExpectClosed())

	// A wrong token over a real socket: answered, and closed.
	bad, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	b := daptest.NewClient(t, bad)
	b.Initialize()
	require.IsType(t, &dap.ErrorResponse{}, b.Call(attachRequest("wrong", false)))
	require.Error(t, b.ExpectClosed())
}

// A real unix socket end to end.
func TestServeOverAUnixSocket(t *testing.T) {
	daptest.CheckLeaks(t)
	path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
	srv, stderr := newOnAddr(t, "unix:"+path, "")
	require.NoError(t, srv.Start())

	m := startupLine.FindStringSubmatch(stderr.Lines()[0])
	require.NotNil(t, m)
	require.Equal(t, "unix:"+path, m[1])

	nc, err := net.Dial("unix", path)
	require.NoError(t, err)
	c := daptest.NewClient(t, nc)
	c.Connect(dapwire.AttachArguments{Token: m[3]})
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
}

// The startup line is exactly one line, which says where the debuggee listens, and
// the token if the debuggee made it up. Nothing is printed before Start.
func TestStartupLine(t *testing.T) {
	t.Run("TCP, generated token", func(t *testing.T) {
		srv, stderr := newOnAddr(t, "127.0.0.1:0", "")
		require.Empty(t, stderr.String(), "New prints nothing")
		require.NoError(t, srv.Start())
		lines := stderr.Lines()
		require.Len(t, lines, 1)
		require.Regexp(t, regexp.MustCompile(`^bag3l: debugger listening on 127\.0\.0\.1:[1-9][0-9]* token=[0-9a-f]{32}$`), lines[0])
		require.True(t, strings.HasSuffix(stderr.String(), "\n"))
	})

	t.Run("a token file: no token in the line", func(t *testing.T) {
		const secret = "file-token-0123456789"
		srv, stderr := newOnAddr(t, "127.0.0.1:0", writeTokenFile(t, secret+"\n"))
		require.NoError(t, srv.Start())
		lines := stderr.Lines()
		require.Len(t, lines, 1)
		require.Equal(t, "bag3l: debugger listening on "+srv.Addr().String(), lines[0])
		require.NotContains(t, stderr.String(), "token")
		require.NotContains(t, stderr.String(), secret)
	})

	t.Run("unix, generated token", func(t *testing.T) {
		path := filepath.Join(dbgtest.ShortTempDir(t), "s")
		srv, stderr := newOnAddr(t, "unix:"+path, "")
		require.NoError(t, srv.Start())
		lines := stderr.Lines()
		require.Len(t, lines, 1)
		require.Regexp(t, regexp.MustCompile("^bag3l: debugger listening on unix:"+regexp.QuoteMeta(path)+` token=[0-9a-f]{32}$`), lines[0])
	})

	t.Run("unix, token file", func(t *testing.T) {
		path := filepath.Join(dbgtest.ShortTempDir(t), "s")
		srv, stderr := newOnAddr(t, "unix:"+path, writeTokenFile(t, "secret\n"))
		require.NoError(t, srv.Start())
		require.Equal(t, []string{"bag3l: debugger listening on unix:" + path}, stderr.Lines())
	})

	t.Run("IPv6 loopback", func(t *testing.T) {
		probe, err := net.Listen("tcp6", "[::1]:0")
		if err != nil {
			t.Skipf("no IPv6 loopback: %v", err)
		}
		probe.Close()
		srv, stderr := newOnAddr(t, "[::1]:0", writeTokenFile(t, "secret\n"))
		require.NoError(t, srv.Start())
		lines := stderr.Lines()
		require.Len(t, lines, 1)
		require.Regexp(t, `^bag3l: debugger listening on \[::1\]:[1-9][0-9]*$`, lines[0])
	})

	t.Run("a relative socket path is printed absolute", func(t *testing.T) {
		dir := dbgtest.ShortTempDir(t)
		t.Chdir(dir)
		srv, stderr := newOnAddr(t, "unix:rel.sock", writeTokenFile(t, "secret\n"))
		require.NoError(t, srv.Start())
		resolved, err := filepath.EvalSymlinks(dir)
		require.NoError(t, err)
		lines := stderr.Lines()
		require.Len(t, lines, 1)
		got := strings.TrimPrefix(lines[0], "bag3l: debugger listening on unix:")
		gotResolved, err := filepath.EvalSymlinks(filepath.Dir(got))
		require.NoError(t, err)
		require.Equal(t, resolved, gotResolved)
		require.Equal(t, "rel.sock", filepath.Base(got))
		require.True(t, filepath.IsAbs(got))
	})
}

// An address that is not loopback gets a warning, a separate line before the startup
// line, so that the startup line stays the last.
func TestNonLoopbackWarning(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:0"} {
		t.Run(addr, func(t *testing.T) {
			srv, stderr := newOnAddr(t, addr, "")
			require.NoError(t, srv.Start())
			lines := stderr.Lines()
			require.Len(t, lines, 2)

			port := srv.Addr().(*net.TCPAddr).Port
			require.Equal(t,
				fmt.Sprintf("bag3l: warning: debugger listening on 0.0.0.0:%d, which is not a loopback address: "+
					"anyone who can reach it and has the token controls this process", port),
				lines[0])
			require.Regexp(t, fmt.Sprintf(`^bag3l: debugger listening on 0\.0\.0\.0:%d token=[0-9a-f]{32}$`, port), lines[1])
		})
	}

	t.Run("IPv6 wildcard", func(t *testing.T) {
		probe, err := net.Listen("tcp6", "[::1]:0")
		if err != nil {
			t.Skipf("no IPv6: %v", err)
		}
		probe.Close()
		srv, stderr := newOnAddr(t, "[::]:0", "")
		require.NoError(t, srv.Start())
		lines := stderr.Lines()
		require.Len(t, lines, 2)
		require.Contains(t, lines[0], "warning")
		require.Contains(t, lines[0], "[::]:")
		require.Regexp(t, `^bag3l: debugger listening on \[::\]:[1-9][0-9]* token=`, lines[1])
	})

	t.Run("not for the loopback, nor for a unix socket", func(t *testing.T) {
		for _, addr := range []string{"127.0.0.1:0", "localhost:0", "0", "unix:" + filepath.Join(dbgtest.ShortTempDir(t), "s")} {
			srv, stderr := newOnAddr(t, addr, "")
			require.NoError(t, srv.Start())
			require.Len(t, stderr.Lines(), 1, addr)
			require.NoError(t, srv.Close())
		}
	})
}

func TestStartAndClose(t *testing.T) {
	t.Run("Start twice", func(t *testing.T) {
		srv, stderr := newOnAddr(t, "127.0.0.1:0", "")
		require.NoError(t, srv.Start())
		require.ErrorIs(t, srv.Start(), dapserver.ErrStarted)
		require.Len(t, stderr.Lines(), 1, "the line is printed once")
	})

	t.Run("Start after Close", func(t *testing.T) {
		srv, stderr := newOnAddr(t, "127.0.0.1:0", "")
		require.NoError(t, srv.Close())
		require.ErrorIs(t, srv.Start(), dapserver.ErrClosed)
		require.Empty(t, stderr.String())
	})

	t.Run("Close is idempotent and can be called from several goroutines", func(t *testing.T) {
		srv, _ := newOnAddr(t, "127.0.0.1:0", "")
		require.NoError(t, srv.Start())
		var wg sync.WaitGroup
		errs := make(chan error, 8)
		for range 8 {
			wg.Go(func() { errs <- srv.Close() })
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}
		require.NoError(t, srv.Close())
	})

	t.Run("Close without Start", func(t *testing.T) {
		srv, _ := newOnAddr(t, "127.0.0.1:0", "")
		addr := srv.Addr().String()
		require.NoError(t, srv.Close())
		_, err := net.Dial("tcp", addr)
		require.Error(t, err, "the port is closed")
	})

	t.Run("the port is closed after Close", func(t *testing.T) {
		srv, _ := newOnAddr(t, "127.0.0.1:0", "")
		require.NoError(t, srv.Start())
		addr := srv.Addr().String()
		require.NoError(t, srv.Close())
		_, err := net.Dial("tcp", addr)
		require.Error(t, err)
	})
}

// A unix socket has mode 0600, from the first moment it can be reached, and is
// removed when the server is closed.
func TestUnixSocketMode(t *testing.T) {
	dir := dbgtest.ShortTempDir(t)
	path := filepath.Join(dir, "dbg.sock")
	srv, _ := newOnAddr(t, "unix:"+path, "")

	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.Equal(t, fs.ModeSocket, info.Mode().Type())
	require.Equal(t, fs.FileMode(0o600), info.Mode().Perm(), "the socket must be usable by its owner only")
	require.Equal(t, path, srv.Addr().String())
	require.Equal(t, "unix", srv.Addr().Network())

	// Nothing is left next to it: the private directory the socket is made in is gone.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "dbg.sock", entries[0].Name())

	require.NoError(t, srv.Start())
	require.NoError(t, srv.Close())
	_, err = os.Lstat(path)
	require.ErrorIs(t, err, fs.ErrNotExist, "Close removes the socket")
}

// bind creates a socket with mode 0777 &^ umask, which is more than 0600 for any
// ordinary umask, so the mode has to be set before anyone can reach the socket.
// Whenever the socket can be seen at its final name it has mode 0600: a watcher
// that looks as fast as it can, while sockets are made and removed, never sees
// another mode, and the only other thing it sees in the directory is the private
// directory that the socket is made in, which is closed to everybody else.
func TestUnixSocketIsNeverSeenWithAnotherMode(t *testing.T) {
	dir := dbgtest.ShortTempDir(t)
	path := filepath.Join(dir, "dbg.sock")

	var stop atomic.Bool
	var seen, bad atomic.Int64
	var wrong atomic.Value
	var wg sync.WaitGroup
	wg.Go(func() {
		for !stop.Load() {
			info, err := os.Lstat(path)
			if err != nil {
				continue
			}
			seen.Add(1)
			if info.Mode().Perm() != 0o600 || info.Mode().Type() != fs.ModeSocket {
				bad.Add(1)
				wrong.Store(info.Mode().String())
			}
		}
	})
	// A second watcher looks at the directory for anything else that appears in it:
	// the private directory is the only other thing, and it is mode 0700.
	var badDir atomic.Value
	wg.Go(func() {
		for !stop.Load() {
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.Name() == "dbg.sock" {
					continue
				}
				info, err := e.Info()
				if err != nil {
					continue
				}
				if !info.IsDir() || info.Mode().Perm() != 0o700 {
					badDir.Store(fmt.Sprintf("%s %v", e.Name(), info.Mode()))
				}
			}
		}
	})

	for range 300 {
		srv, err := dapserver.New(dapserver.Config{
			Engine: newFakeEngine(debugger.StateWaiting),
			Addr:   "unix:" + path,
		})
		require.NoError(t, err)
		require.NoError(t, srv.Close())
	}
	stop.Store(true)
	wg.Wait()

	require.Zero(t, bad.Load(), "the socket was seen with mode %v", wrong.Load())
	require.Nil(t, badDir.Load(), "something that is not private appeared next to the socket: %v", badDir.Load())
	t.Logf("the watcher saw the socket %d times", seen.Load())
}

// A stale socket file, which a process that was killed left, is replaced. Nothing
// else is: a file that is not a socket, and a socket that is in use, are errors, and
// are left alone.
func TestUnixSocketAtAnExistingPath(t *testing.T) {
	newServer := func(path string) (*dapserver.Server, error) {
		return dapserver.New(dapserver.Config{
			Engine: newFakeEngine(debugger.StateWaiting),
			Addr:   "unix:" + path,
		})
	}

	t.Run("a stale socket is replaced", func(t *testing.T) {
		path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
		stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
		require.NoError(t, err)
		stale.SetUnlinkOnClose(false)
		require.NoError(t, stale.Close()) // The file stays, and nobody listens.
		_, err = os.Lstat(path)
		require.NoError(t, err)

		srv, err := newServer(path)
		require.NoError(t, err)
		defer srv.Close()
		info, err := os.Lstat(path)
		require.NoError(t, err)
		require.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
		nc, err := net.Dial("unix", path)
		require.NoError(t, err, "the new socket works")
		nc.Close()
	})

	t.Run("a file that is not a socket is an error and is left alone", func(t *testing.T) {
		path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
		require.NoError(t, os.WriteFile(path, []byte("precious"), 0o644))
		_, err := newServer(path)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a socket")
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, "precious", string(content))
	})

	t.Run("a directory is an error", func(t *testing.T) {
		path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
		require.NoError(t, os.Mkdir(path, 0o700))
		_, err := newServer(path)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a socket")
	})

	t.Run("a socket that is in use is an error and keeps working", func(t *testing.T) {
		path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
		live, err := net.Listen("unix", path)
		require.NoError(t, err)
		defer live.Close()
		accepted := make(chan struct{}, 4)
		go func() {
			for {
				nc, err := live.Accept()
				if err != nil {
					return
				}
				nc.Close()
				accepted <- struct{}{}
			}
		}()

		_, err = newServer(path)
		require.Error(t, err)
		require.Contains(t, err.Error(), "already in use")

		nc, err := net.Dial("unix", path)
		require.NoError(t, err, "the socket that was in use still is")
		nc.Close()
	})

	t.Run("a symbolic link at the path is an error", func(t *testing.T) {
		dir := dbgtest.ShortTempDir(t)
		target := filepath.Join(dir, "target")
		require.NoError(t, os.WriteFile(target, []byte("x"), 0o600))
		path := filepath.Join(dir, "dbg.sock")
		require.NoError(t, os.Symlink(target, path))
		_, err := newServer(path)
		require.Error(t, err)
		content, err := os.ReadFile(target)
		require.NoError(t, err)
		require.Equal(t, "x", string(content))
	})
}

func TestUnixSocketPathErrors(t *testing.T) {
	// The longest path a Unix socket holds, without the terminator.
	maxUnixPath := len(syscall.RawSockaddrUnix{}.Path) - 1

	newServer := func(path string) error {
		srv, err := dapserver.New(dapserver.Config{
			Engine: newFakeEngine(debugger.StateWaiting),
			Addr:   "unix:" + path,
		})
		if err == nil {
			srv.Close()
		}
		return err
	}

	t.Run("a directory that does not exist", func(t *testing.T) {
		require.Error(t, newServer(filepath.Join(dbgtest.ShortTempDir(t), "no", "such", "dir", "s")))
	})

	t.Run("a path that is too long", func(t *testing.T) {
		// One byte past what a Unix socket allows, whatever the length of the base.
		base := dbgtest.ShortTempDir(t)
		path := base + "/" + strings.Repeat("d", maxUnixPath+1-len(base)-1)
		require.Len(t, path, maxUnixPath+1)

		err := newServer(path)
		require.Error(t, err)
		require.Contains(t, err.Error(), "longer than")
	})

	t.Run("a path that fits, whose private directory does not", func(t *testing.T) {
		// The socket is made next to its path, in a private directory of its own whose
		// name (".b3s-" and up to 10 digits) is added to the directory of the path.
		// A directory of maxUnixPath-2 bytes makes the path, which adds "/s", fit
		// exactly, and the socket in the private directory never.
		base := dbgtest.ShortTempDir(t)
		dir := base + "/" + strings.Repeat("d", maxUnixPath-2-len(base)-1)
		require.NoError(t, os.MkdirAll(dir, 0o700))
		path := filepath.Join(dir, "s")
		require.Len(t, path, maxUnixPath)

		err := newServer(path)
		require.Error(t, err)
		require.Contains(t, err.Error(), "too long")
	})

	t.Run("a socket in a directory that cannot be written", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write anywhere")
		}
		dir := dbgtest.ShortTempDir(t)
		require.NoError(t, os.Chmod(dir, 0o500))
		defer os.Chmod(dir, 0o700)
		require.Error(t, newServer(filepath.Join(dir, "s")))
	})
}

// Close removes the socket file only if it is still the one the server made.
func TestCloseLeavesAnotherFileAlone(t *testing.T) {
	path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
	srv, _ := newOnAddr(t, "unix:"+path, "")
	require.NoError(t, srv.Start())

	// Somebody replaced the socket with a file of their own.
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.WriteFile(path, []byte("not ours"), 0o600))

	require.NoError(t, srv.Close())
	content, err := os.ReadFile(path)
	require.NoError(t, err, "Close removed a file that the server did not make")
	require.Equal(t, "not ours", string(content))
}

// Two servers on the same socket path: the second is refused, and the first is
// undisturbed, including by the second's cleanup. (The second finds out that the
// socket is in use by connecting to it, which the first sees as a connection: it is
// refused if a client is attached, as here, and costs nothing.)
func TestTwoServersOnOneSocket(t *testing.T) {
	daptest.CheckLeaks(t)
	path := filepath.Join(dbgtest.ShortTempDir(t), "dbg.sock")
	first, stderr := newOnAddr(t, "unix:"+path, "")
	require.NoError(t, first.Start())

	m := startupLine.FindStringSubmatch(stderr.Lines()[0])
	nc, err := net.Dial("unix", path)
	require.NoError(t, err)
	c := daptest.NewClient(t, nc)
	c.Connect(dapwire.AttachArguments{Token: m[3]})

	_, err = dapserver.New(dapserver.Config{
		Engine: newFakeEngine(debugger.StateWaiting),
		Addr:   "unix:" + path,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "already in use")

	// The first server, and its client, go on, and its socket is still there.
	require.Equal(t, dapwire.StateWaiting, c.Status().State)
	info, err := os.Lstat(path)
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
}
