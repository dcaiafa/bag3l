package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/lib/global"
)

func TestAvg(t *testing.T) {
	btesting.RunSubO(t, `accum`, `
		var a = avg(nil, 1)
		a = avg(a, 2)
		a = avg(a, 3)
		a = avg(a, 4.5)
		a = avg(a)
		print(a)
	`, `2.625`)
	btesting.RunSubO(t, `accum_nil`, `
		var a = avg(nil, 1)
		a = avg(a, 2)
		a = avg(a, 3)
		a = avg(a, 4.5)
		a = avg(a, nil)
		print(a)
	`, `2.625`)
	btesting.RunSubO(t, `err_accum_nil`, `avg(nil) | print()`, `<nil>`)
	btesting.RunSubErr(t, `err_accum_not_num`, `
		var a = avg(nil, 1)
		a = avg(a, 2)
		a = avg(a, "foo")
		a = avg(a, 4.5)
		a = avg(a, nil)
		print(a)
	`, global.ErrAvgUsage)
	btesting.RunSubErr(t, `err_accum_args`, `avg(nil, 1, 2)`, global.ErrAvgUsage)
	btesting.RunSubErr(t, `err_accum_empty`, `avg(nil, nil)`, global.ErrAvgUsage)

	btesting.RunSubO(t, `args`, `print(avg(1, 2, 3, 4.5))`, `2.625`)
	btesting.RunSubErr(t, `err_args_not_num`, `print(avg(1, 2, "foo", 4.5))`, global.ErrAvgUsage)
	btesting.RunSubErr(t, `err_args_usage`, `print(avg())`, global.ErrAvgUsage)

	btesting.RunSubO(t, `iter`, `print(avg([1, 2, 3, 4.5]))`, `2.625`)
	btesting.RunSubO(t, `iter_iterator`, `print(range(1, 5) | avg)`, `2.5`)
	btesting.RunSubO(t, `iter_empty`, `print(avg([]))`, `<nil>`)
	btesting.RunSubErr(t, `err_iter_not_num`, `print(avg([1, 2, "foo", 4.5]))`, global.ErrAvgUsage)
	btesting.RunSubErr(t, `err_not_iterable`, `print(avg("foo"))`, global.ErrAvgUsage)

	// reduce calls avg(nil, v), avg(accum, v) and, at the end, avg(accum).
	btesting.RunSubO(t, `reduce`, `reduce([1, 2, 3, 4.5], avg) | print()`, `2.625`)
	btesting.RunSubO(t, `reduce_empty`, `reduce([], avg) | print()`, `<nil>`)

	// map_reduce ends the accumulation with avg(accum, nil).
	btesting.RunSubO(t, `map_reduce`, `
		var res = map_reduce([{g: "a", x: 1}, {g: "a", x: 2}, {g: "b", x: 4}],
			".g", [{ reduce: avg, pick: .x }])
		print(res.a[0], res.b[0])
	`, `1.5 4`)
}
