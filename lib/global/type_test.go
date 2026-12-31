package global_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestType(t *testing.T) {
	btesting.RunSubO(t, "values", `
		print(type_of(1), type_of(1.5), type_of("s"), type_of(true), type_of([]), type_of({}))
	`, `Int Float Str Bool List Map`)

	btesting.RunSubO(t, "nil", `
		print(type_of(nil))
	`, `Nil`)
}

// type_of returns the very type that the builtin name of it gives, so that a
// program compares the two.
func TestTypeOfTheLanguage(t *testing.T) {
	tests := []struct {
		name string
		typ  string
		vals []string
	}{
		{"nil", "Nil", []string{`nil`}},
		{"bool", "Bool", []string{`true`, `false`}},
		{"int", "Int", []string{`1`, `'a'`}},
		{"float", "Float", []string{`1.5`}},
		{"str", "Str", []string{`""`, `"s"`}},
		{"list", "List", []string{`[]`, `[1]`}},
		{"map", "Map", []string{`{}`, `{a: 1}`}},
		{"regex", "Regex", []string{"r`a+`"}},
		{"func", "Func", []string{`named`, `func() {}`, `&x -> x`, `closure()`, `print`, `str.trim`}},
		{"type", "Type", []string{`Int`, `Type`, `time.Time`, `error.IO`, `error.new("x")`}},
		{"iter", "Iter", []string{`gen()`, `range(1)`, `map([], len)`, `iterate([])`}},
		{"reader", "Reader", []string{
			`io.in()`, `stream([])`, `take("abc", 1)`, `io.to_crlf(io.in())`,
			`io.from_crlf(io.in())`,
		}},
		{"writer", "Writer", []string{`io.out()`, `io.err()`, `io.from_crlf(io.out())`}},
	}

	const prelude = `
		import "error"
		import "io"
		import "str"
		import "time"

		func named() {}

		func closure() {
			var n = 0
			return func() { return n }
		}

		func gen() {
			yield 1
		}
	`

	for _, tt := range tests {
		for i, val := range tt.vals {
			btesting.RunSubO(t, fmt.Sprintf("%s_%d", tt.name, i), prelude+`
				var v = `+val+`
				print(type_of(v) == `+tt.typ+`, type_of(v))
			`, "true "+tt.typ)
		}
	}
}

// No value has Iterable or Callable as its type: they name what values can do.
func TestTypesThatNoValueHas(t *testing.T) {
	btesting.RunSubO(t, "capabilities", `
		for v in [[], {}, range(1), print, Int] {
			print(type_of(v) == Iterable, type_of(v) == Callable)
		}
		print(Iterable, Callable, type_of(Iterable), type_of(Callable))
	`, `
false false
false false
false false
false false
false false
Iterable Callable Type Type
`)
}

func TestTypeOfAPackage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")

	tests := []struct {
		name string
		typ  string
		val  string
	}{
		{"accum", "accum.Accum", `accum.Accum()`},
		{"buffer", "buf.Buffer", `buf.Buffer()`},
		{"process", "exec.Process", `exec.exec(["true"])`},
		{"file", "file.File", fmt.Sprintf(`file.create(%q)`, path)},
		{"time", "time.Time", `time.now()`},
		{"duration", "time.Duration", `time.SECOND`},
		{"location", "time.Location", `time.fixed_zone("x", 0)`},
	}

	for _, tt := range tests {
		btesting.RunSubO(t, tt.name, `
			import "accum"
			import "buf"
			import "exec"
			import "file"
			import "time"
			var v = `+tt.val+`
			print(type_of(v) == `+tt.typ+`, type_of(v), type_of(`+tt.typ+`) == Type)
		`, "true "+tt.typ+" true")
	}
}

// The type of an error is its own error type, not an ancestor of it.
func TestTypeOfAnError(t *testing.T) {
	for _, typ := range []string{
		"error.Error", "error.IO", "error.NotFound", "error.Parse", "error.Exec",
		"error.Timeout",
	} {
		btesting.RunSubO(t, typ, `
			import "error"
			var e = `+typ+`("x")
			print(type_of(e) == `+typ+`, type_of(e), type_of(`+typ+`) == Type)
		`, "true "+typ+" true")
	}

	btesting.RunSubO(t, "descendant", `
		import "error"
		print(type_of(error.NotFound()) == error.IO)
	`, `false`)

	btesting.RunSubO(t, "thrown_string", `
		import "error"
		try {
			throw "boom"
		} catch e {
			print(type_of(e) == error.Error)
		}
	`, `true`)
}

func TestTypesAsMapKeys(t *testing.T) {
	btesting.RunSubO(t, "table_by_type", `
		import "time"
		var names = {[Int]: "int", [Str]: "str", [time.Duration]: "duration"}
		print(names[type_of(1)], names[type_of("x")], names[type_of(time.SECOND)])
		print(names[type_of(1.5)]?)
	`, `
int str duration
<nil>
`)
}

func TestCallOfATypeWithNoConstructor(t *testing.T) {
	for _, typ := range []string{
		"Nil", "Func", "Iter", "Iterable", "Reader", "Writer", "Callable",
		"time.Time", "file.File",
	} {
		btesting.RunSubFault(t, typ, `
			import "file"
			import "time"
			try {
				`+typ+`()
			} catch {
				print("caught")
			}
		`, "type "+typ+" cannot be called")
	}
}

func TestTypeOfAProgram(t *testing.T) {
	btesting.RunSubO(t, "type_and_values", `
		var T = Type("geom.Vec")
		var v = T(1)
		print(T, type_of(T), T.parent)
		print(v, type_of(v), type_of(v) == T, v is T, v is Int)
	`, `
geom.Vec Type <nil>
<geom.Vec> geom.Vec true true false
`)

	btesting.RunSubO(t, "nil_traits", `
		var T = Type("Token", nil)
		var v = T(nil)
		print(v == v, v == T(nil))
	`, `true false`)

	btesting.RunSubO(t, "capabilities", `
		func nothing() {}
		var C = Type("C", {call: nothing})
		var I = Type("I", {iterate: nothing})
		var R = Type("R", {reader: nothing})
		var c = C(1)
		var i = I(1)
		var r = R(1)
		print(c is Callable, c is Iterable)
		print(i is Iterable, i is Iter, i is Callable)
		print(r is Reader, r is Writer)
	`, `
true false
true false false
false false
`)

	for _, tt := range []struct{ name, call, msg string }{
		{"no_name", `Type()`, "not enough arguments"},
		{"name_not_str", `Type(1)`, "invalid argument at index 0"},
		{"traits_not_map", `Type("T", [])`, "invalid argument at index 1"},
		{"three_arguments", `Type("T", {}, 1)`, "too many arguments"},
	} {
		btesting.RunSubFault(t, tt.name, tt.call, tt.msg)
	}
}
