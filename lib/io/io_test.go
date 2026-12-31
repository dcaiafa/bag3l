package io_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/file"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// run runs src with the standard streams that setup installs, which is called with the VM
// before it runs, and returns the error of the run.
func run(t *testing.T, src string, setup func(m *vm.VM)) error {
	t.Helper()
	m := vm.NewVM(btesting.CompileSource(t, src))
	libio.SetStdout(m, io.Discard)
	setup(m)
	return m.Run(nil)
}

// requireIOError requires that err is an error.IO with the message.
func requireIOError(t *testing.T, err error, message string) {
	t.Helper()
	var rerr *vm.RuntimeError
	require.ErrorAs(t, err, &rerr)
	require.Same(t, core.IOErrorType, rerr.ErrType())
	require.Equal(t, message, rerr.Message())
}

// useClosedFile replaces the file of a standard stream with one that is closed, until
// the end of the test, and returns the name of the file.
func useClosedFile(t *testing.T, stream *core.IOFile) string {
	t.Helper()
	closed, err := os.CreateTemp(t.TempDir(), "closed")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	original := stream.File
	stream.File = closed
	t.Cleanup(func() { stream.File = original })
	return closed.Name()
}

// A writer that a host installs as the standard output or error of a VM is not a
// vm.Writer: its errors become error.IO, with the text of the writer's error.
func TestPlainWriterErrorsAreIO(t *testing.T) {
	// A plain writer, which is not a vm.Writer, whose Write fails with cause: the write
	// end of a pipe that the read end has closed with it.
	cause := errors.New("disk full")
	readEnd, w := io.Pipe()
	require.NoError(t, readEnd.CloseWithError(cause))

	t.Run("stdout", func(t *testing.T) {
		err := run(t, `print("x")`, func(m *vm.VM) { libio.SetStdout(m, w) })
		requireIOError(t, err, "disk full")
		require.ErrorIs(t, err, cause)
	})
	t.Run("stderr", func(t *testing.T) {
		err := run(t, `log("x")`, func(m *vm.VM) { libio.SetStderr(m, w) })
		requireIOError(t, err, "disk full")
		require.ErrorIs(t, err, cause)
	})
}

// The standard input, output and error of the program are streams: they return the
// errors of their file as error.IO themselves, and the consumers do not classify them.
func TestStandardStreamErrorsAreIO(t *testing.T) {
	t.Run("stdin", func(t *testing.T) {
		name := useClosedFile(t, libio.DefaultStdin.IOFile())
		err := run(t, `read(io.in())`, func(m *vm.VM) {})
		requireIOError(t, err, "read "+name+": file already closed")
	})
	t.Run("stdout", func(t *testing.T) {
		name := useClosedFile(t, libio.DefaultOut.IOFile())
		err := run(t, `print("x")`, func(m *vm.VM) { libio.SetStdout(m, libio.DefaultOut) })
		requireIOError(t, err, "write "+name+": file already closed")
	})
	t.Run("stderr", func(t *testing.T) {
		name := useClosedFile(t, libio.DefaultErr.IOFile())
		err := run(t, `log("x")`, func(m *vm.VM) {})
		requireIOError(t, err, "write "+name+": file already closed")
	})
}

// The standard streams have one direction each.
func TestStandardStreamsHaveOneDirection(t *testing.T) {
	require.True(t, vm.ReaderType.Is(libio.DefaultStdin))
	require.False(t, vm.WriterType.Is(libio.DefaultStdin))

	for _, stream := range []vm.Value{libio.DefaultOut, libio.DefaultErr} {
		require.True(t, vm.WriterType.Is(stream))
		require.False(t, vm.ReaderType.Is(stream))
	}
}

