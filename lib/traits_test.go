package lib_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
	"github.com/dcaiafa/bag3l/lib/buf"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/exec"
	"github.com/dcaiafa/bag3l/lib/file"
	libio "github.com/dcaiafa/bag3l/lib/io"
	libtime "github.com/dcaiafa/bag3l/lib/time"
	"github.com/stretchr/testify/require"
)

// traitsTestReader is a reader that records whether it was closed.
type traitsTestReader struct {
	io.Reader
	Closed bool
}

func (r *traitsTestReader) String() string { return "<reader>" }
func (r *traitsTestReader) Type() *vm.Type { return vm.ReaderType }

func (r *traitsTestReader) Close() error {
	r.Closed = true
	return nil
}

// traitsTestValue is a value with no methods but those of a vm.Value.
type traitsTestValue struct {
	typ *vm.Type
}

func (v traitsTestValue) String() string { return "<value>" }
func (v traitsTestValue) Type() *vm.Type { return v.typ }

func traitsTestNames(tr vm.Traits) []string {
	var names []string
	v := reflect.ValueOf(tr)
	for i := range v.NumField() {
		if !v.Field(i).IsZero() {
			names = append(names, v.Type().Field(i).Name)
		}
	}
	return names
}

func traitsTestFile(t *testing.T, content string) *file.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "f.txt")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	require.NoError(t, err)
	t.Cleanup(func() { f.Close() })
	return &file.File{IOFile: core.IOFile{File: f}}
}

// traitsTestReadWriter returns what io.from_crlf makes of v.
func traitsTestReadWriter(t *testing.T, v vm.Value) vm.Value {
	t.Helper()
	i := slices.IndexFunc(libio.Exports, func(e export.Export) bool {
		return e.N == "from_crlf"
	})
	require.GreaterOrEqual(t, i, 0)
	res, err := libio.Exports[i].F(nil, []vm.Value{v}, 1)
	require.NoError(t, err)
	require.Len(t, res, 1)
	require.Same(t, libio.ReadWriterType, vm.TypeOf(res[0]))
	return res[0]
}

// traitsTestCall calls v with arg through the table of its type, and returns
// the number of bytes that the call says it wrote.
func traitsTestCall(t *testing.T, v, arg vm.Value) vm.Value {
	t.Helper()
	res, err := v.Type().Traits().Call(nil, v, []vm.Value{arg}, 1)
	require.NoError(t, err)
	require.Len(t, res, 1)
	return res[0]
}

func TestTraitsOfTypes(t *testing.T) {
	types := []struct {
		typ  *vm.Type
		want []string
	}{
		{file.FileType,
			[]string{"Call", "Reader", "IsReader", "Writer", "Close"}},
		{buf.BufferType,
			[]string{"Call", "Len", "Reader", "IsReader", "Writer"}},
		{exec.ProcessType, []string{"Reader", "IsReader", "Close"}},
		{libio.ReadWriterType,
			[]string{"Call", "Reader", "IsReader", "Writer", "Close"}},
		{libtime.TimeType, []string{"Op"}},
		{libtime.DurationType, []string{"Op"}},
		{accum.AccumType, nil},
		{libtime.LocationType, nil},
	}

	for _, typ := range types {
		t.Run(typ.typ.String(), func(t *testing.T) {
			require.ElementsMatch(t, typ.want, traitsTestNames(typ.typ.Traits()))
		})
	}
}

func TestBufferTraits(t *testing.T) {
	b, err := buf.Buffer0(nil, "ab")
	require.NoError(t, err)
	tr := buf.BufferType.Traits()

	source := &traitsTestReader{Reader: strings.NewReader("cd")}
	require.Equal(t, vm.NewInt(2), traitsTestCall(t, b, source))
	require.True(t, source.Closed)

	n, err := tr.Len(nil, b)
	require.NoError(t, err)
	require.Equal(t, 4, n)

	writer, err := tr.Writer(nil, b)
	require.NoError(t, err)
	require.Same(t, b, writer)

	reader, err := tr.Reader(nil, b)
	require.NoError(t, err)
	require.Same(t, b, reader)
}

// The values of the library that are readable are readers that a call of a
// writer takes.
func TestWriterCallTakesTheReadersOfTheLibrary(t *testing.T) {
	inner, err := buf.Buffer0(nil, "c\r\n")
	require.NoError(t, err)
	other, err := buf.Buffer0(nil, "b")
	require.NoError(t, err)

	dst, err := buf.Buffer0(nil, "")
	require.NoError(t, err)

	traitsTestCall(t, dst, traitsTestFile(t, "a"))
	traitsTestCall(t, dst, other)
	traitsTestCall(t, dst, traitsTestReadWriter(t, inner))
	require.Equal(t, "abc\n", dst.String())
}

func TestFileTraits(t *testing.T) {
	f := traitsTestFile(t, "")
	tr := file.FileType.Traits()

	// The call of a file does not close the reader that it is given.
	source := &traitsTestReader{Reader: strings.NewReader("abc")}
	require.Equal(t, vm.NewInt(3), traitsTestCall(t, f, source))
	require.False(t, source.Closed)
	require.Equal(t, vm.NewInt(0), traitsTestCall(t, f, nil))

	_, err := tr.Call(nil, f, []vm.Value{vm.NewInt(1)}, 1)
	require.Equal(t, vm.ErrWriterCallUsage, err)

	writer, err := tr.Writer(nil, f)
	require.NoError(t, err)
	require.Same(t, f, writer)

	reader, err := tr.Reader(nil, f)
	require.NoError(t, err)
	require.Same(t, f, reader)

	require.NoError(t, tr.Close(nil, f))
	require.NoError(t, tr.Close(nil, f))
}

func TestFileCallReturnsTheErrorOfMakeReader(t *testing.T) {
	typ := vm.NewType("test.Unreadable")
	typ.SetTraits(vm.Traits{
		Reader: func(*vm.VM, vm.Value) (vm.Reader, error) {
			return nil, errors.New("no reader")
		},
	})
	// The value is not a reader of Go: only its table makes it readable.
	value := traitsTestValue{typ: typ}

	_, want := vm.MakeReader(nil, value)
	require.Error(t, want)

	f := traitsTestFile(t, "")
	_, err := file.FileType.Traits().Call(nil, f, []vm.Value{value}, 1)
	require.Equal(t, want, err)
}

func TestReadWriterTraits(t *testing.T) {
	f := traitsTestFile(t, "")
	rw := traitsTestReadWriter(t, f)
	tr := libio.ReadWriterType.Traits()

	source := &traitsTestReader{Reader: strings.NewReader("a\r\n")}
	require.Equal(t, vm.NewInt(3), traitsTestCall(t, rw, source))
	require.True(t, source.Closed)

	writer, err := tr.Writer(nil, rw)
	require.NoError(t, err)
	require.Same(t, rw, writer)

	reader, err := tr.Reader(nil, rw)
	require.NoError(t, err)
	require.Same(t, rw, reader)

	require.NoError(t, tr.Close(nil, rw))
	require.NoError(t, tr.Close(nil, rw))
}
