package json_test

import (
	"errors"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/stretchr/testify/require"
)

// A list or a map that contains itself, directly or through others, has no JSON
// form: encode and pretty return an error. They used to recurse until the Go stack
// overflowed, which ended the process (issue #74). The error is a fault, which a try
// does not catch: a value that cannot be encoded is a mistake of the caller.
func TestJsonEncodeCycle(t *testing.T) {
	values := []struct {
		name string
		// decl declares v, the value to encode.
		decl string
	}{
		{"list", `
			var v = [1]
			v[0] = v
		`},
		{"map", `
			var v = { a: 1 }
			v.self = v
		`},
		{"list_and_map", `
			var v = [nil]
			var m = { v: v }
			v[0] = m
		`},
	}

	for _, fn := range []string{"encode", "pretty"} {
		for _, c := range values {
			t.Run(fn+"_"+c.name, func(t *testing.T) {
				m := vm.NewVM(btesting.CompileSource(t, c.decl+`
					try {
						json.`+fn+`(v)
					} catch e {
						print("caught")
					}
				`))
				err := m.Run(nil)
				require.ErrorContains(t, err, "json: cannot encode a value that contains itself")
				var rerr *vm.RuntimeError
				require.ErrorAs(t, err, &rerr)
				require.False(t, rerr.Recoverable())
			})
		}
	}
}

// A list or a map that appears twice and does not contain itself is not a cycle:
// it is written in full both times.
func TestJsonEncodeSharedValue(t *testing.T) {
	btesting.RunSubO(t, "list", `
		var xs = [1, "a"]
		print(json.encode([xs, xs]))
		print(json.encode({ x: xs, y: xs }))
	`, `
[[1,"a"],[1,"a"]]
{"x":[1,"a"],"y":[1,"a"]}
`)

	btesting.RunSubO(t, "map", `
		var m = { a: 1 }
		print(json.encode([m, m]))
		print(json.encode({ x: m, y: m }))
	`, `
[{"a":1},{"a":1}]
{"x":{"a":1},"y":{"a":1}}
`)
}

// The names of a JSON object are strings, so a map with a key that is not a Str
// has no JSON form: encode and pretty used to write the key without quotes, which
// is not JSON (issue #86). The error is a fault, which a try does not catch.
func TestJsonEncodeKeyNotStr(t *testing.T) {
	const (
		object = "while marshaling object: "
		array  = "while marshaling array: "
		reject = "json: map key must be Str, got "
	)

	values := []struct {
		name string
		// decl declares v, the value to encode.
		decl    string
		wantMsg string
	}{
		{"int", `
			var v = {}
			v[1] = 2
		`, object + reject + "Int"},
		{"float", `
			var v = {}
			v[1.5] = 2
		`, object + reject + "Float"},
		{"bool", `
			var v = {}
			v[true] = 2
		`, object + reject + "Bool"},
		{"nil", `
			var v = {}
			v[nil] = 2
		`, object + reject + "Nil"},
		{"list", `
			var v = {}
			v[[1]] = 2
		`, object + reject + "List"},
		{"after_str_key", `
			var v = { a: 1 }
			v[1] = 2
		`, object + reject + "Int"},
		{"in_list", `
			var m = {}
			m[1] = 2
			var v = [m]
		`, array + object + reject + "Int"},
		{"in_map", `
			var m = {}
			m[1] = 2
			var v = { a: m }
		`, object + `while marshaling value for key "a": ` + object + reject + "Int"},
	}

	for _, fn := range []string{"encode", "pretty"} {
		for _, c := range values {
			btesting.RunSubFault(t, fn+"_"+c.name, c.decl+`
				try {
					json.`+fn+`(v)
				} catch e {
					print("caught")
				}
			`, c.wantMsg)
		}
	}
}

// A Str key is written with the escapes that JSON needs.
func TestJsonEncodeEscapedKey(t *testing.T) {
	btesting.RunSubO(t, "escaped_key", `
		var m = {}
		m["say \"hi\"\n\\"] = 1
		print(json.encode(m))
		print(json.pretty(m))
	`, `
{"say \"hi\"\n\\":1}
{
  "say \"hi\"\n\\": 1
}
`)
}

