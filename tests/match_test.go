package tests

import (
	"fmt"
	"slices"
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
		!param args = [] {type: "[]str"}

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
		// The command line leaves out a parameter that is not given, which then has
		// its default: without one it would be nil, which is not an empty list.
		params := map[string]vm.Value{}
		if len(test.args) > 0 {
			args := vm.NewList()
			for _, arg := range test.args {
				args.Add(vm.NewString(arg))
			}
			params["args"] = args
		}
		RunSubPO(t, test.name, prog, params, test.out)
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
		{
			"variable twice in one pattern",
			`match 1 { [var x, var x] {} }`,
			`main.b3:1:23: there is already something named "x" in the current scope`,
		},
		{
			"unknown name as a pattern",
			`match 1 { x { } }`,
			`main.b3:1:11: Symbol "x" not found.`,
		},
		{
			"wildcard in parentheses",
			`match 1 { (_) { } }`,
			"main.b3:1:12: _ cannot be used as a value",
		},
		{
			"member of the wildcard",
			`match 1 { _.x { } }`,
			"main.b3:1:11: _ cannot be used as a value",
		},
		{
			// The statement is not a loop, so there is nothing for it to leave.
			"break with no loop around the match",
			`match 1 { 1 { break } }`,
			"main.b3:1:15: 'break' can only be used from inside a 'while' or 'for' loop",
		},
		{
			"invalid regex",
			"match 1 { r`(` { } }",
			"main.b3:1:11: Invalid regular expression",
		},
		{
			"if in place of when",
			`match 1 { 1 if true { } }`,
			"main.b3:1:13: unexpected IF",
		},
		{
			"expression without parentheses",
			`match 1 { a + 1 { } }`,
			"main.b3:1:13: unexpected ADD",
		},
		{
			"key without a pattern",
			`match 1 { {name} { } }`,
			"main.b3:1:16: unexpected CCURLY",
		},
		{
			"top level of a file in package form",
			"func main() { }\nmatch 1 { }",
			"main.b3:2:1: Statement outside of a function is not allowed",
		},
	}
	for _, test := range errorTests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.ErrorContains(t, err, test.err)
		})
	}
}

