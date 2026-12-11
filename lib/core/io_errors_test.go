package core_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// newIOFile returns an IOFile on a new file that holds text, positioned at its start.
func newIOFile(t *testing.T, text string) *core.IOFile {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "f.txt"))
	require.NoError(t, err)
	t.Cleanup(func() { f.Close() })
	_, err = f.WriteString(text)
	require.NoError(t, err)
	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)
	return &core.IOFile{File: f}
}

// requireIOError requires that err is an error.IO that wraps cause.
func requireIOError(t *testing.T, err error, cause error) {
	t.Helper()
	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.Same(t, core.IOErrorType, rerr.ErrType())
	require.ErrorIs(t, err, cause)
}

// failingReader and failingWriter are the other end of a copy, which is not a file.
type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

// standIn is not a stream value, but it gives its file to a process, as the writer that
// the debugger forwards the standard error through does (GetNativeWriter), and its Read
// and Write do more than touch the file: they record what goes through.
type standIn struct {
	file        *os.File
	read, wrote bytes.Buffer
}

func (s *standIn) Read(p []byte) (int, error) {
	n, err := s.file.Read(p)
	s.read.Write(p[:n])
	return n, err
}

func (s *standIn) Write(p []byte) (int, error) {
	s.wrote.Write(p)
	return s.file.Write(p)
}

func (s *standIn) GetNativeReader() io.Reader { return s.file }
func (s *standIn) GetNativeWriter() io.Writer { return s.file }

func TestIOFileErrors(t *testing.T) {
	empty := newIOFile(t, "")
	_, err := empty.Read(make([]byte, 1))
	require.Same(t, io.EOF, err)

	// The file was closed, which fails each of its methods that io can call.
	f := newIOFile(t, "hello")
	require.NoError(t, f.Close())

	_, err = f.Read(make([]byte, 1))
	requireIOError(t, err, os.ErrClosed)
	_, err = f.Write([]byte("x"))
	requireIOError(t, err, os.ErrClosed)
	_, err = f.WriteString("x")
	requireIOError(t, err, os.ErrClosed)
}

// io.Copy calls ReadFrom or WriteTo, so a copy between two files, either of which is
// closed, is an I/O error as well.
func TestIOFileCopyBetweenFiles(t *testing.T) {
	src, dst := newIOFile(t, "hello"), newIOFile(t, "")
	n, err := io.Copy(dst, src)
	require.NoError(t, err)
	require.EqualValues(t, 5, n)
	_, err = dst.Seek(0, io.SeekStart)
	require.NoError(t, err)
	data, err := io.ReadAll(dst)
	require.NoError(t, err)
	require.Equal(t, "hello", string(data))

	closed := newIOFile(t, "")
	require.NoError(t, closed.Close())
	_, err = io.Copy(closed, newIOFile(t, "hello"))
	requireIOError(t, err, os.ErrClosed)
	_, err = io.Copy(newIOFile(t, ""), closed)
	requireIOError(t, err, os.ErrClosed)
}

// A file classifies only its own errors: the error of the other end of a copy is returned
// as it is, an error of Bag3l code with its type and a Go error as a plain error.
func TestIOFileCopyReturnsTheErrorOfTheOtherEnd(t *testing.T) {
	plain := errors.New("plain")
	typed := vm.NewError(vm.NewErrorType("typed", nil), "detail", nil)

	for _, err := range []error{plain, typed} {
		_, got := io.Copy(failingWriter{err}, newIOFile(t, "hello"))
		require.Same(t, err, got)

		_, got = io.Copy(newIOFile(t, ""), failingReader{err})
		require.Same(t, err, got)
	}
}

// A value that is not a file is copied to, and from, through its own Write and Read, also
// when it hands a file to a process: only a file hands the copy to the *os.File.
func TestIOFileCopyUsesTheWriteAndReadOfTheOtherEnd(t *testing.T) {
	out := &standIn{file: newIOFile(t, "").File}
	_, err := io.Copy(out, newIOFile(t, "hello"))
	require.NoError(t, err)
	require.Equal(t, "hello", out.wrote.String())

	in := &standIn{file: newIOFile(t, "world").File}
	_, err = io.Copy(newIOFile(t, ""), in)
	require.NoError(t, err)
	require.Equal(t, "world", in.read.String())
}

// IOWriter classifies the errors of a writer that is not a stream value, and writes a
// file through an IOFile.
func TestIOWriter(t *testing.T) {
	cause := errors.New("disk full")
	_, err := core.IOWriter(failingWriter{cause}).Write([]byte("x"))
	requireIOError(t, err, cause)

	f := newIOFile(t, "")
	require.NoError(t, f.Close())
	w := core.IOWriter(f.File)
	_, err = w.Write([]byte("x"))
	requireIOError(t, err, os.ErrClosed)
	_, err = io.Copy(w, newIOFile(t, "hello"))
	requireIOError(t, err, os.ErrClosed)
}
