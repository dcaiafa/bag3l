package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestCount(t *testing.T) {
	// Accumulator form: count(nil, v) starts one, count(accum, v) counts a
	// value, and count(accum) or count(accum, nil) ends it, as reduce and
	// map_reduce make their calls.
	btesting.RunSubO(t, `accum`, `
		var a = count(nil, 1)
		a = count(a, "x")
		a = count(a, 2.5)
		print(a, count(a), count(a, nil))
	`, `<count> 3 3`)

	// A nil accumulator is an empty one.
	btesting.RunSubO(t, `accum_nil`, `
		print(count(nil), count(nil, nil))
	`, `0 0`)

	// Values as arguments. A nil one is not counted.
	btesting.RunSubO(t, `args`, `
		print(count(1, nil, 3), count("a", "b", "c"))
	`, `2 3`)

	// One iterable argument: its values are counted, but a nil one.
	btesting.RunSubO(t, `iter`, `
		print(count([1, nil, 3, 4]), count(range(5)))
	`, `3 5`)
	btesting.RunSubO(t, `iter_empty`, `print(count([]))`, `0`)

	// reduce calls count(nil, v), count(accum, v) and, at the end,
	// count(accum).
	btesting.RunSubO(t, `reduce`, `print(reduce([1, 2, 3], count))`, `3`)
	btesting.RunSubO(t, `reduce_empty`, `print(reduce([], count))`, `0`)

	// map_reduce ends the accumulation with count(accum, nil).
	btesting.RunSubO(t, `map_reduce`, `
		var res = map_reduce([{g: "a"}, {g: "a"}, {g: "b"}],
			".g", [{ reduce: count }])
		print(res.a[0], res.b[0])
	`, `2 1`)

	// The usage errors are count's own: they keep their text, and a try
	// catches them. Legacy quirk, kept: with no argument the text is sum's
	// usage.
	btesting.RunSubO(t, `err_usage`, `
		try {
			count()
		} catch e {
			print(e.message)
		}
	`, `invalid usage. Expected: sum(int|float...) or sum(iter)`)
	btesting.RunSubO(t, `err_accum_args`, `
		try {
			count(nil, 1, 2)
		} catch e {
			print(e.message)
		}
	`, `invalid usage. Expected count(accum, any) or count(iter) or count(any...)`)
}