// Each value is matched against patterns that have to accept it and patterns
// that have to reject it, none of which faults (specs/match.md, D8). Each is also
// matched against every type of the language, and types lists those that it
// matches.
func TestMatchPatterns(t *testing.T) {
	allTypes := []string{
		"Nil", "Bool", "Int", "Float", "Str", "List", "Map", "Regex", "Func",
		"Type", "Iter", "Reader", "Writer", "Iterable", "Callable",
	}

	rows := []struct {
		value string
		types []string
		yes   []string
		no    []string
	}{
		{
			value: `nil`,
			types: []string{"Nil"},
			yes:   []string{`nil`},
			no:    []string{`false`, `0`, `""`, `[]`, `{}`, `[...]`, `{...}`, "r`a`"},
		},
		{
			value: `false`,
			types: []string{"Bool"},
			yes:   []string{`false`},
			no:    []string{`nil`, `true`, `0`},
		},
		{
			value: `1`,
			types: []string{"Int"},
			yes:   []string{`1`, `1.0`, `(2 - 1)`, `(Int)`},
			no:    []string{`-1`, `"1"`, `true`, `[1]`, "r`1`", `(Str)`},
		},
		{
			value: `-1.5`,
			types: []string{"Float"},
			yes:   []string{`-1.5`},
			no:    []string{`1.5`},
		},
		{
			value: `97`,
			types: []string{"Int"},
			yes:   []string{`'a'`},
			no:    []string{`"a"`},
		},
		{
			value: `"v12"`,
			types: []string{"Str"},
			yes:   []string{`"v12"`, "r`^v\\d+$`", "r`1`", `f"v{12}"`},
			no:    []string{"r`^\\d`", `["v12"]`},
		},
		{
			value: `[]`,
			types: []string{"List", "Iterable"},
			yes:   []string{`[]`, `[...]`},
			no:    []string{`{}`, `[_]`, `[_, ...]`, `nil`},
		},
		{
			value: `[1, 2]`,
			types: []string{"List", "Iterable"},
			yes: []string{
				`[1, 2]`, `[_, 2]`, `[1, ...]`, `[..., 2]`, `[1, ..., 2]`,
				`[1, 2, ...]`, `[Int, Int]`,
			},
			no: []string{`[1]`, `[2, 1]`, `[1, 2, _]`, `[1, ..., _, 2]`, `[Int, Str]`},
		},
		{
			value: `{}`,
			types: []string{"Map", "Iterable"},
			yes:   []string{`{}`, `{...}`},
			no:    []string{`[]`, `{a: _}`, `{a: _, ...}`},
		},
		{
			value: `{a: nil}`,
			types: []string{"Map", "Iterable"},
			yes:   []string{`{a: nil}`, `{a: _}`, `{["a"]: nil}`},
			no:    []string{`{}`, `{a: 1}`, `{b: nil}`, `{a: _, b: _}`},
		},
		{
			value: `{a: 1, b: 2}`,
			types: []string{"Map", "Iterable"},
			yes:   []string{`{b: 2, a: 1}`, `{a: 1, ...}`, `{..., b: _}`, `{a: Int, b: Int}`},
			no:    []string{`{a: 1}`, `{a: 2, ...}`, `{c: _, ...}`, `{a: Str, ...}`},
		},
		{
			value: `{[1]: 2}`,
			types: []string{"Map", "Iterable"},
			yes:   []string{`{[1]: 2}`, `{[1]: 2.0}`},
			no:    []string{`{[1.0]: 2}`},
		},
		{
			value: `[{a: [1, 2]}, 3]`,
			types: []string{"List", "Iterable"},
			yes:   []string{`[{a: [_, 2]}, 3]`, `[{a: [1, ...], ...}, _]`},
			no:    []string{`[{a: [2, _]}, 3]`},
		},
		{
			value: `print`,
			types: []string{"Func", "Callable"},
			yes:   []string{`print`},
			no:    []string{`nil`, `1`, `[...]`, `{...}`},
		},
		{
			value: `[1, "a", nil]`,
			types: []string{"List", "Iterable"},
			yes:   []string{`[Int, Str, ...]`, `[Int, Str, Nil]`},
			no:    []string{`[Str, ...]`, `[Int, Str]`},
		},
		{
			value: "r`a`",
			types: []string{"Regex"},
			no:    []string{"r`a`", `"a"`},
		},
		{
			value: `1.5`,
			types: []string{"Float"},
			yes:   []string{`1.5`},
		},
		{
			value: `func() {}`,
			types: []string{"Func", "Callable"},
		},
		{
			value: `range(3)`,
			types: []string{"Iter", "Iterable"},
			no:    []string{`[...]`},
		},
		{
			value: `(func() { yield 1 })()`,
			types: []string{"Iter", "Iterable"},
		},
		{
			// A type matches the pattern of itself, which it is not a value of.
			value: `Int`,
			types: []string{"Int", "Type", "Callable"},
			yes:   []string{`Int`, `Type`},
			no:    []string{`Str`},
		},
		{
			value: `Str`,
			types: []string{"Str", "Type", "Callable"},
		},
		{
			value: `error.IO`,
			types: []string{"Type", "Callable"},
			yes:   []string{`error.IO`},
			no:    []string{`error.Error`, `error.NotFound`},
		},
		{
			value: `error.NotFound()`,
			yes:   []string{`error.NotFound`, `error.IO`, `error.Error`},
			no:    []string{`error.Parse`, `{...}`},
		},
	}

	for _, row := range rows {
		prog := func(pattern string) string {
			return `import "error"; match ` + row.value + " { " + pattern +
				` { print("yes") }; _ { print("no") } }`
		}
		for _, pattern := range row.yes {
			RunSubO(t, row.value+" matches "+pattern, prog(pattern), "yes")
		}
		for _, pattern := range row.no {
			RunSubO(t, row.value+" does not match "+pattern, prog(pattern), "no")
		}
		for _, typ := range allTypes {
			if slices.Contains(row.types, typ) {
				RunSubO(t, row.value+" matches "+typ, prog(typ), "yes")
			} else {
				RunSubO(t, row.value+" does not match "+typ, prog(typ), "no")
			}
		}

		// A clause that matches everything has to be the last one, so the
		// wildcard is alone.
		RunSubO(t, row.value+" matches _",
			`import "error"; match `+row.value+` { _ { print("yes") } }`, "yes")
	}
}

// A name in a pattern is a value to compare with (D4).
func TestMatchNames(t *testing.T) {
	RunSubO(t, "a list in a variable matches by identity", `
		var p = [1, 2]
		for v in [p, [1, 2]] {
			match v {
				p { print("same list") }
				_ { print("another list") }
			}
		}
	`, "same list\nanother list")

	RunSubO(t, "a regex in a variable matches a string and itself", `
		var re = r`+"`"+`^v\d+$`+"`"+`
		for v in [re, "v12", "w12", 12] {
			match v {
				re { print("yes") }
				_  { print("no") }
			}
		}
	`, "yes\nyes\nno\nno")

	RunSubO(t, "a dotted name is compared", `
		var c = {mode: "fast"}
		for v in ["fast", "slow"] {
			match v {
				c.mode { print("the mode") }
				_      { print("another") }
			}
		}
	`, "the mode\nanother")

	t.Run("a dotted name that the map lacks is a fault", func(t *testing.T) {
		output, err := run(`
			var c = {}
			print("before")
			try {
				match "fast" {
					c.mode { print("matched") }
					_      { print("no match") }
				}
			} catch e {
				print("caught")
			}
			print("after")
		`, nil)
		require.ErrorContains(t, err, `cannot index value with key "mode"`)
		require.Equal(t, "before", output)
	})
}

