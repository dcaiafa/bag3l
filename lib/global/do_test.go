package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestDo(t *testing.T) {
	btesting.RunSubO(t, "do_basic", `
    var sum = 0
    func add(v) { sum = sum + v }
    range(5) | do(add)
    print(sum)
  `, `10`)

	btesting.RunSubO(t, "do_with_print", `
    func f(v) { print(v) }
    range(3) | do(f)
  `, `0
1
2`)

	btesting.RunSubO(t, "do_empty_iter", `
    func f(v) { print(v) }
    [] | do(f)
    print("done")
  `, `done`)

	btesting.RunSubO(t, "do_with_map", `
    func f(m) { print(m.a) }
    [{a: 1}, {a: 2}] | do(f)
  `, `1
2`)
}

// do closes its iterator when the callback fails, and the error of the
// callback reaches the caller.
func TestDoClosesIteratorOnFailure(t *testing.T) {
	btesting.RunSubO(t, "do_closes_generator_when_fn_throws", `
    func gen() {
      defer print("closed")
      yield 1
      yield 2
    }

    var OwnError = error.new("own error")
    try {
      gen() | do(func(x) { throw OwnError("boom") })
    } catch e of OwnError {
      print("caught", e.message)
    }
  `, `closed
caught own error: boom`)

	btesting.RunSubO(t, "do_closes_generator_at_end", `
    func gen() {
      defer print("closed")
      yield 1
      yield 2
    }

    gen() | do(func(x) { print(x) })
    print("after")
  `, `1
2
closed
after`)
}
