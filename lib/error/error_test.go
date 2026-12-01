package error_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// The message of an error is the description of its type and its detail joined by
// ": ", without whichever is empty.
func TestErrorMessage(t *testing.T) {
	btesting.RunSubO(t, "description_and_detail", `
		var T = error.new("failed to parse integer")
		print(T("string is empty").message)
	`, `failed to parse integer: string is empty`)

	btesting.RunSubO(t, "description_only", `
		var T = error.new("failed to parse integer")
		print(T().message)
	`, `failed to parse integer`)

	btesting.RunSubO(t, "empty_detail_is_left_out", `
		var T = error.new("failed to parse integer")
		print(T("").message)
	`, `failed to parse integer`)

	btesting.RunSubO(t, "detail_only", `
		var T = error.new("")
		print(T("string is empty").message)
		print(error.Error("nope").message)
	`, `
string is empty
nope
`)

	btesting.RunSubO(t, "neither", `
		var T = error.new("")
		print(T().message)
		print(error.Error().message)
	`, `
<no message>
<no message>
`)

	// The description of a parent is not part of the message.
	btesting.RunSubO(t, "parent_description_is_not_included", `
		var P = error.new("failed to parse")
		var C = error.new("failed to parse integer", P)
		print(C("string is empty").message)
	`, `failed to parse integer: string is empty`)
}

func TestErrorFields(t *testing.T) {
	btesting.RunSubO(t, "type", `
		var T = error.new("t")
		var e = T("detail")
		print(e.type == T, e.type == error.Error)
	`, `true false`)

	btesting.RunSubO(t, "data", `
		var T = error.new("t")
		print(T("detail", {n: 7}).data.n)
		print(T("detail", [1, 2]).data)
	`, `
7
[1 2]
`)

	btesting.RunSubO(t, "no_data", `
		var T = error.new("t")
		print(T("detail").data == nil, T().data == nil)
	`, `true true`)

	// What is thrown is what is caught, and a catch block that throws the error
	// again does not change it.
	btesting.RunSubO(t, "thrown_and_rethrown", `
		var T = error.new("failed to parse integer")
		try {
			try {
				throw T("string is empty", {input: "x"})
			} catch e {
				throw e
			}
		} catch e {
			print(e.message)
			print(e.type == T, e.data.input)
		}
	`, `
failed to parse integer: string is empty
true x
`)
}

// throw "s" is throw error.Error("s").
func TestThrowString(t *testing.T) {
	btesting.RunSubO(t, "type_and_message", `
		try {
			throw "s"
		} catch e {
			print(e.type == error.Error, e.message, e.data == nil)
		}
	`, `true s true`)

	// Until throw is strict, the field error is still there: the string that was
	// thrown.
	btesting.RunSubO(t, "error_field", `
		try {
			throw "s"
		} catch e {
			print(e.error)
		}
	`, `s`)
}

// The error that a builtin returns has the root type, no data, and the text of the
// Go error as its message.
func TestBuiltinError(t *testing.T) {
	btesting.RunSubO(t, "type", `
		try {
			int.into("x")
		} catch e {
			print(e.type == error.Error, e.data == nil, e.message != "")
		}
	`, `true true true`)
}

// A type called with other arguments than (detail, data) is a fault, and a fault
// is not caught by try.
func TestTypeCallBadArguments(t *testing.T) {
	fault := func(name, call string) {
		src := `
			var T = error.new("t")
			try {
				` + call + `
			} catch {
				print("caught")
			}
		`
		t.Run(name, func(t *testing.T) {
			btesting.CompileSource(t, src)
			btesting.RunErr(t, src, nil)
		})
	}

	fault("detail_is_not_a_string", `T(1)`)
	fault("too_many_arguments", `T("a", 1, 2)`)
}