func TestMatchBindings(t *testing.T) {
	RunSubO(t, "a variable is visible in the rest of its pattern", `
		for v in [[4, 4], [4, 5]] {
			match v {
				[var x, x] { print("equal", x) }
				_          { print("different") }
			}
		}
	`, "equal 4\ndifferent")

	RunSubO(t, "a name before its var is the one of the outer scope", `
		var x = 1
		for v in [[1, 2], [2, 2]] {
			match v {
				[x, var x] { print("bound", x) }
				_          { print("no match") }
			}
		}
		print("outer", x)
	`, "bound 2\nno match\nouter 1")

	RunSubO(t, "a variable belongs to its clause", `
		var x = "outer"
		match 2 {
			var x when false { print("guarded", x) }
			x                { print("compared with", x) }
			_                { print("not equal to", x) }
		}
		match 2 {
			var x { print("bound", x) }
		}
		print(x)
	`, "not equal to outer\nbound 2\nouter")

	RunSubO(t, "a map pattern binds with and without a key", `
		match {name: "a", match: "b"} {
			{var name, match: var m} { print("bound", name, m) }
			_                        { print("no match") }
		}
	`, "bound a b")

	RunSubO(t, "a variable takes nil but not a missing key", `
		for v in [{a: nil}, {}] {
			match v {
				{a: var x} { print("bound", x) }
				_          { print("missing") }
			}
		}
	`, "bound <nil>\nmissing")

	RunSubO(t, "the block can declare the name again", `
		match 1 {
			var x {
				print("pattern", x)
				var x = 2
				print("block", x)
			}
		}
	`, "pattern 1\nblock 2")

	RunSubO(t, "var _ can be used twice", `
		match [1, 2] {
			[var _, var _] { print("two elements") }
			_              { print("no match") }
		}
	`, "two elements")
}

func TestMatchRests(t *testing.T) {
	RunSubO(t, "a rest in the middle takes the elements between", `
		for v in [[1, 9], [1, 2, 3, 9], [1]] {
			match v {
				[1, var mid..., 9] { print(mid) }
				_                  { print("no match") }
			}
		}
	`, "[]\n[2 3]\nno match")

	RunSubO(t, "a rest alone takes the whole list", `
		for v in [[], [1, 2]] {
			match v {
				[var all...] { print(all) }
				_            { print("no match") }
			}
		}
	`, "[]\n[1 2]")

	RunSubO(t, "a pattern after a rest takes the last element", `
		for v in [[1, 2, 3], [1], []] {
			match v {
				[var init..., var last] { print(init, last) }
				_                       { print("no match") }
			}
		}
	`, "[1 2] 3\n[] 1\nno match")

	RunSubO(t, "patterns after a rest keep their order", `
		match [1, 2, 3, 4] {
			[var a, ..., var b, var c] { print(a, b, c) }
			_                          { print("no match") }
		}
	`, "1 3 4")

	RunSubO(t, "a rest can take no element", `
		match [1] {
			[var rest..., 1] { print("first", rest) }
			_                { print("no match") }
		}
		match [1, 2] {
			[1, var rest..., 2] { print("middle", rest) }
			_                   { print("no match") }
		}
		match [1] {
			[1, var rest...] { print("last", rest) }
			_                { print("no match") }
		}
	`, "first []\nmiddle []\nlast []")

	copyTests := []struct {
		name    string
		pattern string
		out     string
	}{
		{"whole list", `[var rest...]`, "[50 2 3 4 99]"},
		{"start of the list", `[var rest..., 4]`, "[50 2 3 99]"},
		{"middle of the list", `[1, var rest..., 4]`, "[50 3 99]"},
		{"end of the list", `[1, var rest...]`, "[50 3 4 99]"},
	}
	for _, test := range copyTests {
		RunSubO(t, "a rest is a copy of the "+test.name, `
			var subject = [1, 2, 3, 4]
			match subject {
				`+test.pattern+` {
					list.append(rest, 99)
					rest[0] = 50
					print(rest)
				}
				_ { print("no match") }
			}
			print(subject)
		`, test.out+"\n[1 2 3 4]")
	}
}

func TestMatchClosures(t *testing.T) {
	RunSubO(t, "a closure keeps the value of its iteration", `
		var fs = []
		for i in range(4) {
			match i {
				1     { continue }
				3     { break }
				var k { list.append(fs, &-> k) }
			}
		}
		for f in fs {
			print(f())
		}
	`, "0\n2")

	RunSubO(t, "a clause has new variables even if its guard fails", `
		var fs = []
		func keep(f) {
			list.append(fs, f)
			return false
		}
		for i in range(3) {
			match i {
				var k when keep(&-> k) { print("guarded") }
			}
		}
		for f in fs {
			print(f())
		}
	`, "0\n1\n2")
}

