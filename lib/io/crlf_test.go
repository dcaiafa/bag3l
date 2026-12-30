package io_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/vm"
	libbuf "github.com/dcaiafa/bag3l/lib/buf"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

func TestFromCRLF(t *testing.T) {
	run := func(name, input, output string) {
		btesting.RunSubO(t, name+"-s", `"`+input+`" | io.from_crlf | (&r->"["+r+"]") | print`, "["+output+"]")
		btesting.RunSubO(t, name+"-r", strings.ReplaceAll(`
	var b = buf.Buffer()
	$input$ | b
	print(f"[{b | io.from_crlf | read}]")
`, `$input$`, `"`+input+`"`), "["+output+"]")
		btesting.RunSubO(t, name+"-w", strings.ReplaceAll(`
	var b = buf.Buffer()
	var b2 = b | io.from_crlf

	$input$ | b2
	print(f"[{b | read}]")
`, `$input$`, `"`+input+`"`), "["+output+"]")
	}

	run("crlf", `abc\r\ndef\r\n`, "abc\ndef\n")
	run("crlflf", `abc\r\n\ndef\r\n`, "abc\n\ndef\n")
	run("lf", `abc\ndef\r\n`, "abc\ndef\n")
	run("lf_end", `abc\ndef\n`, "abc\ndef\n")
	run("cr", `abc\rdef\r\n`, "abcdef\n")
}

func TestToCRLF(t *testing.T) {
	run := func(name, input, output string) {
		btesting.RunSubO(t, name, `"`+input+`" | io.to_crlf(true) | (&r->"["+r+"]") | print`, "["+output+"]")
	}

	run("crlf", `abc\r\ndef\r\n`, "abc\r\ndef\r\n")
	run("crcrlf", `abc\r\r\ndef\r\n`, "abc\r\r\ndef\r\n")
	run("crlflf", `abc\r\n\ndef\r\n`, "abc\r\n\r\ndef\r\n")
	run("lf", `abc\ndef\r\n`, "abc\r\ndef\r\n")
	run("lf_end", `abc\ndef\n`, "abc\r\ndef\r\n")
	run("cr", `abc\rdef\n`, "abc\rdef\r\n")
	run("cr_end", `abc\ndef\r`, "abc\r\ndef\r")

	btesting.RunSubO(t, "reader", `
	var b = buf.Buffer()
	"abc\ndef\n" | b
	b = b | io.to_crlf(true)

	print(f"[{b | read(4)}{b | read()}]")
`, "[abc\r\ndef\r\n]")
}

// builtin calls the builtin that a package exports under name, and returns its
// result.
func builtin(t *testing.T, exports export.Exports, name string, args ...vm.Value) vm.Value {
	t.Helper()
	i := slices.IndexFunc(exports, func(e export.Export) bool { return e.N == name })
	require.GreaterOrEqual(t, i, 0)
	res, err := exports[i].F(nil, args, 1)
	require.NoError(t, err)
	require.Len(t, res, 1)
	return res[0]
}

// The result of from_crlf has the directions of the value that it is made from.
func TestFromCRLFDirections(t *testing.T) {
	buffer, err := libbuf.Buffer0(nil, "")
	require.NoError(t, err)

	cases := []struct {
		name           string
		of             vm.Value
		typ            *vm.Type
		reader, writer bool
	}{
		{"reader", vm.NewString("").MakeReader(), vm.ReaderType, true, false},
		{"writer", libio.DefaultOut, vm.WriterType, false, true},
		{"reader and writer", buffer, libio.ReadWriterType, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := builtin(t, libio.Exports, "from_crlf", tc.of)
			require.Same(t, tc.typ, vm.TypeOf(got))
			require.Equal(t, "<from_crlf>", got.String())
			require.Equal(t, tc.reader, vm.ReaderType.Is(got), "Reader")
			require.Equal(t, tc.writer, vm.WriterType.Is(got), "Writer")
			// Only what writes is called.
			require.Equal(t, tc.writer, vm.CallableType.Is(got), "Callable")
		})
	}
}

// A file is a reader and a writer: from_crlf of one reads from it, and writes to
// it when it is called.
func TestFromCRLFOfAFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "f.txt")
	btesting.RunSubO(t, "write_and_read", fmt.Sprintf(`
	import "encoding/json"
	import "file"
	import "io"

	var f = file.create(%[1]q)
	var w = io.from_crlf(f)
	print(w("a\r\nb\r\n"))
	close(w)
	file.write_to("c\r\nd\r\n", %[1]q)
	var r = io.from_crlf(file.open(%[1]q))
	print(json.encode(read(r)))
	close(r)
`, name), "6\n\"c\\nd\\n\"")

	btesting.RunSubO(t, "piped_into", fmt.Sprintf(`
	import "encoding/json"
	import "file"
	import "io"

	var w = io.from_crlf(file.create(%[1]q))
	"a\r\nb\r\n" | w
	close(w)
	print(json.encode(file.read_all(%[1]q)))
`, name), `"a\nb\n"`)
}
