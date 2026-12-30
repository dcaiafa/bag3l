package io

import (
	"io"
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen io.stubgen

// stdinWrapper, and stdoutWrapper below, embed the one direction of a core.IOFile that
// they have: their Read or Write returns the errors of the file as I/O errors (see
// core.IOFile).
type stdinWrapper struct {
	core.IOFileReader
}

func (w *stdinWrapper) String() string             { return "<Reader>" }
func (w *stdinWrapper) Type() *vm.Type             { return vm.ReaderType }
func (w *stdinWrapper) Traits() vm.Traits          { return vm.TraitNone }
func (w *stdinWrapper) GetNativeReader() io.Reader { return w.IOFile().File }

var DefaultStdin = &stdinWrapper{
	IOFileReader: core.NewIOFileReader(os.Stdin),
}

type stdoutWrapper struct {
	core.IOFileWriter
}

func (w *stdoutWrapper) String() string             { return "<Writer>" }
func (w *stdoutWrapper) Type() *vm.Type             { return vm.WriterType }
func (w *stdoutWrapper) Traits() vm.Traits          { return vm.TraitNone }
func (w *stdoutWrapper) GetNativeWriter() io.Writer { return w.IOFile().File }

func (w *stdoutWrapper) Call(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return core.CallWriter(m, w, args)
}

var DefaultOut = &stdoutWrapper{
	IOFileWriter: core.NewIOFileWriter(os.Stdout),
}

var DefaultErr = &stdoutWrapper{
	IOFileWriter: core.NewIOFileWriter(os.Stderr),
}

// wrapWriter returns w as a vm.Writer. A vm.Writer is used as it is: it classifies its
// own errors. Any other writer returns its errors as I/O errors (core.IOWriter).
func wrapWriter(w io.Writer) vm.Writer {
	v, ok := w.(vm.Writer)
	if ok {
		return v
	}
	wb := core.NewWriterBase(core.IOWriter(w))
	return &wb
}

type stdoutUserDataKey struct{}

type stdoutStack struct {
	def   vm.Writer
	stack []vm.Writer
}

func Stdout(m *vm.VM) vm.Writer {
	stdout, ok := m.GetUserData(stdoutUserDataKey{}).(vm.Writer)
	if !ok {
		panic("stdout is not set")
	}
	return stdout
}

func SetStdout(m *vm.VM, w io.Writer) {
	m.SetUserData(stdoutUserDataKey{}, wrapWriter(w))
}

type stderrUserDataKey struct{}

// Stderr returns the writer of the standard error of the program: DefaultErr, unless
// SetStderr has replaced it for m.
func Stderr(m *vm.VM) vm.Writer {
	stderr, ok := m.GetUserData(stderrUserDataKey{}).(vm.Writer)
	if ok {
		return stderr
	}
	return DefaultErr
}

// SetStderr replaces the writer that Stderr returns for m, as SetStdout does for
// Stdout. It must be called before the VM runs.
func SetStderr(m *vm.VM, w io.Writer) {
	m.SetUserData(stderrUserDataKey{}, wrapWriter(w))
}

func in0(m *vm.VM) (vm.Reader, error) {
	return DefaultStdin, nil
}

func out0(m *vm.VM, r vm.Reader) (vm.Writer, error) {
	out := Stdout(m)
	if r == nil {
		return out, nil
	}
	_, err := io.Copy(out, r)
	if err != nil {
		return nil, err
	}
	err = core.CloseReader(r)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func err0(m *vm.VM, r vm.Reader) (vm.Writer, error) {
	out := Stderr(m)
	if r == nil {
		return out, nil
	}
	_, err := io.Copy(out, r)
	if err != nil {
		return nil, err
	}
	err = core.CloseReader(r)
	if err != nil {
		return nil, err
	}
	return out, nil
}