func TestMatchEvaluation(t *testing.T) {
	// Both functions print when they run.
	const funcs = `
		func val(v) {
			print("eval", v)
			return v
		}
		func guard(n, ok) {
			print("guard", n)
			return ok
		}
	`

	RunSubO(t, "the subject is evaluated once", funcs+`
		match val(3) {
			1 { print("one") }
			2 { print("two") }
			3 { print("three") }
		}
	`, "eval 3\nthree")

	RunSubO(t, "an expression is evaluated when its clause is tried", funcs+`
		match 2 {
			(val(1)) { print("first") }
			(val(2)) { print("second") }
			(val(3)) { print("third") }
		}
	`, "eval 1\neval 2\nsecond")

	RunSubO(t, "the patterns after the first match are not tried", funcs+`
		match 2 {
			(val(1)), (val(2)), (val(3)) { print("matched") }
		}
	`, "eval 1\neval 2\nmatched")

	RunSubO(t, "a guard runs only after a pattern matched", funcs+`
		match 1 {
			2 when guard(1, true)  { print("first") }
			1 when guard(2, false) { print("second") }
			1 when guard(3, true)  { print("third") }
			1 when guard(4, true)  { print("fourth") }
		}
	`, "guard 2\nguard 3\nthird")

	RunSubO(t, "a list of another length evaluates nothing", funcs+`
		match [1] {
			[(val(1)), _] { print("matched") }
			_             { print("no match") }
		}
	`, "no match")

	RunSubO(t, "a map of another size evaluates nothing", funcs+`
		match {a: 1} {
			{[val("a")]: (val(1)), b: _} { print("matched") }
			_                            { print("no match") }
		}
	`, "no match")

	RunSubO(t, "a list pattern stops at the first element that fails", funcs+`
		match [1, 2] {
			[(val(0)), (val(2))] { print("matched") }
			_                    { print("no match") }
		}
	`, "eval 0\nno match")

	RunSubO(t, "a map pattern stops at the first key that fails", funcs+`
		match {a: 1, b: 2} {
			{b: (val(0)), a: (val(1))} { print("matched") }
			_                          { print("no match") }
		}
	`, "eval 0\nno match")

	RunSubO(t, "the keys are tried in the order of the pattern", funcs+`
		match {a: 1, b: 2} {
			{b: (val(2)), [val("a")]: (val(1))} { print("matched") }
			_                                   { print("no match") }
		}
	`, "eval 2\neval a\neval 1\nmatched")

	RunSubO(t, "a later element sees a change to the list", `
		var subject = [1, 2]
		func change() {
			subject[1] = 3
			return 1
		}
		match subject {
			[(change()), 3] { print("new value") }
			_               { print("old value") }
		}
	`, "new value")

	RunSubO(t, "a later key sees a change to the map", `
		var subject = {a: 1, b: 2}
		func change() {
			subject.b = 3
			return 1
		}
		match subject {
			{a: (change()), b: 3} { print("new value") }
			_                     { print("old value") }
		}
	`, "new value")
}

func TestMatchGuards(t *testing.T) {
	RunSubO(t, "a false guard goes on to the next clause", `
		match 1 {
			1 when false { print("guarded") }
			1            { print("next") }
			_            { print("last") }
		}
	`, "next")

	RunSubO(t, "a guard sees the variables of its pattern", `
		for v in [[1], [5]] {
			match v {
				[var x] when x > 3 { print("big", x) }
				[var x]            { print("small", x) }
			}
		}
	`, "small 1\nbig 5")

	truthTests := []struct {
		cond string
		out  string
	}{
		{`true`, "true"},
		{`0`, "true"},
		{`nil`, "not true"},
		{`false`, "not true"},
	}
	for _, test := range truthTests {
		RunSubO(t, "the guard "+test.cond+" is "+test.out, `
			match 1 {
				1 when `+test.cond+` { print("true") }
				_ { print("not true") }
			}
		`, test.out)
	}

	RunSubO(t, "a guard runs once for several patterns", `
		func pattern(v) {
			print("pattern", v)
			return v
		}
		func guard() {
			print("guard")
			return false
		}
		match 1 {
			(pattern(0)), (pattern(1)), (pattern(2)) when guard() {
				print("guarded")
			}
			_ { print("next clause") }
		}
	`, "pattern 0\npattern 1\nguard\nnext clause")

	RunSubO(t, "a guarded clause that matches everything need not be last", `
		match 1 {
			_ when false     { print("wildcard") }
			var x when false { print("variable", x) }
			_                { print("last") }
		}
	`, "last")
}

func TestMatchNoClause(t *testing.T) {
	RunSubO(t, "execution goes on after the match", `
		for v in [3, [3], {a: 3}] {
			match v {
				1        { print("one") }
				[1]      { print("list") }
				{a: 1}   { print("map") }
			}
			print("after")
		}
	`, "after\nafter\nafter")

	RunSubO(t, "an empty match evaluates its subject", `
		func f() {
			print("f called")
			return 1
		}
		match f() { }
		print("after")
	`, "f called\nafter")
}

func TestMatchControlFlow(t *testing.T) {
	loops := []struct {
		name string
		head string
	}{
		{"while", "var i = 0\nwhile i < 5 {\ni = i + 1"},
		{"for", "for i in [1, 2, 3, 4, 5] {"},
	}
	for _, loop := range loops {
		RunSubO(t, "break and continue act on a "+loop.name, `
			`+loop.head+`
				match i {
					2 { continue }
					4 { break }
					_ { print("clause", i) }
				}
				print("after match", i)
			}
			print("end")
		`, "clause 1\nafter match 1\nclause 3\nafter match 3\nend")
	}

	// The loops have two iterations, so that a break and a continue differ.
	shortLoops := []struct {
		name string
		head string
	}{
		{"while", "var i = 0\nwhile i < 2 {\ni = i + 1"},
		{"for", "for i in [1, 2] {"},
	}
	leaves := []struct {
		stmt string
		out  string
	}{
		{"break", "leaving 1\nouter caught: boom"},
		{"continue", "leaving 1\nleaving 2\nouter caught: boom"},
	}
	for _, loop := range shortLoops {
		for _, leave := range leaves {
			name := leave.stmt + " in a " + loop.name

			RunSubO(t, name+" leaves a try around the match", `
				func f() {
					`+loop.head+`
						try {
							match i {
								var n {
									print("leaving", n)
									`+leave.stmt+`
								}
							}
							print("not reached")
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "boom"
				}
				try { f() } catch e { print("outer caught:", e.message) }
			`, leave.out)

			RunSubO(t, name+" leaves a try inside the match", `
				func f() {
					`+loop.head+`
						match i {
							var n {
								try {
									print("leaving", n)
									`+leave.stmt+`
								} catch e {
									print("caught by the try that was left:", e.message)
								}
								print("not reached")
							}
						}
					}
					throw "boom"
				}
				try { f() } catch e { print("outer caught:", e.message) }
			`, leave.out)
		}
	}

	RunSubO(t, "return leaves the function", `
		func f(x) {
			for i in [1, 2] {
				match x {
					1 { return "from the clause" }
				}
				print("after match", i)
			}
			return "from the end"
		}
		print(f(1))
		print(f(2))
	`, "from the clause\nafter match 1\nafter match 2\nfrom the end")

	RunSubO(t, "throw raises from a clause", `
		try {
			match 1 {
				1 { throw "boom" }
				_ { print("no match") }
			}
			print("not reached")
		} catch e {
			print("caught", e.message)
		}
	`, "caught boom")

	RunSubO(t, "defer waits for the end of the function", `
		func f() {
			match 1 {
				var x {
					defer print("deferred", x)
					print("in the clause")
				}
			}
			print("after the match")
			return 0
		}
		f()
		print("after the call")
	`, "in the clause\nafter the match\ndeferred 1\nafter the call")

	RunSubO(t, "yield suspends a generator inside a clause", `
		func gen() {
			for v in [[1], 2, [3]] {
				match v {
					[var x] {
						yield x
						print("resumed with", x)
					}
					var n { yield n * 10 }
				}
			}
		}
		for x in gen() {
			print("got", x)
		}
	`, "got 1\nresumed with 1\ngot 20\ngot 3\nresumed with 3")
}

