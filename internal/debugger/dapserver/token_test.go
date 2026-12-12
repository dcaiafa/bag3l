package dapserver_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

var startupLine = regexp.MustCompile(`^bag3l: debugger listening on (\S+?)( token=([0-9a-f]{32}))?$`)

// noSleep is a Sleep that does not wait: a test that makes the server pause after a
// failed attempt, over a real or an in-memory listener, does not wait for it.
var noSleep = withSleep(func(context.Context, time.Duration) {})

// A generated token is 128 random bits in hex, printed in the startup line, and
// is different for every server.
func TestGeneratedTokenIsHexAndDiffersBetweenServers(t *testing.T) {
	seen := map[string]bool{}
	for range 5 {
		stderr := &syncBuffer{}
		srv, err := dapserver.New(dapserver.Config{
			Engine: newFakeEngine(debugger.StateWaiting),
			Addr:   "127.0.0.1:0",
			Stderr: stderr,
		})
		require.NoError(t, err)
		require.NoError(t, srv.Start())
		require.NoError(t, srv.Close())

		lines := stderr.Lines()
		require.Len(t, lines, 1)
		m := startupLine.FindStringSubmatch(lines[0])
		require.NotNil(t, m, "startup line %q", lines[0])
		token := m[3]
		require.Len(t, token, 32)
		require.False(t, seen[token], "token %s was generated twice", token)
		seen[token] = true
	}
}

// The token of a file is its content, less one trailing newline, and only one:
// the right token attaches, and the nearest wrong one does not.
func TestTokenFileContentIsTheToken(t *testing.T) {
	tests := []struct {
		name    string
		content string
		token   string
		wrong   string
	}{
		{"no newline", "s3cret", "s3cret", "s3cret\n"},
		{"LF", "s3cret\n", "s3cret", "s3cret\n"},
		{"CRLF", "s3cret\r\n", "s3cret", "s3cret\r\n"},
		{"only one LF is removed", "s3cret\n\n", "s3cret\n", "s3cret"},
		{"only one CRLF is removed", "s3cret\r\n\r\n", "s3cret\r\n", "s3cret"},
		{"a lone CR is part of the token", "s3cret\r", "s3cret\r", "s3cret"},
		{"spaces are part of the token", "  s3 cret \n", "  s3 cret ", "s3 cret"},
		{"unicode", "pässwörd-日本\n", "pässwörd-日本", "passwörd-日本"},
		{"a 4 KiB token", strings.Repeat("a", 4000) + "\n", strings.Repeat("a", 4000), strings.Repeat("a", 3999)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := startServer(t, withToken(tt.token), withTokenFile(tt.content), noSleep)

			wrong := h.dial()
			wrong.Initialize()
			resp := wrong.Call(attachRequest(tt.wrong, false))
			_, isErr := resp.(*dap.ErrorResponse)
			require.True(t, isErr, "the wrong token %q attached", tt.wrong)
			require.Error(t, wrong.ExpectClosed())

			good := h.dial()
			good.Connect(dapwire.AttachArguments{Token: tt.token})
			good.Disconnect(false)
		})
	}
}

// The token file is refused unless it is a regular file that only its owner can
// use, and its content is a usable token. The message names the file and says
// what to do, and never says what the file holds.
func TestTokenFileIsRefused(t *testing.T) {
	const secret = "TOPSECRETTOKEN"
	tests := []struct {
		name    string
		content string
		mode    os.FileMode
		want    string
	}{
		{"readable by group", secret, 0o640, "chmod 600"},
		{"writable by group", secret, 0o620, "chmod 600"},
		{"readable by others", secret, 0o644, "chmod 600"},
		{"writable by others", secret, 0o602, "chmod 600"},
		{"world readable and writable", secret, 0o666, "chmod 600"},
		{"everything", secret, 0o777, "chmod 600"},
		{"group can execute", secret, 0o610, "chmod 600"},
		{"empty", "", 0o600, "token is empty"},
		{"only a newline", "\n", 0o600, "token is empty"},
		{"only a CRLF", "\r\n", 0o600, "token is empty"},
		{"larger than 4 KiB", strings.Repeat("a", 5000), 0o600, "larger than"},
		{"not UTF-8", "abc\xff\xfedef", 0o600, "not valid UTF-8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "token")
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0o600))
			require.NoError(t, os.Chmod(path, tt.mode)) // WriteFile is subject to the umask.

			_, err := dapserver.New(dapserver.Config{
				Engine:    newFakeEngine(debugger.StateWaiting),
				Listener:  daptest.NewListener(),
				TokenFile: path,
			})
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.want)
			require.Contains(t, err.Error(), path)
			require.NotContains(t, err.Error(), secret)
		})
	}
}

