package accum_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestFold(t *testing.T) {
	// With init, fn is called for every value, starting from init.
	btesting.RunSubO(t, `init`, `
		var r = accum.fold(func(a, v) {
			print("fn", a, v)
			return a + v
		}, 10)
		var acc = accum.new()
		r(acc)
		accum.add(acc, 1)
		accum.add(acc, 2)
		print(accum.result(acc))
	`, `
fn 10 1
fn 11 2
13
`)

	// Without it, the first value is the accumulated value, and fn is first
	// called for the second one.
	btesting.RunSubO(t, `no_init`, `
		var r = accum.fold(func(a, v) {
			print("fn", a, v)
			return a + v
		})
		var acc = accum.new()
		r(acc)
		accum.add(acc, 1)
		print("result", accum.result(acc))
		accum.add(acc, 2)
		accum.add(acc, 3)
		print(accum.result(acc))
	`, `
result 1
fn 1 2
fn 3 3
6
`)

	// Nothing added: the result is init, or nil without one.
	btesting.RunSubO(t, `nothing_added`, `
		var with_init = accum.new()
		var r1 = accum.fold(&a, v -> a + v, 10)
		r1(with_init)
		var without_init = accum.new()
		var r2 = accum.fold(&a, v -> a + v)
		r2(without_init)
		print(accum.result(with_init), accum.result(without_init))
	`, `10 <nil>`)

	// A nil value reaches fn like any other: as a value to add, and as the
	// first value, which is then the accumulated value.
	btesting.RunSubO(t, `nil_value`, `
		var r1 = accum.fold(func(a, v) {
			print("fn", a, v)
			return 1
		}, 0)
		var acc1 = accum.new()
		r1(acc1)
		accum.add(acc1, nil)
		print(accum.result(acc1))

		var r2 = accum.fold(func(a, v) {
			print("fn", a, v)
			return v
		})
		var acc2 = accum.new()
		r2(acc2)
		accum.add(acc2, nil)
		accum.add(acc2, 5)
		print(accum.result(acc2))
	`, `
fn 0 <nil>
1
fn <nil> 5
5
`)

	// fn is called once for each value, and never a last time for the result.
	btesting.RunSubO(t, `calls`, `
		var calls = 0
		var r = accum.fold(func(a, v) {
			calls = calls + 1
			return a + v
		}, 0)
		var acc = accum.new()
		r(acc)
		accum.add(acc, 1)
		accum.add(acc, 2)
		accum.add(acc, 3)
		print(calls)
		accum.result(acc)
		accum.result(acc)
		print(calls)
	`, `
3
3
`)

	// An init of nil is an init: fn is called for the first value.
	btesting.RunSubO(t, `init_nil`, `
		var r = accum.fold(func(a, v) {
			print("fn", a, v)
			return v
		}, nil)
		var acc = accum.new()
		r(acc)
		accum.add(acc, 7)
		print(accum.result(acc))
	`, `
fn <nil> 7
7
`)
}
