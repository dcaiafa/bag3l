package tests

import "testing"

func TestWhile(t *testing.T) {
	RunSubO(t, "simple", `
		var x = 0
		while x < 3 {
    	print(x)
			x = x + 1
		}
	`, `
0
1
2
	`)

	RunSubO(t, "break", `
		var x = 0
		while x < 3 {
    	print(x)
			if x == 1 {
				break
			}
			x = x + 1
		}
	`, `
0
1
	`)

	RunSubO(t, "continue", `
		var x = 0
		while x < 3 {
			x = x + 1

			if x == 2 {
				continue
			}

    	print(x)
		}
	`, `
1
3
	`)

	// A break leaves the innermost loop only: the outer loop goes on.
	RunSubO(t, "break_nested", `
		var i = 0
		while i < 2 {
			var j = 0
			while j < 3 {
				if j == 1 {
					break
				}
				print(i, j)
				j = j + 1
			}
			print("after", i)
			i = i + 1
		}
	`, `
0 0
after 0
1 0
after 1
	`)

	RunSubO(t, "continue_nested", `
		var i = 0
		while i < 2 {
			i = i + 1
			var j = 0
			while j < 3 {
				j = j + 1
				if j == 2 {
					continue
				}
				print(i, j)
			}
			print("after", i)
		}
	`, `
1 1
1 3
after 1
2 1
2 3
after 2
	`)
}
