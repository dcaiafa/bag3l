package maps_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
)

// closingGen is a generator that prints "closed" when it is closed, to show
// whether maps.make closed the iterator.
const closingGen = `
	func gen() {
		defer print("closed")
		yield 1
		yield 2
	}
`

// maps.make closes its iterator on every path: the risk is a return that comes
// before the close.
func TestMakeClosesTheIterator(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		btesting.RunSubO(t, "with_f", closingGen+`
			print(maps.make(gen(), func(x) { return [x, x] }))
		`, `
closed
{[1]: 1, [2]: 2}
`)
		btesting.RunSubO(t, "without_f", closingGen+`
			print(maps.make(gen()))
		`, `
closed
{[1]: true, [2]: true}
`)
	})

	// A fault is not caught by a try, so the output shows the defers that run
	// as it leaves the program.
	faults := []struct {
		name string
		prog string
		msg  string
	}{
		{
			name: "f_returns_non_list",
			prog: `maps.make(gen(), func(x) { return x })`,
			msg:  `conversion func must return "List"; instead it returned Int`,
		},
		{
			name: "f_returns_list_of_wrong_length",
			prog: `maps.make(gen(), func(x) { return [x] })`,
			msg: "conversion func must return a list with 2 elements (key and value); " +
				"instead it returned a list with 1 elements",
		},
	}
	for _, tt := range faults {
		t.Run(tt.name, func(t *testing.T) {
			out := btesting.RunFault(t, closingGen+tt.prog, tt.msg)
			require.Equal(t, "closed", out)
		})
	}

	btesting.RunSubO(t, "f_throws", closingGen+`
		try {
			maps.make(gen(), func(x) { throw "f failed" })
		} catch e {
			print(e.message)
		}
	`, `
closed
f failed
`)
}
