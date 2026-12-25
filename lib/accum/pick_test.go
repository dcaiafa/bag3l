package accum_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/lib/accum"
)

func TestPick(t *testing.T) {
	// The expression is a path function.
	btesting.RunSubO(t, `function`, `
		var r = accum.pick(.x, sum)
		var acc = accum.new()
		r(acc)
		accum.add(acc, { x: 1 })
		accum.add(acc, { x: 2, y: 100 })
		print(accum.result(acc))
	`, `3`)

	// The expression is a path string.
	btesting.RunSubO(t, `string`, `
		var r = accum.pick(".a.b", sum)
		var acc = accum.new()
		r(acc)
		accum.add(acc, { a: { b: 10 } })
		accum.add(acc, { a: { b: 5 } })
		print(accum.result(acc))
	`, `15`)

	// A value that the expression maps to nil is added as nil: by a function
	// and by a path string. The reducer that records the values returns
	// nothing, which a reducer may do: what it returns is ignored.
	btesting.RunSubO(t, `nil`, `
		var recorder = func(acc) {
			accum.setup(acc, func(v) { print("add", v) }, & -> nil)
		}
		var by_function = accum.new()
		var r1 = accum.pick(.x?, recorder)
		r1(by_function)
		accum.add(by_function, { y: 1 })
		var by_string = accum.new()
		var r2 = accum.pick(".a.b", recorder)
		r2(by_string)
		accum.add(by_string, { a: 1 })
	`, `
add <nil>
add <nil>
`)

	// An expression that is neither a function nor a string fails when pick is
	// called, not at the first value. It is a fault, which a try does not
	// catch.
	btesting.RunSubFault(t, `err_expression`, `
		try {
			accum.pick(5, func(acc) { })
		} catch e {
			print(e.message)
		}
	`, `accum.pick: invalid expression: path expression must be a string or a function`)

	// An escaped comma is part of the name of a member.
	btesting.RunSubO(t, `escaped_comma`, `
		var r = accum.pick(".a\\,b", sum)
		var acc = accum.new()
		r(acc)
		accum.add(acc, { ["a,b"]: 10 })
		accum.add(acc, { ["a,b"]: 5 })
		print(accum.result(acc))
	`, `15`)

	// Only sort has qualifiers, so a comma is an error, whatever follows it.
	for _, tc := range []struct{ name, expr string }{
		{`err_two_paths`, `.a,.b`},
		{`err_trailing_comma`, `.a,`},
		{`err_qualifier`, `.a,d`},
	} {
		btesting.RunSubFault(t, tc.name, `
			try {
				accum.pick("`+tc.expr+`", sum)
			} catch e {
				print(e.message)
			}
		`, `accum.pick: invalid expression: path expression cannot have a ',': `+
			`a qualifier is only valid in sort`)
	}

	// The reducer that pick returns starts an accumulator of the inner
	// reducer, which fails if that reducer returns without setting it up: a
	// fault too.
	btesting.RunSubFault(t, `err_inner_not_set_up`, `
		var r = accum.pick(.x, func(acc) { })
		try {
			r(accum.new())
		} catch e {
			print(e.message)
		}
	`, `reducer returned without setting up its accumulator: `+accum.ErrNotSetUp.Error())
}
