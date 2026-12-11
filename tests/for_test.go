package tests

import "testing"

func TestForStmt(t *testing.T) {
	RunSubO(t, "iter", `
		for x in range(1,4) {
    	print(x)
		}
	`, `
1
2
3
`)

	RunSubO(t, "iter_close_at_end", `
		var it = range(1, 4) | iterate
		for x in it {
			print(x)
		}
		print(harness.is_iter_closed(it))
`, `
1
2
3
true
`)

	RunSubO(t, "iter_close_after_break", `
		var it = range(1, 4) | iterate
		for x in it {
			print(x)
			if x == 2 {
				break
			}
		}
		print(harness.is_iter_closed(it))
`, `
1
2
true
`)

	RunSubO(t, "iter_close_after_error", `
		var it = range(1, 4) | iterate
		try {
			for x in it {
				print(x)
				if x == 2 {
					throw "boom"
				}
			}
		} catch e {
    	print(e.message)
		}
		print(harness.is_iter_closed(it))
`, `
1
2
boom
true
`)

	// The iterator is closed with $close_iter($iter, nil) when the loop ends
	// or breaks: an error from closing it leaves the loop.
	RunSubO(t, "iter_close_error_after_break", `
		func gen() {
			defer func() {
				throw "close failed"
			}()
			yield 1
			yield 2
		}
		try {
			for x in gen() {
				print(x)
				break
			}
		} catch e {
			print(e.message)
		}
`, `
1
close failed
`)

	// When an error leaves the loop the iterator is closed with
	// $close_iter($iter, $e): an error with a type from closing it is dropped, and
	// the error that left the loop is the one that is caught. A fault from closing
	// it is not dropped (TestFaultFromTheCloseOfALoopOutranksAnErrorWithAType).
	RunSubO(t, "iter_close_error_dropped_after_error", `
		func gen() {
			defer func() {
				throw "close failed"
			}()
			yield 1
			yield 2
		}
		try {
			for x in gen() {
				print(x)
				throw "boom"
			}
		} catch e {
			print(e.message)
		}
`, `
1
boom
`)

	RunSubO(t, "break", `
		for x in range(1,10) {
			if x == 5 {
				break
			}
    	print(x)
		}
	`, `
1
2
3
4
`)

	// A break leaves the innermost loop only: the outer loop goes on.
	RunSubO(t, "break_nested", `
		for i in [0, 1] {
			for j in [0, 1, 2] {
				if j == 1 {
					break
				}
				print(i, j)
			}
			print("after", i)
		}
	`, `
0 0
after 0
1 0
after 1
`)

	RunSubO(t, "continue", `
		for x in range(1,5) {
			if x == 2 {
				continue
			}
    	print(x)
		}
	`, `
1
3
4
`)

	RunSubO(t, "continue_nested", `
		for x in range(1,5) {
			for y in ["a", "b"] {
				if y == "a" {
					continue
				}
				print(y)
			}
    	print(x)
		}
	`, `
b
1
b
2
b
3
b
4
`)

	RunSubO(t, "for_array", `
		for x in ["foo", "bar"] {
    	print(x)
		}
	`, `
foo
bar
`)

	RunSubO(t, "for_array_empty", `
		print("begin")
		for x in [] {
    	print(x)
		}
		print("end")
	`, `
begin
end
`)

	RunSubO(t, "for_object", `
		var d = {
			x: 1
			y: { z: 2 }
		}
		for k, v in d {
			print(k, v)
		}
	`, `
x 1
y {z: 2}
`)

	RunSubO(t, "for_object_key_only", `
		var d = {
			x: 1
			y: { z: 2 }
		}
		for k in d {
			print(k)
		}
	`, `
x
y
`)

	RunSubO(t, "for_object_empty", `
		print("begin")
		for k, v in {} {
			print(k, v)
		}
		print("end")
	`, `
begin
end
`)

	RunSubO(t, "closure", `
		for i in [1,2] {
			print((&x -> x+i)(i))
		}
`, `
2
4
`)
}