func TestMatchNesting(t *testing.T) {
	RunSubO(t, "a match in the block of another", `
		for v in [[1, "a"], [2, "b"]] {
			match v {
				[var n, var s] {
					match s {
						"a" { print("inner a", n) }
						_   { print("inner other", n) }
					}
					print("outer", n, s)
				}
				_ { print("no match") }
			}
		}
	`, "inner a 1\nouter 1 a\ninner other 2\nouter 2 b")

	RunSubO(t, "a match in a lambda in a guard", `
		for v in [[1, 2], [3, 4]] {
			match v {
				[var a, var b] when (func() {
					match [b] {
						[2] { return true }
					}
					return false
				})() {
					print("guarded", a, b)
				}
				[var a, var b] { print("next", a, b) }
			}
		}
	`, "guarded 1 2\nnext 3 4")

	RunSubO(t, "sibling patterns can be nested", `
		func check(v) {
			match v {
				[[1, [var a]], [2, [var b]], {k: [var c]}] { print("list", a, b, c) }
				{x: {y: [var a]}, z: {w: [var b]}, var k} { print("map", a, b, k) }
				_ { print("no match") }
			}
		}
		check([[1, ["a"]], [2, ["b"]], {k: ["c"]}])
		check([[1, ["a"]], [3, ["b"]], {k: ["c"]}])
		check([[1, ["a"]], [2, ["b"]], {k: "c"}])
		check({x: {y: ["d"]}, z: {w: ["e"]}, k: "f"})
		check({x: {y: ["d"]}, z: {w: "e"}, k: "f"})
	`, "list a b c\nno match\nno match\nmap d e f\nno match")
}

func TestMatchSyntax(t *testing.T) {
	RunSubO(t, "the subject is a list literal", `
		match [1, 2] {
			[1, 2] { print("list") }
			_      { print("no match") }
		}
	`, "list")

	RunSubO(t, "the subject is a map literal", `
		match {k: 1} {
			{k: 1} { print("map") }
			_      { print("no match") }
		}
	`, "map")

	RunSubO(t, "patterns span lines with commas", `
		match [1, {a: 2, b: 3}] {
			[
				1,
				{
					a: var a,
					b: 3,
				},
			] { print("matched", a) }
			_ { print("no match") }
		}
	`, "matched 2")

	RunSubO(t, "patterns span lines without commas", `
		match [1, {a: 2, b: 3}] {
			[
				1
				{
					a: var a
					b: 3
				}
			] { print("matched", a) }
			_ { print("no match") }
		}
	`, "matched 2")

	RunSubO(t, "a list of patterns breaks after a comma", `
		match 3 {
			1,
			2,
			3 { print("listed") }
			_ { print("no match") }
		}
	`, "listed")

	RunSubO(t, "clauses on one line are separated by semicolons",
		`match 1 { 0 { print("zero") }; 1 { print("one") }; _ { print("other") } }`,
		"one")

	RunSubO(t, "the smallest integer is a pattern",
		`match 1 { -9223372036854775808 { }; _ { print("ok") } }`,
		"ok")
}

