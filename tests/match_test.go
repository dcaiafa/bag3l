package tests

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The word match is reserved (specs/match.md, section 7), which still leaves it
// valid as a key of a map literal. The word when stays a name (D3).
func TestMatchIsReserved(t *testing.T) {
	RunSubO(t, "key of a map literal", `print({match: 1}["match"])`, `1`)
	RunSubO(t, "when is not reserved", `var when = 2; print(when)`, `2`)

	errorTests := []struct {
		name string
		prog string
		err  string
	}{
		{"variable", `var match = 1`, "main.b3:1:5: unexpected MATCH"},
		{"after a dot", `var m = {}; print(m.match)`, "main.b3:1:21: unexpected MATCH"},
		{"parameter", `func f(match) { }`, "main.b3:1:8: unexpected MATCH"},
	}
	for _, test := range errorTests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.ErrorContains(t, err, test.err)
		})
	}
}

func TestMatchCommandLine(t *testing.T) {
	const prog = `
		!param args {type: "[]str"}

		func add(text) {
			print("add", text)
		}
		func finish(ids) {
			print("finish", ids)
		}
		func show() {
			print("show")
		}

		match args {
			[] {
				print("usage: todo add TEXT | done N... | list")
			}
			["add", var text] {
				add(text)
			}
			["done", var first, var others...] {
				finish([first, others...])
			}
			["list"], ["ls"] {
				show()
			}
			[var command, ...] {
				print(f"unknown command: {command}")
			}
		}
	`

	tests := []struct {
		name string
		args []string
		out  string
	}{
		{"no arguments", nil, "usage: todo add TEXT | done N... | list"},
		{"add", []string{"add", "milk"}, "add milk"},
		{"done with one", []string{"done", "1"}, "finish [1]"},
		{"done with several", []string{"done", "1", "2", "3"}, "finish [1 2 3]"},
		{"list", []string{"list"}, "show"},
		{"ls", []string{"ls"}, "show"},
		{"unknown", []string{"rm", "1"}, "unknown command: rm"},
		{"add without text", []string{"add"}, "unknown command: add"},
	}
	for _, test := range tests {
		args := vm.NewList()
		for _, arg := range test.args {
			args.Add(vm.NewString(arg))
		}
		RunSubPO(t, test.name, prog, map[string]vm.Value{"args": args}, test.out)
	}
}

func TestMatchEvents(t *testing.T) {
	RunO(t, `
		var header_height = 10

		func insert(key) {
			print("insert", key)
		}
		func click_header(x) {
			print("header", x)
		}
		func click(x, y) {
			print("click", x, y)
		}

		func handle(event) {
			match event {
				{type: "key", key: "q", ...} {
					return
				}
				{type: "key", var key, ...} {
					insert(key)
				}
				{type: "click", pos: [var x, var y], ...} when y < header_height {
					click_header(x)
				}
				{type: "click", pos: [var x, var y], ...} {
					click(x, y - header_height)
				}
				_ {
					print("ignored:", event)
				}
			}
			print("handled")
		}

		handle({type: "key", key: "q", ctrl: true})
		handle({type: "key", key: "a"})
		handle({type: "click", pos: [1, 2]})
		handle({type: "click", pos: [3, 14], button: 1})
		handle({type: "click", pos: [5]})
		handle(7)
	`, `
insert a
handled
header 1
handled
click 3 4
handled
ignored: {type: "click", pos: [5]}
handled
ignored: 7
handled
	`)
}

func TestMatchLines(t *testing.T) {
	RunO(t, `
		func process(line) {
			print("process", line)
		}

		for line in ["a", "", "  # comment", "b # c", "__END__", "d"] {
			match line {
				"", r`+"`"+`^\s*#`+"`"+` { continue }
				"__END__"    { break }
				_            { process(line) }
			}
		}
		print("end")
	`, `
process a
process b # c
end
	`)
}

func TestMatchCompileErrors(t *testing.T) {
	errorTests := []struct {
		name string
		prog string
		err  string
	}{
		{
			"clause that matches everything is not last",
			`match 1 { _ {}; 2 {} }`,
			"main.b3:1:11: a clause that matches everything must be the last clause of its match",
		},
		{
			"variable with several patterns",
			`match 1 { 1, [var x], var y {} }`,
			"main.b3:1:15: a clause with several patterns cannot declare variables",
		},
		{
			"two rests in a list",
			`match 1 { [..., var a...] {} }`,
			"main.b3:1:17: a list pattern can have only one `...`",
		},
		{
			"two rests in a map",
			`match 1 { {..., a: 1, ...} {} }`,
			"main.b3:1:23: a map pattern can have only one `...`",
		},
		{
			"duplicate key",
			`match 1 { {a: 1, var a} {} }`,
			`main.b3:1:18: duplicate key "a" in a map pattern`,
		},
		{
			"word other than when",
			`match 1 { 1 where true {} }`,
			`main.b3:1:13: expected "when" or "{" after the pattern, found "where"`,
		},
		{
			// The condition of a guard keeps its own position, not that of `when`.
			"unknown symbol in a guard",
			`match 1 { 1 when x { } }`,
			`main.b3:1:18: Symbol "x" not found.`,
		},
	}
	for _, test := range errorTests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.ErrorContains(t, err, test.err)
		})
	}
}