// The writers of the standard output and error can be called: a call writes a reader
// to the file, and gives the number of bytes. What is not a reader is a fault.
func TestStandardWritersCanBeCalled(t *testing.T) {
	for _, tc := range []struct {
		name string
		file *core.IOFile
	}{
		{"out", libio.DefaultOut.IOFile()},
		{"err", libio.DefaultErr.IOFile()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := os.CreateTemp(t.TempDir(), "stream")
			require.NoError(t, err)
			t.Cleanup(func() { f.Close() })
			original := tc.file.File
			tc.file.File = f
			t.Cleanup(func() { tc.file.File = original })

			setup := func(m *vm.VM) { libio.SetStdout(m, libio.DefaultOut) }
			err = run(t, `
				import "io"
				var w = io.`+tc.name+`()
				var n = w("hello\n")
				w(Str(n))
			`, setup)
			require.NoError(t, err)

			written, err := os.ReadFile(f.Name())
			require.NoError(t, err)
			require.Equal(t, "hello\n6", string(written))

			err = run(t, `
				import "io"
				io.`+tc.name+`()(1)
			`, setup)
			require.ErrorIs(t, err, core.ErrWriterCallUsage)
		})
	}
}

// writeProbe is a file that is written as the standard output is, and records
// whether what was written to it went through its own methods.
type writeProbe struct {
	core.IOFileWriter
	used bool
}

func (p *writeProbe) Write(b []byte) (int, error) {
	p.used = true
	return p.IOFileWriter.Write(b)
}

func (p *writeProbe) ReadFrom(r io.Reader) (int64, error) {
	p.used = true
	return p.IOFileWriter.ReadFrom(r)
}

// A copy from a file to the standard output is left to the *os.File, which can
// use the kernel for it.
func TestCopyToStandardOutputIsBetweenFiles(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "out")
	require.NoError(t, err)
	t.Cleanup(func() { out.Close() })
	original := libio.DefaultOut.IOFile().File
	libio.DefaultOut.IOFile().File = out
	t.Cleanup(func() { libio.DefaultOut.IOFile().File = original })

	name := filepath.Join(t.TempDir(), "in")
	require.NoError(t, os.WriteFile(name, []byte("hello"), 0o600))
	in, err := os.Open(name)
	require.NoError(t, err)
	t.Cleanup(func() { in.Close() })

	probe := &writeProbe{IOFileWriter: libio.DefaultOut.IOFileWriter}
	_, err = io.Copy(probe, &core.IOFile{File: in})
	require.NoError(t, err)
	require.False(t, probe.used)

	written, err := os.ReadFile(out.Name())
	require.NoError(t, err)
	require.Equal(t, "hello", string(written))
}

// The writer that a host installs as the standard output is a core.WriterBase,
// which does not keep a copy from a file to a file from being left to the
// *os.File.
func TestCopyToWriterBase(t *testing.T) {
	// newFiles returns a file that holds "hello", a probe of an empty file, and
	// a function that returns what that one holds.
	newFiles := func(t *testing.T) (*os.File, *writeProbe, func() string) {
		name := filepath.Join(t.TempDir(), "in")
		require.NoError(t, os.WriteFile(name, []byte("hello"), 0o600))
		in, err := os.Open(name)
		require.NoError(t, err)
		t.Cleanup(func() { in.Close() })

		out, err := os.CreateTemp(t.TempDir(), "out")
		require.NoError(t, err)
		t.Cleanup(func() { out.Close() })

		written := func() string {
			data, err := os.ReadFile(out.Name())
			require.NoError(t, err)
			return string(data)
		}
		probe := &writeProbe{IOFileWriter: core.NewIOFileWriter(out)}
		return in, probe, written
	}

	t.Run("copy", func(t *testing.T) {
		in, probe, written := newFiles(t)
		base := core.NewWriterBase(probe)

		_, err := io.Copy(&base, &core.IOFile{File: in})
		require.NoError(t, err)
		require.False(t, probe.used)
		require.Equal(t, "hello", written())
	})

	t.Run("call", func(t *testing.T) {
		in, probe, written := newFiles(t)
		base := core.NewWriterBase(probe)
		source := &file.File{IOFile: core.IOFile{File: in}}

		call := vm.WriterType.Traits().Call
		res, err := call(nil, &base, []vm.Value{source}, 1)
		require.NoError(t, err)
		require.Equal(t, []vm.Value{vm.NewInt(5)}, res)
		require.False(t, probe.used)
		require.Equal(t, "hello", written())
	})

	t.Run("not_a_file", func(t *testing.T) {
		in, _, _ := newFiles(t)
		var out strings.Builder
		base := core.NewWriterBase(&out)

		_, err := io.Copy(&base, &core.IOFile{File: in})
		require.NoError(t, err)
		require.Equal(t, "hello", out.String())
	})
}