func TestMatchTypes(t *testing.T) {
	RunSubO(t, "a type in a variable or in parentheses", `
		var types = [Int, Str]
		var t = Float
		for v in [1, "a", 1.5, Float, nil] {
			match v {
				(types[0]) { print("first") }
				(types[1]) { print("second") }
				t          { print("t") }
				_          { print("none") }
			}
		}
	`, "first\nsecond\nt\nt\nnone")

	RunSubO(t, "the type of a value is matched exactly", `
		for v in [1, 1.0] {
			match type_of(v) {
				Int { print("Int") }
				_   { print("another") }
			}
		}
	`, "Int\nanother")

	RunSubO(t, "the first of an error type and its parent wins", `
		import "error"

		for v in [error.NotFound(), error.IO()] {
			match v {
				error.NotFound { print("NotFound") }
				error.IO       { print("IO") }
			}
			match v {
				error.IO       { print("IO") }
				error.NotFound { print("NotFound") }
			}
		}
	`, "NotFound\nIO\nIO\nIO")

	RunSubO(t, "the first of two capabilities wins", `
		func gen() { yield 1 }
		for v in [gen(), [1]] {
			match v {
				Iter     { print("Iter") }
				Iterable { print("Iterable") }
			}
			match v {
				Iterable { print("Iterable") }
				Iter     { print("Iter") }
			}
		}
	`, "Iter\nIterable\nIterable\nIterable")
}

func TestMatchTypedBindings(t *testing.T) {
	RunSubO(t, "at the top, before other clauses and as the last", `
		for v in [1, "a", 1.5] {
			match v {
				var n is Int { print("Int", n) }
				var s is Str { print("Str", s) }
			}
			match v {
				var n is Str { print("Str", n) }
				_            { print("another") }
			}
		}
	`, "Int 1\nanother\nStr a\nStr a\nanother")

	RunSubO(t, "in a list", `
		for v in [[1, "a"], [1, 2], ["a", "b"]] {
			match v {
				[var a is Int, var b is Str] { print(a, b) }
				_                            { print("no match") }
			}
		}
	`, "1 a\nno match\nno match")

	RunSubO(t, "in a map, in both forms", `
		for v in [{name: "a", age: 1}, {name: 2, age: 1}, {name: "a", age: "1"}] {
			match v {
				{var name is Str, age: var a is Int} { print(name, a) }
				_                                    { print("no match") }
			}
		}
	`, "a 1\nno match\nno match")

	RunSubO(t, "a map element with a type needs its key", `
		for v in [{name: nil}, {}] {
			match v {
				{var name is Nil} { print("bound", name) }
				_                 { print("no match") }
			}
		}
	`, "bound <nil>\nno match")

	RunSubO(t, "under two levels", `
		for v in [[{pos: [1, 2.5]}], [{pos: [1, 2]}]] {
			match v {
				[{pos: [var x is Int, var y is Float]}] { print(x, y) }
				_                                      { print("no match") }
			}
		}
	`, "1 2.5\nno match")

	RunSubO(t, "with a guard", `
		for v in [3, -3, "a"] {
			match v {
				var n is Int when n > 0 { print("positive", n) }
				var n is Int            { print("other", n) }
				_                       { print("no match") }
			}
		}
	`, "positive 3\nother -3\nno match")

	RunSubO(t, "a closure keeps the value of its iteration", `
		var fs = []
		for v in [1, "a", 2] {
			match v {
				var k is Int { list.append(fs, &-> k) }
			}
		}
		for f in fs {
			print(f())
		}
	`, "1\n2")

	RunSubO(t, "var _ declares nothing", `
		for v in [[1, 2], [1, "a"]] {
			match v {
				[var _ is Int, var _ is Int] { print("two ints") }
				_                            { print("no match") }
			}
		}
		for v in [1, "a", 1.5] {
			match v {
				var _ is Int, var _ is Str { print("Int or Str") }
				_                          { print("another") }
			}
		}
	`, "two ints\nno match\nInt or Str\nInt or Str\nanother")

	RunSubO(t, "var _ in a map has the key _", `
		for v in [{_: 1}, {a: 1}, {}] {
			match v {
				{var _ is Int} { print("matched") }
				_              { print("no match") }
			}
		}
	`, "matched\nno match\nno match")

	RunSubO(t, "a type in parentheses and a dotted name", `
		import "error"

		var types = {num: Int}
		for v in [1, error.NotFound(), "a"] {
			match v {
				var n is (types.num)   { print("num", n) }
				var e is error.IO      { print("io", type_of(e)) }
				var s is (false ?? Int : Str) { print("str", s) }
			}
		}
	`, "num 1\nio error.NotFound\nstr a")

	RunSubO(t, "a line breaks after is", `
		match 1 {
			var n is
			Int { print("Int", n) }
		}
	`, "Int 1")

	RunSubO(t, "a variable can be the type of a later one", `
		match [Int, 1] {
			[var t is Type, var v is t] { print(t, v) }
		}
	`, "Int 1")

	RunSubO(t, "the type does not see the variable", `
		var x = Int
		match 1 {
			var x is x { print("bound", x) }
			_          { print("no match") }
		}
		print(x)
	`, "bound 1\nInt")

	// The names that are not in the pattern keep their values, whatever part of a
	// pattern fails.
	RunSubO(t, "a nested pattern that fails halfway", `
		var values = [
			[1, {b: "x"}, []],
			["1", {b: "x"}, []],
			[1, {b: 2}, []],
			[1, {}, []],
			[1, 5, []],
			[1, {b: "x"}, 3],
			[1, {b: "x"}],
			7,
			{k: [1, {m: 2, n: "y"}], z: 3},
			{k: [1, {m: 2, n: 0}], z: 3},
			{k: [1, {m: "2", n: "y"}], z: 3},
			{k: ["1", {m: 2, n: "y"}], z: 3},
			{k: [1, {m: 2, n: "y"}], z: "3"},
		]
		var count = 0
		for v in values {
			var label = "value"
			match v {
				[var a is Int, {b: var c is Str, ...}, var d is List] {
					print(label, count, "list", a, c, d)
				}
				{k: [var _ is Int, {m: var m is Int, n: var _ is Str}], var z is Int} {
					print(label, count, "map", m, z)
				}
				_ { print(label, count, "no match") }
			}
			count = count + 1
		}
		print(count)
	`, `
value 0 list 1 x []
value 1 no match
value 2 no match
value 3 no match
value 4 no match
value 5 no match
value 6 no match
value 7 no match
value 8 map 2 3
value 9 no match
value 10 no match
value 11 no match
value 12 no match
13
	`)

	// The function prints when it runs.
	const funcs = `
		func typ(n) {
			print("type", n)
			return Int
		}
	`

	RunSubO(t, "the type is evaluated each time the pattern is tried", funcs+`
		for v in [[1, 2], ["a", 2], [1, "b"]] {
			match v {
				[var a is (typ(1)), var b is (typ(2))] { print("ints", a, b) }
				[_, var b is (typ(3))]                 { print("second", b) }
				_                                      { print("none") }
			}
		}
	`, `
type 1
type 2
ints 1 2
type 1
type 3
second 2
type 1
type 2
type 3
none
	`)

	RunSubO(t, "the type is not evaluated after a part that fails", funcs+`
		match [2, 5] {
			[1, var b is (typ(0))] { print("matched", b) }
			_                      { print("no match") }
		}
	`, "no match")
}

