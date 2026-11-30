package dapserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// maxUnixPath is the longest socket path the system's sockaddr_un holds, without
// its terminating NUL.
var maxUnixPath = len(syscall.RawSockaddrUnix{}.Path) - 1

// openListener opens the listener for a, and returns it with a function that
// removes what the listener left on the file system (the socket file of a Unix
// socket; nothing for TCP), which Close calls after the listener is closed.
//
// The address of the returned listener is the address clients dial: for a Unix
// socket the final path, not the hidden one the socket was bound at.
func openListener(a Address) (net.Listener, func(), error) {
	if a.IsUnix() {
		return listenUnix(a.Path())
	}

	// A peer that disappears without a trace (a network cut, a machine that
	// went away) must not hold the one client slot for the two hours of the
	// system's default keep-alive: it is found after about 25 seconds.
	lc := net.ListenConfig{KeepAliveConfig: net.KeepAliveConfig{
		Enable:   true,
		Idle:     10 * time.Second,
		Interval: 5 * time.Second,
		Count:    3,
	}}
	ln, err := lc.Listen(context.Background(), a.Network(), net.JoinHostPort(a.Host(), strconv.Itoa(a.Port())))
	if err != nil {
		return nil, nil, fmt.Errorf("debugger: cannot listen on %s: %w", a, err)
	}
	return ln, func() {}, nil
}

// addrListener is a listener that reports another address than the one it was
// bound at.
type addrListener struct {
	net.Listener
	addr net.Addr
}

func (l *addrListener) Addr() net.Addr { return l.addr }

// listenUnix creates the Unix domain socket at path with mode 0600, and returns
// a listener on it. The socket is never reachable with another mode, which is
// done without touching the process umask:
//
//  1. A private directory (mode 0700, owned by the caller: os.MkdirTemp) is made
//     next to path, and the socket is bound inside it. A process of another
//     user cannot connect to it there, whatever its mode: connect(2) on a Unix
//     socket needs search permission on every directory of the path, and the
//     directory is closed to everyone else. (Linux checks the same on every
//     system the project targets; see unix(7).)
//  2. While it is still hidden, the socket file is chmod'ed to 0600. bind(2)
//     gave it 0777 &^ umask, which is why the chmod must come first.
//  3. The socket is published under its final name with link(2), which is
//     atomic and fails if the name exists, so it never replaces anything. It
//     is the same inode, already 0600: from the first instant the final name
//     exists, the socket behind it has the final mode. If the file system
//     does not link sockets, rename(2) is used after looking once more for the
//     name.
//  4. The hidden name and directory are removed.
//
// The umask is a property of the whole process: changing it around the bind
// would make every file that another goroutine creates meanwhile more
// restrictive than its author meant, and would not protect against another
// thread that changes it back.
//
// A file already at path is removed only if it is a socket that nobody is
// listening on (a stale one, left by a process that did not clean up): anything
// else is an error. Abstract sockets are refused by ParseAddress.
//
// The cleanup function removes the socket file, if it is still the socket this
// call made.
func listenUnix(path string) (net.Listener, func(), error) {
	if len(path) > maxUnixPath {
		return nil, nil, fmt.Errorf("debugger: socket path %q is longer than the %d bytes a Unix socket allows", path, maxUnixPath)
	}
	err := removeStaleSocket(path)
	if err != nil {
		return nil, nil, err
	}

	hidden, err := os.MkdirTemp(filepath.Dir(path), ".b3s-")
	if err != nil {
		return nil, nil, fmt.Errorf("debugger: cannot create a private directory for the socket: %w", err)
	}
	defer os.RemoveAll(hidden)

	hiddenPath := filepath.Join(hidden, "s")
	if len(hiddenPath) > maxUnixPath {
		return nil, nil, fmt.Errorf("debugger: socket path %q is too long: the socket is created next to it in a private directory of its own, which needs %d bytes, and a Unix socket allows %d",
			path, len(hiddenPath), maxUnixPath)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: hiddenPath, Net: "unix"})
	if err != nil {
		return nil, nil, fmt.Errorf("debugger: cannot create the socket: %w", err)
	}
	ln.SetUnlinkOnClose(false) // The name it would unlink is the hidden one.

	published := false
	defer func() {
		if !published {
			ln.Close()
		}
	}()

	err = os.Chmod(hiddenPath, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("debugger: cannot set the mode of the socket: %w", err)
	}
	err = publishSocket(hiddenPath, path)
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, fmt.Errorf("debugger: socket %s: %w", path, err)
	}
	if info.Mode().Type() != fs.ModeSocket || info.Mode().Perm() != 0o600 {
		// A file system that cannot hold the mode (one that reports every file
		// as 0777). Better no socket than one that anyone can use.
		os.Remove(path)
		return nil, nil, fmt.Errorf("debugger: socket %s: the file system does not keep mode 0600 (it has %v)", path, info.Mode())
	}
	published = true

	cleanup := func() {
		current, err := os.Lstat(path)
		if err == nil && os.SameFile(current, info) {
			os.Remove(path)
		}
	}
	return &addrListener{Listener: ln, addr: &net.UnixAddr{Name: path, Net: "unix"}}, cleanup, nil
}

// publishSocket gives the socket at from its final name to, without ever
// replacing a file that is there.
func publishSocket(from, to string) error {
	err := os.Link(from, to)
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("debugger: socket %s: address already in use", to)
	}

	// The file system does not link sockets (or links are not allowed): rename
	// instead. It replaces what is at the destination, so look once more first.
	_, statErr := os.Lstat(to)
	if statErr == nil {
		return fmt.Errorf("debugger: socket %s: address already in use", to)
	}
	err = os.Rename(from, to)
	if err != nil {
		return fmt.Errorf("debugger: cannot create the socket %s: %w", to, err)
	}
	return nil
}

// removeStaleSocket removes the file at path if it is a socket nobody listens on,
// and does nothing if there is no file. It fails for a file of another kind, and
// for a socket that is in use (or that cannot be told to be stale).
func removeStaleSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("debugger: socket %s: %w", path, err)
	}
	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("debugger: %s exists and is not a socket", path)
	}

	probe, err := net.DialTimeout("unix", path, 250*time.Millisecond)
	if err == nil {
		probe.Close()
		return fmt.Errorf("debugger: socket %s: address already in use", path)
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		// Not "nobody is there": a permission error, a full backlog. Do not guess.
		return fmt.Errorf("debugger: socket %s exists, and whether it is in use cannot be told: %w", path, err)
	}
	err = os.Remove(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("debugger: cannot remove the stale socket %s: %w", path, err)
	}
	return nil
}
