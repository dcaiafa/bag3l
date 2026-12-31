package error_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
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
		print(type_of(e) == T, type_of(e) == error.Error)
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
			print(type_of(e) == T, e.data.input)
		}
	`, `
failed to parse integer: string is empty
true x
`)
}

// The type of an error is what type_of gives, and not a field of the error: reading
// one that is called type is a fault, as reading any unknown field is.
func TestErrorHasNoTypeField(t *testing.T) {
	prog := btesting.CompileSource(t, `
		try {
			try {
				throw "boom"
			} catch e {
				print(e.type)
			}
		} catch {
			print("caught")
		}
	`)

	err := vm.NewVM(prog).Run(nil)
	require.True(t, vm.IsFault(err))
	require.ErrorContains(t, err,
		`does not have field "type": the type of an error e is type_of(e)`+"\n")
	require.ErrorContains(t, err, "main.b3:6  ")
}

// throw "s" is throw error.Error("s").
func TestThrowString(t *testing.T) {
	btesting.RunSubO(t, "type_and_message", `
		try {
			throw "s"
		} catch e {
			print(type_of(e) == error.Error, e.message, e.data == nil)
		}
	`, `true s true`)
}

// The plain error that a builtin returns is a fault: it has no type, so no clause
// catches it, catch-all included, and it keeps the text of the Go error as its
// message. (time.load_location returns a plain Go error.)
func TestBuiltinError(t *testing.T) {
	btesting.RunSubFault(t, "not_caught", `
		try {
			time.load_location("nowhere")
		} catch e {
			print("caught")
		}
	`, `unknown time zone nowhere`)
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
