package tests

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func TestIter(t *testing.T) {
	RunSubO(t, "simple", `
		func iterable() {
			yield 1
			yield 2
		}
		for i in iterable() {
    	print(i)
		}
`, `
1
2
`)

	RunSubO(t, "simple2", `
		func iterable() {
			yield 1,10
			yield 2,20
		}
		for i,j in iterable() {
    	print(i,j)
		}
`, `
1 10
2 20
`)

	RunSubO(t, "a_little_more_complex", `
		func counter(n, m) {
			var last
			for i in range(n) {
				var res = mod(i, m)
				yield res, last
				last = res
			}
		}
		for i, l in counter(5, 3) {
			print(i, l)
		}
	`, `
0 <nil>
1 0
2 1
0 2
1 0
`)

	RunSubO(t, "return", `
		func iter(x) {
			for i in range(1000) {
				if i > x {
					return
				}
				yield i
			}
		}
		for i in iter(3) {
    	print(i)
		}
`, `
0
1
2
3
`)

	RunSubErr(t, "call_again_after_ended", `
		func iter() {
			yield 1
			yield 2
		}
		var i = iter()
		for x in i {
		}
		for x in i {
		}
`, vm.ErrIteratorClosed)

	RunSubO(t, "nil", `
		print("begin")
		for x, y in nil {
    	print("not reached")
		}
		print("end")
`, `
begin
end
`)

	RunSubO(t, "nested", `
func sum(iter) {
	var s = 0
	for v in iter {
		s = s + v
	}
	return s
}

func pass(iter) {
	for v in iter {
		yield v
	}
}

range(4) | pass | sum | print
`, `
6
`)
}

// next gives the values that the body yields and then a Bool that says whether
// there was one. The call that finds that the body has finished gives nils and
// false, and closes the iterator, so a call after that one is a fault.
func TestIterNext(t *testing.T) {
	RunSubO(t, "no_locals", `
		func it() {
			yield 1
			yield 2
		}
		var i = it()
		var v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
`, `
1 true
2 true
<nil> false
`)

	RunSubO(t, "with_locals", `
		func it() {
			var a = 10
			var b = 20
			yield a
			yield b
		}
		var i = it()
		var v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
`, `
10 true
20 true
<nil> false
`)

	RunSubO(t, "multiple_values", `
		func it() {
			var a = 1
			yield a, "x"
		}
		var i = it()
		var p, q, ok = next(i)
		print(p, q, ok)
		p, q, ok = next(i)
		print(p, q, ok)
`, `
1 x true
<nil> <nil> false
`)

	RunSubO(t, "finishes_in_catch", `
		func it() {
			var a = 5
			try {
				yield 1
				throw "boom"
			} catch e {
				yield a
				yield e.message
			}
		}
		var i = it()
		var v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
`, `
1 true
5 true
boom true
<nil> false
`)

	RunSubErrO(t, "after_the_end", `
		func it() {
			yield 1
		}
		var i = it()
		var v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print(v, ok)
		v, ok = next(i)
		print("not reached")
`, `
1 true
<nil> false
`, vm.ErrIteratorClosed)
}

// An iterator cannot be resumed or closed while its body is running. The
// error is not catchable, and it ends the activation that was running.
func TestIterReentrant(t *testing.T) {
	RunSubErrO(t, "next_before_first_yield", `
		var it
		func gen() {
			print("enter")
			next(it)
			yield 1
		}
		it = gen()
		next(it)
`, `
enter
`, vm.ErrIteratorRunning)

	RunSubErrO(t, "next_after_yield", `
		var it
		func gen() {
			var a = "A"
			yield 1
			print("resumed", a)
			next(it)
			print("not reached")
			yield 2
		}
		it = gen()
		var v, ok = next(it)
		print(v, ok)
		v, ok = next(it)
		print(v, ok)
`, `
1 true
resumed A
`, vm.ErrIteratorRunning)

	RunSubErrO(t, "for_over_self", `
		var it
		func gen() {
			defer print("deferred")
			yield 1
			for v in it {
				print("not reached")
			}
			yield 2
		}
		it = gen()
		for v in it {
			print(v)
		}
`, `
1
deferred
`, vm.ErrIteratorRunning)

	RunSubErrO(t, "close_self", `
		var it
		func gen() {
			defer print("deferred")
			yield 1
			close(it)
			print("not reached")
			yield 2
		}
		it = gen()
		for v in it {
			print(v)
		}
`, `
1
deferred
`, vm.ErrIteratorRunning)

	RunSubErrO(t, "not_catchable", `
		var it
		func gen() {
			yield 1
			try {
				next(it)
			} catch e {
				print("not reached")
			}
			yield 2
		}
		it = gen()
		var v, ok = next(it)
		print(v, ok)
		v, ok = next(it)
		print(v, ok)
`, `
1 true
`, vm.ErrIteratorRunning)

	// The failed resume ends the coroutine that attempted it, and with it the
	// run. The activation that was already running carries on undisturbed.
	RunSubErrO(t, "from_another_coroutine", `
		import "co"
		var it
		func gen() {
			defer print("deferred")
			var a = "A"
			yield 1
			co.start(func() {
				next(it)
				print("not reached")
			})
			print("body continues", a)
			yield 2
		}
		it = gen()
		for v in it {
			print(v)
		}
`, `
1
body continues A
2
deferred
`, vm.ErrIteratorRunning)
}

// An iterator cannot be called: next takes its values.
func TestIterCannotBeCalled(t *testing.T) {
	for _, tc := range []struct{ name, iter string }{
		{"generator", `(func() { yield 1 })()`},
		{"range", `range(3)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, err := run(`
				var it = `+tc.iter+`
				try {
					it()
				} catch e {
					print("caught")
				}
			`, nil)
			require.True(t, vm.IsFault(err), "error: %v", err)
			require.ErrorContains(t, err, `cannot call "Iter"`)
			require.Empty(t, output)
		})
	}
}