// Input that is not JSON is an error.Parse, from a string and from a reader. Its
// message is "couldn't parse JSON: " and the text of the decoder. That text
// depends on the version of Go, so only the empty input, which is always EOF, is
// checked in full.
func TestJsonDecodeErrors(t *testing.T) {
	btesting.RunSubO(t, "empty_string", `
		try {
			json.decode("")
		} catch e is error.Parse {
			print(e.message)
		}
	`, `couldn't parse JSON: EOF`)

	btesting.RunSubO(t, "malformed_string", `
		try {
			json.decode("{")
		} catch e is error.Parse {
			print(str.has_prefix(e.message, "couldn't parse JSON: "))
		}
	`, `true`)

	btesting.RunSubO(t, "malformed_reader", `
		var data = buf.Buffer()
		"{\"a\": " | data
		try {
			json.decode(data)
		} catch e is error.Parse {
			print(str.has_prefix(e.message, "couldn't parse JSON: "))
		}
	`, `true`)

	// The error that the reader returns is not reclassified: the program catches
	// the type of the error that the generator behind the stream() threw.
	btesting.RunSubO(t, "reader_typed_error", `
		var MyError = error.new("my error")
		func gen() {
			yield "[1, 2"
			throw MyError("boom")
		}
		try {
			json.decode(stream(gen()))
		} catch e is error.Parse {
			print("parse error")
		} catch e is MyError {
			print(e.message)
		}
	`, `my error: boom`)
}

// decode closes its reader when the parse fails. A generator behind a stream()
// that fails from a defer when it is closed fails while the parse error is leaving:
// a fault goes on instead of the error.Parse, which the program would have caught,
// and an error with a type is dropped.
func TestJsonDecodeCloseOfTheReaderWhileTheParseFails(t *testing.T) {
	// gen returns the program text of a generator whose defer prints "gen closed"
	// and then runs closeBody.
	gen := func(closeBody string) string {
		return `
			var CloseErr = error.new("close failed")
			func gen() {
				defer func() {
					print("gen closed")
					` + closeBody + `
				}()
				yield "{"
				yield "oops"
			}
		`
	}

	out := btesting.RunFault(t, gen(`var z = 1 / 0`)+`
		try {
			json.decode(stream(gen()))
			print("no error")
		} catch e is error.Parse {
			print("parse error")
		}
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "gen closed", out)

	btesting.RunO(t, gen(`throw CloseErr("from defer")`)+`
		try {
			json.decode(stream(gen()))
			print("no error")
		} catch e is error.Parse {
			print("parse error")
		}
	`, `
gen closed
parse error
`)
}

// failingReader is a Go reader that returns its data and then fails with err.
type failingReader struct {
	data string
	err  error
}

func (r *failingReader) String() string    { return "<reader>" }
func (r *failingReader) Type() *vm.Type    { return vm.ReaderType }
func (r *failingReader) Traits() vm.Traits { return vm.TraitNone }

func (r *failingReader) Read(p []byte) (int, error) {
	if r.data == "" {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

// A plain Go error of the reader is not a failure to parse: decode returns it as
// it is, with the message that it had, and it is not an error.Parse. The program
// does not try to catch it: whether a plain error can be caught is not what this
// tests.
func TestJsonDecodeReaderPlainError(t *testing.T) {
	readErr := errors.New("disk on fire")

	tests := []struct {
		name string
		// data is what the reader returns before it fails.
		data string
	}{
		{name: "no_data", data: ""},
		{name: "partial_value", data: "[1, 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog := btesting.CompileSource(t, `
				!param input
				json.decode(input)
			`)
			m := vm.NewVM(prog)
			require.NoError(t, m.SetParam("input", &failingReader{data: tt.data, err: readErr}))

			err := m.Run(nil)

			require.ErrorIs(t, err, readErr)
			var rerr *vm.RuntimeError
			require.ErrorAs(t, err, &rerr)
			require.NotSame(t, core.ParseErrorType, rerr.ErrType())
			require.Equal(t, "couldn't parse JSON: disk on fire", rerr.Message())
		})
	}
}

// Text after the value is an error.Parse, from a string and from a reader, but
// white space after it is fine (issue #124).
func TestJsonDecodeTrailingText(t *testing.T) {
	for _, text := range []string{`[1] garbage`, `[1] [2]`, `1 2`, `{} }`, `[1]]`, `null x`} {
		btesting.RunSubO(t, "string_"+text, `
			try {
				json.decode(`+"`"+text+"`"+`)
				print("no error")
			} catch e is error.Parse {
				print(str.has_prefix(e.message, "couldn't parse JSON: "))
			}
		`, `true`)

		btesting.RunSubO(t, "reader_"+text, `
			var data = buf.Buffer()
			`+"`"+text+"`"+` | data
			try {
				json.decode(data)
				print("no error")
			} catch e is error.Parse {
				print(str.has_prefix(e.message, "couldn't parse JSON: "))
			}
		`, `true`)
	}

	btesting.RunSubO(t, "white_space_string", `
		print(json.decode("[1, 2] \n\t\r\n"))
		print(json.decode("  7  \n"))
	`, `
[1 2]
7
`)

	btesting.RunSubO(t, "white_space_reader", `
		var data = buf.Buffer()
		"{\"a\": 1}\n\n " | data
		print(json.decode(data).a)
	`, `1`)
}
