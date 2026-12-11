package global_test

import (
	"testing"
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
