package json_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// A list or a map that contains itself, directly or through others, has no JSON
// form: encode and pretty return an error. They used to recurse until the Go stack
// overflowed, which ended the process (issue #74).
func TestJsonEncodeCycle(t *testing.T) {
	values := []struct {
		name string
		// decl declares v, the value to encode.
		decl string
	}{
		{"list", `
			var v = [1]
			v[0] = v
		`},
		{"map", `
			var v = { a: 1 }
			v.self = v
		`},
		{"list_and_map", `
			var v = [nil]
			var m = { v: v }
			v[0] = m
		`},
	}

	for _, fn := range []string{"encode", "pretty"} {
		for _, c := range values {
			t.Run(fn+"_"+c.name, func(t *testing.T) {
				m := vm.NewVM(btesting.CompileSource(t, c.decl+"json."+fn+"(v)"))
				err := m.Run(nil)
				require.ErrorContains(t, err, "json: cannot encode a value that contains itself")
			})
		}
	}
}

// A list or a map that appears twice and does not contain itself is not a cycle:
// it is written in full both times.
func TestJsonEncodeSharedValue(t *testing.T) {
	btesting.RunSubO(t, "list", `
		var xs = [1, "a"]
		print(json.encode([xs, xs]))
		print(json.encode({ x: xs, y: xs }))
	`, `
[[1,"a"],[1,"a"]]
{"x":[1,"a"],"y":[1,"a"]}
`)

	btesting.RunSubO(t, "map", `
		var m = { a: 1 }
		print(json.encode([m, m]))
		print(json.encode({ x: m, y: m }))
	`, `
[{"a":1},{"a":1}]
{"x":{"a":1},"y":{"a":1}}
`)
}
