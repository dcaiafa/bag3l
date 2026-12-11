package io

import (
	"io"
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen io.stubgen

// stdinWrapper, and stdoutWrapper below, embed a core.IOFile: their Read and Write
// return the errors of the file as I/O errors (see core.IOFile).
type stdinWrapper struct {
	core.IOFile
}

func (w *stdinWrapper) String() string             { return "<Reader>" }
func (w *stdinWrapper) Type() string               { return "Reader" }
func (w *stdinWrapper) Traits() vm.Traits          { return vm.TraitNone }
func (w *stdinWrapper) GetNativeReader() io.Reader { return w.File }

var DefaultStdin = &stdinWrapper{
	IOFile: core.IOFile{File: os.Stdin},
}

type stdoutWrapper struct {
	core.IOFile
}

func (w *stdoutWrapper) String() string             { return "<Writer>" }
func (w *stdoutWrapper) Type() string               { return "Writer" }
func (w *stdoutWrapper) Traits() vm.Traits          { return vm.TraitNone }
func (w *stdoutWrapper) GetNativeWriter() io.Writer { return w.File }

var DefaultOut = &stdoutWrapper{
	IOFile: core.IOFile{File: os.Stdout},
}

var DefaultErr = &stdoutWrapper{
	IOFile: core.IOFile{File: os.Stderr},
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
