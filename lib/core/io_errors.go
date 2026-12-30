package core

import (
	"io"
	"os"
)

// IOFile is the file that the stream values of the library are backed by, in place
// of an *os.File: file.File embeds an IOFile, and the standard input, output and
// error of lib/io embed an IOFileReader or an IOFileWriter, which hold one. Its
// Read, Write, WriteString, ReadFrom, WriteTo and Close return the errors of the
// file as an error.IO, or an error.NotFound (IOError), and io.EOF as it is.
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

// fileStream is implemented by the values that embed an IOFile, an IOFileReader or
// an IOFileWriter: the values whose Read and Write are those of their file and
// nothing else. It is how ReadFrom and WriteTo know that the other end of a copy is
// a file too.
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
// when w, or the writer inside a w that is a WriterBase, is a file too, and otherwise it
// is io.Copy over the file stripped of WriteTo, which classifies the errors of its Read
// and returns the errors of the writer unchanged.
func (f *IOFile) WriteTo(w io.Writer) (int64, error) {
	// A WriterBase only passes on what it is given, and the writer inside it can
	// be a file, as in the standard output of the CLI.
	base, ok := w.(*WriterBase)
	if ok {
		w = base.Writer
	}

	dst, ok := w.(fileStream)
	if ok {
		n, err := f.File.WriteTo(dst.ioFile().File)
		return n, IOError(err)
	}
	return io.Copy(w, struct{ io.Reader }{f})
}

// IOFileReader is an IOFile that can only be read, for a stream of one direction: it
// has no Write, so a value that embeds it is not a writer. A copy from it to a file is
// still one between files.
type IOFileReader struct {
	file *IOFile
}

// NewIOFileReader returns the IOFileReader of f.
func NewIOFileReader(f *os.File) IOFileReader {
	return IOFileReader{file: &IOFile{File: f}}
}

// IOFile returns the file that is read.
func (r *IOFileReader) IOFile() *IOFile { return r.file }

func (r *IOFileReader) ioFile() *IOFile { return r.file }

func (r *IOFileReader) Read(p []byte) (int, error) {
	return r.file.Read(p)
}

func (r *IOFileReader) WriteTo(w io.Writer) (int64, error) {
	return r.file.WriteTo(w)
}

func (r *IOFileReader) Close() error {
	return r.file.Close()
}

// IOFileWriter is an IOFile that can only be written, as IOFileReader is one that can
// only be read.
type IOFileWriter struct {
	file *IOFile
}

// NewIOFileWriter returns the IOFileWriter of f.
func NewIOFileWriter(f *os.File) IOFileWriter {
	return IOFileWriter{file: &IOFile{File: f}}
}

// IOFile returns the file that is written.
func (w *IOFileWriter) IOFile() *IOFile { return w.file }

func (w *IOFileWriter) ioFile() *IOFile { return w.file }

func (w *IOFileWriter) Write(p []byte) (int, error) {
	return w.file.Write(p)
}

func (w *IOFileWriter) WriteString(s string) (int, error) {
	return w.file.WriteString(s)
}

func (w *IOFileWriter) ReadFrom(r io.Reader) (int64, error) {
	return w.file.ReadFrom(r)
}

func (w *IOFileWriter) Close() error {
	return w.file.Close()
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