// The modes that only the owner can use are accepted, whatever the owner's other
// bits are.
func TestTokenFileOwnerOnlyModesAreAccepted(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o400, 0o700, 0o500} {
		t.Run(mode.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "token")
			require.NoError(t, os.WriteFile(path, []byte("tok\n"), 0o600))
			require.NoError(t, os.Chmod(path, mode))
			srv, err := dapserver.New(dapserver.Config{
				Engine:    newFakeEngine(debugger.StateWaiting),
				Listener:  daptest.NewListener(),
				TokenFile: path,
			})
			require.NoError(t, err)
			require.NoError(t, srv.Close())
		})
	}
}

func TestTokenFileThatIsNotAFile(t *testing.T) {
	dir := t.TempDir()
	newServer := func(path string) error {
		srv, err := dapserver.New(dapserver.Config{
			Engine:    newFakeEngine(debugger.StateWaiting),
			Listener:  daptest.NewListener(),
			TokenFile: path,
		})
		if err == nil {
			srv.Close()
		}
		return err
	}

	t.Run("missing", func(t *testing.T) {
		err := newServer(filepath.Join(dir, "nothing"))
		require.Error(t, err)
		require.Contains(t, err.Error(), "nothing")
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("a directory", func(t *testing.T) {
		sub := filepath.Join(dir, "adir")
		require.NoError(t, os.Mkdir(sub, 0o700))
		err := newServer(sub)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a regular file")
	})

	t.Run("a FIFO is refused and does not hang", func(t *testing.T) {
		fifo := filepath.Join(dir, "fifo")
		require.NoError(t, syscall.Mkfifo(fifo, 0o600))
		err := newServer(fifo)
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a regular file")
	})

	t.Run("a device", func(t *testing.T) {
		err := newServer("/dev/null")
		require.Error(t, err)
		require.Contains(t, err.Error(), "not a regular file")
	})
}

// A symbolic link is followed, and the mode that counts is the one of the file it
// points to: that is the file whose content is trusted.
func TestTokenFileSymlinks(t *testing.T) {
	dir := t.TempDir()
	newServer := func(path string) error {
		srv, err := dapserver.New(dapserver.Config{
			Engine:    newFakeEngine(debugger.StateWaiting),
			Listener:  daptest.NewListener(),
			TokenFile: path,
		})
		if err == nil {
			srv.Close()
		}
		return err
	}

	private := filepath.Join(dir, "private")
	require.NoError(t, os.WriteFile(private, []byte("tok\n"), 0o600))
	shared := filepath.Join(dir, "shared")
	require.NoError(t, os.WriteFile(shared, []byte("tok\n"), 0o600))
	require.NoError(t, os.Chmod(shared, 0o644))

	toPrivate := filepath.Join(dir, "to-private")
	require.NoError(t, os.Symlink(private, toPrivate))
	toShared := filepath.Join(dir, "to-shared")
	require.NoError(t, os.Symlink(shared, toShared))
	dangling := filepath.Join(dir, "dangling")
	require.NoError(t, os.Symlink(filepath.Join(dir, "gone"), dangling))

	require.NoError(t, newServer(toPrivate), "a link to a private file is fine")

	err := newServer(toShared)
	require.Error(t, err, "the target's mode is what counts, not the link's")
	require.Contains(t, err.Error(), "chmod 600")

	require.Error(t, newServer(dangling))
}

// A server whose token file is refused has opened nothing: no socket, no file.
func TestNewThatFailsLeavesNothingBehind(t *testing.T) {
	dir := dbgtest.ShortTempDir(t)
	sock := filepath.Join(dir, "dbg.sock")
	bad := filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(bad, []byte("tok"), 0o600))
	require.NoError(t, os.Chmod(bad, 0o644))

	_, err := dapserver.New(dapserver.Config{
		Engine:    newFakeEngine(debugger.StateWaiting),
		Addr:      "unix:" + sock,
		TokenFile: bad,
	})
	require.Error(t, err)

	_, statErr := os.Lstat(sock)
	require.ErrorIs(t, statErr, os.ErrNotExist, "the socket was created before the token was checked")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	require.Equal(t, []string{"token"}, names)
}