// The type of `var n is T` must be a type, whatever the value is. Anything else
// is a fault, which no clause catches.
func TestMatchTypeThatIsNotAType(t *testing.T) {
	values := []string{
		`nil`, `true`, `1`, `"Str"`, `[1]`, `{a: 1}`, `Str`, `range(1)`,
		`func() {}`, `error.IO()`,
	}
	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			out, err := run(`
				import "error"

				try {
					match `+value+` {
						var n is ("Str") { print("matched", n) }
						_              { print("no match") }
					}
				} catch e is error.Error {
					print("caught")
				} catch {
					print("caught")
				}
			`, nil)
			require.ErrorContains(t, err,
				`the right side of "is" must be a type, not Str`)
			require.True(t, vm.IsFault(err))
			require.Empty(t, out)
		})
	}

	tests := []struct {
		name string
		prog string
		typ  string
	}{
		{"var _", `match 1 { var _ is (1) { } }`, "Int"},
		{"nil in parentheses", `match nil { var n is (nil) { } }`, "Nil"},
		{"in a list", `match [1] { [var n is (true)] { } }`, "Bool"},
		{"in a map", `match {a: 1} { {var a is ([])} { } }`, "List"},
		{"under a key", `match {a: 1} { {a: var n is (1.5)} { } }`, "Float"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := run(test.prog, nil)
			require.ErrorContains(t, err,
				`the right side of "is" must be a type, not `+test.typ)
			require.True(t, vm.IsFault(err))
		})
	}
}

func TestMatchTypedBindingCompileErrors(t *testing.T) {
	errorTests := []struct {
		name string
		prog string
		err  string
	}{
		{
			"nil is not a name",
			`match 1 { var n is nil { } }`,
			"main.b3:1:20: unexpected NIL",
		},
		{
			"negated",
			`match 1 { var n is not Int { } }`,
			"main.b3:1:20: unexpected NOT",
		},
		{
			"the type does not see the variable",
			`match 1 { var x is x { } }`,
			`main.b3:1:20: Symbol "x" not found.`,
		},
		{
			"several patterns",
			`match 1 { var a is Int, var b is Str { } }`,
			"main.b3:1:15: a clause with several patterns cannot declare variables",
		},
		{
			"variable twice",
			`match 1 { [var a is Int, var a is Int] { } }`,
			`main.b3:1:30: there is already something named "a" in the current scope`,
		},
		{
			"rest with a type",
			`match 1 { [var a... is Int] { } }`,
			"main.b3:1:21: unexpected IS",
		},
		{
			"wildcard as a type",
			`match 1 { var n is _ { } }`,
			"main.b3:1:20: _ cannot be used as a value",
		},
	}
	for _, test := range errorTests {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.ErrorContains(t, err, test.err)
		})
	}
}

