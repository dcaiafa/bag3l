package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func TestDontClose(t *testing.T) {
	btesting.RunSubO(t, "with", `
		var it = range(4)

		print(it | dont_close | take(2) | List)
		print(it | List)
`, `[0 1]
[2 3]`)

	// Whoever asks for none of the values still learns whether there is one.
	btesting.RunSubO(t, "no_values_asked", `
		func gen() {
			yield "a"
			yield "b"
		}
		for i in enumerate(dont_close(gen())) {
			print(i)
		}

		var it = dont_close(iterate([1]))
		var ok = next(it)
		print(ok)
		ok = next(it)
		print(ok)
`, `
0
1
true
false
`)

	btesting.RunSubErr(t, "without", `
		var it = range(4)

		print(it | take(2) | List)
		print(it | List)
`, vm.ErrIteratorClosed)
}
