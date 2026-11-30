package launch

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// maxSocketDir is the longest directory that the socket of the debuggee can be in. The
// debuggee binds the socket in a hidden directory next to its path first (listenUnix in
// internal/debugger/dapserver), which is ".b3s-" and up to ten digits, and what has to
// fit in an address of a Unix socket (a little over 100 bytes) is the directory and
// "/.b3s-4294967295/s".
const maxSocketDir = len(syscall.RawSockaddrUnix{}.Path) - 1 - len("/.b3s-4294967295/s")

// privateDir is the directory that the debuggee and its debugger meet in (spec 4,
// "Launch"): only the user can enter it, and it has the token file and the socket.
type privateDir struct {
	path      string
	sock      string
	tokenFile string
	token     string
}

// Path is the directory, which is absolute, Sock is where the debuggee listens, TokenFile
// is the file with the token, and Token is the token.
func (d *privateDir) Path() string      { return d.path }
func (d *privateDir) Sock() string      { return d.sock }
func (d *privateDir) TokenFile() string { return d.tokenFile }
func (d *privateDir) Token() string     { return d.token }

// newPrivateDir creates the directory, with the token file in it: under $XDG_RUNTIME_DIR,
// or else in the temporary directory of the system, or, if its path is too long for a
// socket in it (that of macOS is), in /tmp. The error says why each failed, if all did.
func newPrivateDir() (*privateDir, error) {
	var bases []string
	xdg := os.Getenv("XDG_RUNTIME_DIR")
	if xdg != "" {
		bases = append(bases, xdg)
	}
	bases = append(bases, os.TempDir(), "/tmp")

	var failures []error
	for _, base := range bases {
		d, err := makePrivateDir(base)
		if err == nil {
			return d, nil
		}
		failures = append(failures, err)
	}
	return nil, fmt.Errorf("cannot create a private directory for the debuggee (a short $XDG_RUNTIME_DIR or $TMPDIR helps): %w",
		errors.Join(failures...))
}

// makePrivateDir creates a directory in base, or fails and leaves nothing behind.
func makePrivateDir(base string) (d *privateDir, err error) {
	path, err := os.MkdirTemp(base, "b3d-")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(path)
		}
	}()
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if len(path) > maxSocketDir {
		return nil, fmt.Errorf("%s: the socket would be in %s, which is longer than the %d bytes that a Unix socket allows",
			base, path, maxSocketDir)
	}
	err = os.Chmod(path, 0o700) // MkdirTemp's mode goes through the umask.
	if err != nil {
		return nil, err
	}

	token, err := newToken()
	if err != nil {
		return nil, err
	}
	d = &privateDir{
		path:      path,
		sock:      filepath.Join(path, "sock"),
		tokenFile: filepath.Join(path, "token"),
		token:     token,
	}
	err = os.WriteFile(d.tokenFile, []byte(token+"\n"), 0o600)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// newToken returns a session token: 128 random bits, hex encoded (spec 4).
func newToken() (string, error) {
	var raw [16]byte
	_, err := rand.Read(raw[:])
	if err != nil {
		return "", fmt.Errorf("cannot generate a session token: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
