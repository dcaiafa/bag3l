package core

import (
	"io"
	"os"
)

// IOFile is the file that the stream values of the library are backed by: file.File
// and the standard input, output and error of lib/io embed an IOFile in place of an
// *os.File. Its Read, Write, WriteString, ReadFrom, WriteTo and Close return the errors
// of the file as an error.IO, or an error.NotFound (IOError), and io.EOF as it is.
//
// A stream classifies only its own errors. A consumer of a stream (read, lines, sha1,
// io.out, ...) returns the error of the Read or Write that failed as it is, so the
// error of any other reader or writer keeps what it is: that of a stream() of Bag3l
// code stays the error that the generator threw.
//
// An *os.File has WriteString, ReadFrom and WriteTo, and io.WriteString and io.Copy
// prefer them to Write and Read. A value that embedded the *os.File alone would reach
// them and bypass the classification of its Read and Write, which is why IOFile
// defines all five. Close is classified too, so that the close of a file that fails
// (close(f), or a native that closes the file it read) is an error.IO and not a
// fault. Its error still wraps os.ErrClosed for a file closed twice, which the builtin
// close and CloseReader ignore. Everything else of the *os.File (Seek, Stat, Fd, ...)
// is promoted as it is. A type that embeds an IOFile must not redefine these methods.
type IOFile struct {
	*os.File
}

// fileStream is implemented by the values that embed an IOFile: the values whose Read
// and Write are those of their file and nothing else. It is how ReadFrom and WriteTo
// know that the other end of a copy is a file too.
//
// A core.NativeReader or core.NativeWriter whose native value is an *os.File is not
// enough to tell: the writer that the debugger forwards the standard error through
// gives the file to a process that it is passed to, but its Write does more than write
// to the file, and a copy to the file itself would bypass it.
type fileStream interface {
	ioFile() *IOFile
}

func (f *IOFile) ioFile() *IOFile { return f }

func (f *IOFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	return n, IOError(err)
}

func (f *IOFile) Write(p []byte) (int, error) {
	n, err := f.File.Write(p)
	return n, IOError(err)
}

func (f *IOFile) WriteString(s string) (int, error) {
	n, err := f.File.WriteString(s)
	return n, IOError(err)
}

func (f *IOFile) Close() error {
	return IOError(f.File.Close())
}

// ReadFrom copies r to the file. When r is a file too, the *os.File does the copy, which
// lets it use the kernel, and every error of it is an I/O error, since both ends are
// files. Otherwise it is io.Copy over the file stripped of ReadFrom: the file classifies
// the errors of its Write, and the errors of r are returned unchanged.
func (f *IOFile) ReadFrom(r io.Reader) (int64, error) {
	src, ok := r.(fileStream)
	if ok {
		n, err := f.File.ReadFrom(src.ioFile().File)
		return n, IOError(err)
	}
	return io.Copy(struct{ io.Writer }{f}, r)
}

// WriteTo copies the file to w, as ReadFrom copies r to the file: the *os.File does it
// when w is a file too, and otherwise it is io.Copy over the file stripped of WriteTo,
// which classifies the errors of its Read and returns the errors of w unchanged.
func (f *IOFile) WriteTo(w io.Writer) (int64, error) {
	dst, ok := w.(fileStream)
	if ok {
		n, err := f.File.WriteTo(dst.ioFile().File)
		return n, IOError(err)
	}
	return io.Copy(w, struct{ io.Reader }{f})
}

// IOWriter returns a writer to w that returns the errors of w as an IOFile does. A
// file is wrapped in an IOFile, so that a copy from a file to it can use the kernel.
// It is for the writers that a host installs as the standard output or error of a VM,
// which are not stream values.
func IOWriter(w io.Writer) io.Writer {
	f, ok := w.(*os.File)
	if ok {
		return &IOFile{File: f}
	}
	return ioWriter{w: w}
}

type ioWriter struct {
	w io.Writer
}

func (w ioWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	return n, IOError(err)
}

// HasPathSeparator reports whether s has a path separator. os.CreateTemp and
// os.MkdirTemp reject a pattern that has one: that is a mistake of the caller,
// and not a failure of the file system, so their builtins do not classify it.
func HasPathSeparator(s string) bool {
	for i := 0; i < len(s); i++ {
		if os.IsPathSeparator(s[i]) {
			return true
		}
	}
	return false
}
