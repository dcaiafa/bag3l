package base64_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestBase64_Decode(t *testing.T) {
	btesting.RunSubO(t, "std", `"\x14\xfb\x9c\x03\xd9\x7e" | base64.encode | print`, `FPucA9l+`)
	btesting.RunSubO(t, "url", `"\x14\xfb\x9c\x03\xd9\x7e" | base64.encode({mode:"url"}) | print`, `FPucA9l-`)

	btesting.RunSubO(t, "reader", `
		var data = buf.Buffer()
		"hello world" | data
		data | base64.encode | print
`, `aGVsbG8gd29ybGQ=`)
}

func TestBase64_Encode(t *testing.T) {
	btesting.RunSubO(t, "std", `"FPucA9l+" | base64.decode | print`, "\x14\xfb\x9c\x03\xd9\x7e")
	btesting.RunSubO(t, "url", `"FPucA9l-" | base64.decode({mode:"url"}) | print`, "\x14\xfb\x9c\x03\xd9\x7e")

	btesting.RunSubO(t, "reader", `
		var data = buf.Buffer()
		"aGVsbG8gd29ybGQ=" | data
		data | base64.decode | print
`, `hello world`)
}

// Corrupt input is an error.Parse, from a string and from a reader, with the
// message that it had. An invalid mode is a mistake of the caller: it is not.
func TestBase64_DecodeErrors(t *testing.T) {
	btesting.RunSubO(t, "corrupt_string", `
		try {
			base64.decode("FPucA9l")
		} catch e is error.Parse {
			print(e.message)
		}
	`, `illegal base64 data at input byte 4`)

	btesting.RunSubO(t, "corrupt_reader", `
		var data = buf.Buffer()
		"FPucA9l" | data
		try {
			base64.decode(data)
		} catch e is error.Parse {
			print(e.message)
		}
	`, `illegal base64 data at input byte 4`)

	// A mode that does not exist is a mistake of the caller: a fault, which no
	// clause catches.
	btesting.RunSubFault(t, "invalid_mode_is_not_parse_error", `
		try {
			base64.decode("FPucA9l+", {mode: "bogus"})
		} catch e is error.Parse {
			print("parse error")
		} catch e {
			print(e.message)
		}
	`, `invalid mode`)
}

// Options without a mode use the "std" mode.
func TestBase64_OptionsWithoutMode(t *testing.T) {
	btesting.RunSubO(t, "decode_strict", `print(base64.decode("aGVsbG8=", {strict: true}))`, `hello`)
	btesting.RunSubO(t, "decode_empty", `print(base64.decode("aGVsbG8=", {}))`, `hello`)
	btesting.RunSubO(t, "decode_empty_mode", `print(base64.decode("aGVsbG8=", {mode: ""}))`, `hello`)
	btesting.RunSubO(t, "encode_strict", `print(base64.encode("hello", {strict: true}))`, `aGVsbG8=`)
	btesting.RunSubO(t, "encode_empty", `print(base64.encode("hello", {}))`, `aGVsbG8=`)
	btesting.RunSubO(t, "encode_empty_mode", `print(base64.encode("hello", {mode: ""}))`, `aGVsbG8=`)
}
