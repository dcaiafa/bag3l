package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
)

// closeErrorsPrelude declares CloseErr and gen(a, b), a generator that yields a
// and b and throws CloseErr from a defer when it is closed: early, when a
// native stops reading, or at its end.
const closeErrorsPrelude = `
	var CloseErr = error.new("close failed")

	func gen(a, b) {
		defer func() {
			throw CloseErr("from defer")
		}()
		yield a
		yield b
	}
`

// A native that closes an iterator or a reader returns the error of the close
// when nothing else failed, and the program catches it by its type.
func TestCloseErrors(t *testing.T) {
	tests := []struct {
		name string
		call string // Reads from gen and fails with CloseErr.
		out  string // What the call writes before it fails.
	}{
		// The generator is closed early: the native, or the iterator that it
		// returns, stops reading before the end.
		{name: "first", call: `first(gen(1, 2))`},
		{name: "has", call: `has(gen(1, 2), 1)`},
		{name: "take_at_count", call: `for v in take(gen(1, 2), 1) {}`},
		{name: "take_close", call: `first(take(gen(1, 2), 5))`},
		{name: "batch", call: `first(batch(gen(1, 2), 1))`},
		{name: "filter", call: `first(filter(gen(1, 2), func(v) { return true }))`},
		{name: "flatten", call: `first(flatten(gen(1, 2)))`},
		{name: "map", call: `first(map(gen(1, 2), func(v) { return v }))`},
		{name: "probe_iter", call: `first(probe_iter(gen(1, 2), "x"))`, out: "x 1\n"},

		// A reader whose close closes the generator: read stops at 3 bytes, with
		// the generator after its second value. (read of the whole stream
		// reaches the end of the generator, whose error Read returns first.)
		{name: "read", call: `read(take(stream(gen(1, 2)), 3))`},

		// The generator is read to its end.
		{name: "next", call: `
			var it = gen(1, 2)
			next(it)
			next(it)
			next(it)
		`},
		{name: "print_iter", call: `print_iter(gen(1, 2))`, out: "1\n2\n"},
		{name: "print_table", call: `print_table(gen({a: 1}, {a: 2}))`, out: "a \n1 \n2 \n"},
		{name: "reduce", call: `reduce(gen(1, 2), sum)`},
		{name: "stat", call: `sum(gen(1, 2))`},
		{name: "mapreduce", call: `mapreduce(gen({a: 1}, {a: 2}), ".a", sum)`},
		{name: "list_from_iter", call: `sort(gen(2, 1))`},
	}

	for _, tt := range tests {
		runSubLog(t, tt.name, closeErrorsPrelude+`
			try {
				`+tt.call+`
				print("no error")
			} catch e of CloseErr {
				print(e.message)
			}
		`, tt.out+"close failed: from defer")
	}
}

// When another error is already leaving, it wins: the error of closing the
// iterator is dropped. The iterator is closed all the same.
func TestCloseErrorsOwnErrorWins(t *testing.T) {
	runSubLog(t, "reducer_fails", closeErrorsPrelude+`
		var OwnError = error.new("own error")
		var it = gen(1, 2)
		try {
			reduce(it, func(acc) {
				return accum.setup(acc, func(v) { throw OwnError("add") }, & -> nil)
			})
		} catch e of OwnError {
			print(e.message)
		}
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
own error: add
iter_closed=true
`)
}

// closeFaultPrelude declares OwnError, the error with a type that the natives of
// TestCloseFaultOutranksTheErrorThatIsLeaving fail with, and gen(a, b), a generator
// that yields a and b and, when it is closed, prints "gen closed" and divides by
// zero from a defer.
const closeFaultPrelude = `
	var OwnError = error.new("own error")

	func gen(a, b) {
		defer func() {
			print("gen closed")
			var z = 1 / 0
		}()
		yield a
		yield b
	}
`

// A native that closes an iterator while an error of its own is leaving: when the
// close fails with a fault, the fault goes on instead of the error, which a clause
// of the program would have caught, and the program ends with it. When the close
// fails with an error that has a type, the native's own error is the one that
// goes on. Each case is one of the ways a native closes: through core.CloseIter
// (reduce), on its error path (filter), and through the VM, which closes the
// iterator of a native iterator whose next failed (skip_while).
func TestCloseFaultOutranksTheErrorThatIsLeaving(t *testing.T) {
	tests := []struct {
		name string
		call string // Reads from gen and fails with OwnError("fail").
	}{
		{name: "reduce", call: `
			reduce(gen(1, 2), func(acc) {
				return accum.setup(acc, func(v) { throw OwnError("fail") }, & -> nil)
			})`},
		{name: "filter", call: `first(filter(gen(1, 2), func(v) { throw OwnError("fail") }))`},
		{name: "skip_while", call: `for v in skip_while(gen(1, 2), func(v) { throw OwnError("fail") }) {}`},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/fault", func(t *testing.T) {
			out := btesting.RunFault(t, closeFaultPrelude+`
				try {
					`+tt.call+`
					print("no error")
				} catch e of OwnError {
					print("caught", e.message)
				}
				print("not reached")
			`, "divide by zero")
			require.Equal(t, "gen closed", out)
		})

		// gen throws CloseErr from its defer, as in closeErrorsPrelude.
		t.Run(tt.name+"/typed", func(t *testing.T) {
			btesting.RunO(t, closeErrorsPrelude+`
				var OwnError = error.new("own error")
				try {
					`+tt.call+`
					print("no error")
				} catch e of OwnError {
					print("caught", e.message)
				}
			`, `caught own error: fail`)
		})
	}
}

// flatten closes two iterators: the one it reads from, and the one that it is
// reading. Their errors combine as the cleanup of any other native does: the
// first goes on, unless the second is a fault and the first is not.
func TestFlattenCloseCombinesTheErrorsOfItsTwoIterators(t *testing.T) {
	const prelude = `
		var CloseErr = error.new("close failed")

		func inner() {
			defer func() {
				print("inner closed")
				var z = 1 / 0
			}()
			yield 1
			yield 2
		}

		func outer() {
			defer func() {
				print("outer closed")
				throw CloseErr("from outer")
			}()
			yield inner()
			yield inner()
		}
	`
	out := btesting.RunFault(t, prelude+`
		try {
			first(flatten(outer()))
			print("no error")
		} catch e of CloseErr {
			print("caught", e.message)
		}
		print("not reached")
	`, "divide by zero")
	require.Equal(t, "outer closed\ninner closed", out)
}
