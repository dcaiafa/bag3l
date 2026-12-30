package file_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/file"
	"github.com/stretchr/testify/require"
)

// writeFile creates a file with text in a temporary directory and returns its path.
func writeFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
	return path
}

// A path that does not exist is an error.NotFound, and its message is the one of the
// Go error.
func TestMissingPathIsNotFound(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.txt")
	want := fmt.Sprintf("open %s: no such file or directory", missing)

	for _, call := range []string{"file.open", "file.read_all"} {
		btesting.RunSubO(t, call, fmt.Sprintf(`
			try {
				%s(%q)
			} catch e is error.NotFound {
				print(e.message)
			}
		`, call, missing), want)
	}

	// The directory of the file does not exist either.
	nested := filepath.Join(missing, "f.txt")
	btesting.RunSubO(t, "create", fmt.Sprintf(`
		try {
			file.create(%q)
		} catch e is error.NotFound {
			print(e.message)
		}
	`, nested), fmt.Sprintf("open %s: no such file or directory", nested))
}

// Reading a file that was closed is an error.IO: the file classifies the errors of its
// own Read.
func TestReadAClosedFileIsIO(t *testing.T) {
	path := writeFile(t, "hello")
	btesting.RunO(t, fmt.Sprintf(`
		var f = file.open(%q)
		close(f)
		try {
			read(f)
		} catch e is error.NotFound {
			print("not found")
		} catch e is error.IO {
			print(e.message)
		}
	`, path), fmt.Sprintf("read %s: file already closed", path))
}

// A stream() of a generator that throws a typed error is read to the point where
// the generator throws: the program catches the type of the generator, and the error
// is not made an error.IO by anything on the way.
func TestStreamOfAGeneratorThatThrows(t *testing.T) {
	btesting.RunO(t, `
		var Boom = error.new("boom")
		func gen() {
			yield "a"
			throw Boom("failed")
		}
		try {
			read(stream(gen()))
		} catch e is Boom {
			print(e.message)
		}
	`, `boom: failed`)
}

// These tests copy between files, and between a file and a value that is not one.
// io.Copy does not call the Read and Write of a file: it calls its ReadFrom and WriteTo.
// They hand the copy to the kernel only when both ends are files, and otherwise copy
// through Read and Write, so that each end classifies its own errors.
func TestCopy(t *testing.T) {
	text := "hello world"
	srcPath := writeFile(t, text)
	dstPath := filepath.Join(t.TempDir(), "dst.txt")

	// A file written to a file copies the bytes: dst(src) is the writer call.
	btesting.RunSubO(t, "file_to_file", fmt.Sprintf(`
		var src = file.open(%q)
		var dst = file.create(%q)
		print(dst(src))
		close(dst)
		print(read(file.open(%q)))
	`, srcPath, dstPath, dstPath), "11\n"+text)

	// The destination was closed: the copy of a file to a file is an I/O error.
	btesting.RunSubO(t, "file_to_closed_file", fmt.Sprintf(`
		var src = file.open(%q)
		var dst = file.create(%q)
		close(dst)
		try {
			dst(src)
		} catch e is error.IO {
			print(e.message)
		}
	`, srcPath, dstPath), fmt.Sprintf("write %s: file already closed", dstPath))

	// A file written to a writer that is not a file copies the bytes, and the file
	// that was closed is an I/O error.
	btesting.RunSubO(t, "file_to_buffer", fmt.Sprintf(`
		var b = buf.Buffer()
		print(file.open(%q) | b)
		print(read(b))
	`, srcPath), "11\n"+text)

	btesting.RunSubO(t, "closed_file_to_buffer", fmt.Sprintf(`
		var src = file.open(%q)
		var b = buf.Buffer()
		close(src)
		try {
			src | b
		} catch e is error.IO {
			print(e.message)
		}
	`, srcPath), fmt.Sprintf("read %s: file already closed", srcPath))

	// A reader that is not a file, written to a file that was closed.
	btesting.RunSubO(t, "buffer_to_closed_file", fmt.Sprintf(`
		var dst = file.create(%q)
		close(dst)
		try {
			dst(buf.Buffer("hello"))
		} catch e is error.IO {
			print(e.message)
		}
	`, dstPath), fmt.Sprintf("write %s: file already closed", dstPath))

	// The error of a stream() of Bag3l code keeps its type, whether the file is written
	// by file.write_to or by the writer call.
	generator := `
		var Boom = error.new("boom")
		func gen() {
			yield "a"
			throw Boom("failed")
		}
	`
	btesting.RunSubO(t, "generator_to_file_write_to", generator+fmt.Sprintf(`
		try {
			file.write_to(stream(gen()), %q)
		} catch e is Boom {
			print(e.message)
		}
	`, dstPath), `boom: failed`)

	btesting.RunSubO(t, "generator_to_file_writer_call", generator+fmt.Sprintf(`
		var dst = file.create(%q)
		try {
			dst(stream(gen()))
		} catch e is Boom {
			print(e.message)
		}
	`, dstPath), `boom: failed`)
}

// A pattern with a path separator is a mistake of the caller, and not a failure of the
// file system: create_temp does not raise an error.IO for it, but a fault, which no
// clause catches.
func TestCreateTempPatternWithASeparatorIsNotIO(t *testing.T) {
	btesting.RunFault(t, fmt.Sprintf(`
		try {
			file.create_temp("a/b", %q)
		} catch e is error.IO {
			print("io")
		} catch e {
			print(e.message)
		}
	`, t.TempDir()), "createtemp a/b: pattern contains path separator")
}

// A file that the program leaves open is closed when the VM ends, whichever function
// returned it (issue #116).
func TestFileIsClosedWhenTheVMEnds(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name string
		// call is the call that returns the file.
		call string
	}{
		{"open", fmt.Sprintf(`file.open(%q)`, writeFile(t, "x"))},
		{"create", fmt.Sprintf(`file.create(%q)`, filepath.Join(dir, "created.txt"))},
		{"create_temp", fmt.Sprintf(`file.create_temp("leak-*", %q)`, dir)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := btesting.CompileSource(t, `
				!param files
				list.append(files, `+tt.call+`)
			`)
			files := vm.NewList()
			m := vm.NewVM(prog)
			require.NoError(t, m.SetParam("files", files))

			require.NoError(t, m.Run(nil))

			f, ok := files.Get(0).(*file.File)
			require.True(t, ok)
			// Closing a file that is already closed is the error that says so.
			require.ErrorIs(t, f.File.Close(), os.ErrClosed)
		})
	}
}