// A type is never equal to a string, so the compiler reports the comparisons of
// the result of `type_of` with one, which would be quietly false.
func TestTypeComparedWithString(t *testing.T) {
	const prefix = "type_of returns a type, not a string"

	names := []struct {
		typ     string
		strings []string
	}{
		{"Nil", []string{"Nil", "nil"}},
		{"Bool", []string{"Bool"}},
		{"Int", []string{"Int"}},
		{"Float", []string{"Float", "float"}},
		{"Str", []string{"Str", "str"}},
		{"List", []string{"List", "list"}},
		{"Map", []string{"Map", "map"}},
		{"Regex", []string{"Regex"}},
		{"Func", []string{"Func"}},
		{"Type", []string{"Type", "error_type"}},
		{"Iter", []string{"Iter", "iterator", "Iterator"}},
		{"Reader", []string{"Reader", "reader"}},
		{"Writer", []string{"Writer"}},
	}
	for _, name := range names {
		for _, str := range name.strings {
			t.Run(str, func(t *testing.T) {
				_, err := compile(fmt.Sprintf("var x = 1\nprint(type_of(x) == %q)", str))
				require.EqualError(t, err, fmt.Sprintf(
					`main.b3:2:21: %s: compare with %s, or write "x is %s"`,
					prefix, name.typ, name.typ))
			})
		}
	}

	for _, str := range []string{"Iterable", "Callable", "buf.Buffer", "LIST", ""} {
		t.Run("other string "+str, func(t *testing.T) {
			_, err := compile(fmt.Sprintf("print(type_of(1) == %q)", str))
			require.EqualError(t, err, "main.b3:1:21: "+prefix)
		})
	}

	const list = `: compare with List, or write "x is List"`
	forms := []struct {
		name string
		prog string
		pos  string
	}{
		{"equal", `print(type_of(1) == "list")`, "1:21"},
		{"not equal", `print(type_of(1) != "list")`, "1:21"},
		{"string first", `print("list" == type_of(1))`, "1:7"},
		{"string first, not equal", `print("list" != type_of(1))`, "1:7"},
		{"parentheses", `print((type_of(1)) == "list")`, "1:23"},
		{"raw string", "print(type_of(1) == `list`)", "1:21"},
		{"in a condition", `if type_of(1) == "list" { }`, "1:18"},
		{"in a lambda", `var f = &x -> type_of(x) == "list"`, "1:29"},
		{"in a function of a package", "func main() {\n\tprint(type_of(1) == \"list\")\n}", "2:22"},
		{"in a guard", `match 1 { var x when type_of(x) == "list" { } }`, "1:36"},
		{"after the scope of a variable named type_of", "if true {\n\tvar type_of = 1\n}\nprint(type_of(1) == \"list\")", "4:21"},
		{"pattern", `match type_of(1) { "list" { } }`, "1:20"},
		{"second pattern", `match type_of(1) { Int, "list" { } }`, "1:25"},
		{"pattern of a later clause", `match type_of(1) { Int { }; "list" { } }`, "1:29"},
		{"pattern in parentheses", `match type_of(1) { ("list") { } }`, "1:21"},
		{"subject in parentheses", `match (type_of(1)) { "list" { } }`, "1:22"},
		{"pattern with a guard", `match type_of(1) { "list" when true { } }`, "1:20"},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			_, err := compile(form.prog)
			require.EqualError(t, err, "main.b3:"+form.pos+": "+prefix+list)
		})
	}

	t.Run("one error for each pattern", func(t *testing.T) {
		output := captureStderr(t, func() {
			_, err := compile("match type_of(1) {\n" +
				"\t\"Int\", \"float\" { }\n" +
				"\t\"whatever\" { }\n" +
				"}")
			require.Error(t, err)
		})
		require.Equal(t,
			"main.b3:2:2: "+prefix+`: compare with Int, or write "x is Int"`+"\n"+
				"main.b3:2:9: "+prefix+`: compare with Float, or write "x is Float"`+"\n"+
				"main.b3:3:2: "+prefix+"\n",
			output)
	})
}

// Only a comparison of the result of a call of the builtin `type_of` is reported.
func TestTypeComparedWithStringIsNotReported(t *testing.T) {
	RunSubO(t, "a function of the program", `
		func type_of(v) {
			return "list"
		}
		print(type_of(1) == "list", "list" != type_of(1))
		match type_of(1) {
			"list" { print("matched") }
		}
	`, "true false\nmatched")

	RunSubO(t, "a variable of the program", `
		var type_of = &v -> "list"
		print(type_of(1) == "list")
		var f = func() {
			return type_of(1) == "list"
		}
		print(f())
	`, "true\ntrue")

	RunSubO(t, "a parameter", `
		func f(type_of) {
			match type_of(1) {
				"list" { print("matched") }
			}
			return type_of(1) == "list"
		}
		print(f(&v -> "list"))
	`, "matched\ntrue")

	RunSubO(t, "a variable of a block", `
		if true {
			var type_of = &v -> "list"
			print(type_of(1) == "list")
		}
	`, "true")

	RunSubO(t, "a pipe", `
		print(1 | type_of() == "Int", (1 | type_of) == "Int")
		match 1 | type_of() {
			"Int" { print("matched") }
			_     { print("no match") }
		}
	`, "false false\nno match")

	RunSubO(t, "a result kept in a variable", `
		var t = type_of(1)
		print(t == "Int")
		match t {
			"Int" { print("matched") }
			_     { print("no match") }
		}
	`, "false\nno match")

	RunSubO(t, "a string inside a pattern", `
		match type_of(1) {
			["Int"], {a: "Int"} { print("matched") }
			_                   { print("no match") }
		}
	`, "no match")

	RunSubO(t, "no string", `
		match type_of(1) {
			Int { print("matched") }
		}
		print(type_of(1) == Int, Str(type_of(1)) == "Int")
	`, "matched\ntrue true")

	RunSubO(t, "a string compared with another value", `
		match 1 {
			"Int" { print("matched") }
			_     { print("no match") }
		}
	`, "no match")
}

// A zero Int is equal to a zero duration, so a value pattern takes one for the
// other.
func TestMatchZeroDuration(t *testing.T) {
	RunO(t, `
		import "time"

		func describe(d) {
			match d {
				0 { return "zero" }
				_ { return "other" }
			}
		}

		print(describe(0 * time.SECOND), describe(time.SECOND))
	`, `zero other`)
}
