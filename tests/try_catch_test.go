package tests

import (
	"math"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

func TestTryCatch(t *testing.T) {
	RunSubO(t, "same_frame", `
	print(1)
	try {
		print(2)
		Int("x")
		print(3)
	} catch {
		print(4)
	}
  print(5)
	`, `
1
2
4
5
`)

	RunSubO(t, "diff_frame", `
	func g() {
		print("g1")
		Int("x")
		print("g2")
	}
	func f() {
		print("f1")
		try {
			print("f2")
			print("from g:" + g())
			print("f3")
		} catch {
			print("f4")
		}
		print("f5")
	}
	f()
	`, `
f1
f2
g1
f4
f5
`)

	RunSubO(t, "cascading", `
	func g() {
		print("g1")
		throw "boom"
		print("g2")
	}
	func f() {
		var x = 0
		print("f1")
		try {
			print("f2")
			x = "f4"
			print("from g:" + harness.call(g))
			print("f3")
		} catch e {
			print(x)
			throw e
		}
		print("f5")
	}
	func x() {
		var i = 0
		try {
			i = 1
			f()
			i = 2
		} catch e {
			print(e)
		}
	}
	x()
	`, `
f1
f2
g1
f4
boom
 main.b3:4  g
 <builtin>  tests.harnessCall
 main.b3:13  f
 main.b3:25  x
 main.b3:31  main
 <builtin>  $main
`)

	RunSubO(t, "catch_error", `
	var x
	try {
		x = "hi"
		throw "nope"
		x = "bye"
	} catch e {
		print(e.message, x)
	}`, `
nope hi
`)

	// The argument errors of a generated stub are not recoverable.
	RunSubErr(t, "stub_invalid_arg_not_caught", `
	try {
		str.to_upper(1)
	} catch {
		print("caught")
	}
	`, stub.ErrInvalidArg)

	RunSubErr(t, "stub_insufficient_args_not_caught", `
	try {
		str.to_upper()
	} catch {
		print("caught")
	}
	`, stub.ErrInsufficientArgs)
}

// throw takes an error or a string. Any other value, nil included, is a fault, and
// no try catches a fault.
func TestThrowOfAnotherValueIsAFault(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		typ   string
	}{
		{"list", `[1, 2]`, "List"},
		{"number", `5`, "Int"},
		{"nil", `nil`, "Nil"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := run(`
				try {
					throw `+tc.value+`
				} catch {
					print("caught")
				}
			`, nil)
			require.ErrorContains(t, err,
				`cannot throw "`+tc.typ+`": throw takes an error or a string`)
			require.Empty(t, out)
		})
	}
}

// A stack trace names the frame of the call of a type with the text of the type.
func TestStackNamesTheCallOfAType(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"named", `error.IO(1)`, "<builtin>  error.IO"},
		{"unnamed", `error.new("parser")(1)`, `<builtin>  error.new("parser")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run("import \"error\"\n"+tc.src, nil)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

// An error has the fields message, type and data. The field error that it had is
// gone, and reading it is a fault like the one for any other field.
func TestErrorFieldIsAFault(t *testing.T) {
	out, err := run(`
		try {
			throw "s"
		} catch e {
			print(e.error)
		}
	`, nil)
	require.ErrorContains(t, err, `error.Error does not have field "error"`)
	require.Empty(t, out)
}

// A list that contains itself can be the data of an error, or be named by the
// message of one. Its string is <cycle> where it comes back to itself: it used to
// overflow the Go stack.
func TestErrorWithAListThatContainsItself(t *testing.T) {
	// throw takes an error or a string, so the list goes as the data of an error.
	RunSubO(t, "data", `
		var xs = [1]
		xs[0] = xs
		try {
			throw error.Error("boom", xs)
		} catch e {
			print(e.message, e.data)
		}
	`, `boom [<cycle>]`)

	// Throwing the list itself is a fault, whose message names the type of the list
	// and not the list.
	t.Run("throw", func(t *testing.T) {
		_, err := run(`
			var xs = [1]
			xs[0] = xs
			throw xs
		`, nil)
		require.ErrorContains(t, err, `cannot throw "List": throw takes an error or a string`)
	})

	// The fault for a field that an error does not have names the field.
	t.Run("field", func(t *testing.T) {
		_, err := run(`
			var xs = [1]
			xs[0] = xs
			try {
				throw "s"
			} catch e {
				print(e[xs])
			}
		`, nil)
		require.ErrorContains(t, err, "error.Error does not have field [<cycle>]")
	})
}

// typedCatchTypes declares the error types that the programs below use: IntParser
// descends from Parser, and Other is unrelated to both.
const typedCatchTypes = `
var Parser = error.new("parser")
var IntParser = error.new("int parser", Parser)
var Other = error.new("other")
`

func TestTypedCatch(t *testing.T) {
	RunSubO(t, "catches_its_type", typedCatchTypes+`
		try {
			throw IntParser("x")
		} catch e is IntParser {
			print("caught", e.message)
		}
	`, `caught int parser: x`)

	RunSubO(t, "catches_a_descendant", typedCatchTypes+`
		try {
			throw IntParser("x")
		} catch e is Parser {
			print("caught", e.message, type_of(e) == IntParser)
		}
	`, `caught int parser: x true`)

	RunSubO(t, "does_not_catch_an_ancestor", typedCatchTypes+`
		try {
			try {
				throw Parser("x")
			} catch e is IntParser {
				print("wrong")
			}
		} catch e {
			print("outer", e.message)
		}
	`, `outer parser: x`)

	RunSubO(t, "does_not_catch_an_unrelated_type", typedCatchTypes+`
		try {
			try {
				throw Other("x")
			} catch e is Parser {
				print("wrong")
			}
		} catch e {
			print("outer", e.message)
		}
	`, `outer other: x`)

	// The first clause that matches catches the error, whichever is the closer type.
	RunSubO(t, "clause_order_decides", typedCatchTypes+`
		try {
			throw IntParser("x")
		} catch e is Parser {
			print("Parser first")
		} catch e is IntParser {
			print("wrong")
		}
		try {
			throw IntParser("x")
		} catch e is IntParser {
			print("IntParser first")
		} catch e is Parser {
			print("wrong")
		}
	`, `
Parser first
IntParser first
`)

	RunSubO(t, "later_clauses_and_catch_all", typedCatchTypes+`
		func attempt(err) {
			try {
				throw err
			} catch e is Other {
				print("Other")
			} catch e is Parser {
				print("Parser")
			} catch e {
				print("any", e.message)
			}
		}
		attempt(Other())
		attempt(IntParser())
		attempt(error.Error("plain"))
		attempt("thrown string")
	`, `
Other
Parser
any plain
any thrown string
`)

	// An error that no clause catches is not caught by the try: it goes to the next
	// one out, which is in the same function here.
	RunSubO(t, "unmatched_reaches_an_outer_try_of_the_function", typedCatchTypes+`
		try {
			try {
				throw IntParser("x")
			} catch e is Other {
				print("wrong")
			}
			print("not reached")
		} catch e is Parser {
			print("caught", e.message)
		}
	`, `caught int parser: x`)

	// And here it is in a caller, so that the frames in between are unwound and
	// their defers run, innermost first.
	RunSubO(t, "unmatched_reaches_a_caller_and_runs_defers", typedCatchTypes+`
		func inner() {
			defer print("inner defer")
			try {
				throw IntParser("x")
			} catch e is Other {
				print("wrong")
			}
			print("not reached")
		}
		func middle() {
			defer print("middle defer")
			try {
				inner()
			} catch e is Other {
				print("wrong")
			}
			print("not reached")
		}
		try {
			middle()
		} catch e is Parser {
			print("caught", e.message)
		}
	`, `
inner defer
middle defer
caught int parser: x
`)

	// A try that has ended no longer catches anything. The error is the one that
	// the last clause of the ended try would catch.
	RunSubO(t, "ended_try_catches_nothing", typedCatchTypes+`
		try {
			try {
				print("inner body")
			} catch e is Other {
				print("wrong")
			} catch e is Parser {
				print("wrong")
			}
			throw IntParser("x")
		} catch e {
			print("outer", e.message)
		}
	`, `
inner body
outer int parser: x
`)

	// A string is thrown as an error of the root type, which a clause of a type
	// below it does not catch.
	RunSubO(t, "typed_only_lets_a_string_through", typedCatchTypes+`
		try {
			try {
				throw "plain"
			} catch e is Parser {
				print("wrong")
			}
		} catch e {
			print("outer", e.message, type_of(e) == error.Error)
		}
	`, `outer plain true`)

	RunSubO(t, "root_type_catches_a_string", `
		try {
			throw "plain"
		} catch e is error.Error {
			print("caught", e.message)
		}
	`, `caught plain`)

	// A fault is not an error of any type: not even the root's.
	RunSubErr(t, "fault_is_not_caught_by_the_root_type", `
		try {
			var zero = 0
			print(1 / zero)
		} catch e is error.Error {
			print("wrong")
		}
	`, vm.ErrDivideByZero)

	RunSubO(t, "blank_variable", typedCatchTypes+`
		try {
			throw IntParser("x")
		} catch _ is Parser {
			print("typed")
		}
		try {
			throw "x"
		} catch _ {
			print("catch-all")
		}
	`, `
typed
catch-all
`)
}

// The types of the clauses are evaluated when the try is entered, before the try
// block and before any of its entries is active.
func TestTypedCatchTypeExpressions(t *testing.T) {
	// The fault is raised on entry, though nothing is thrown, and no try catches it.
	for _, tc := range []struct {
		name string
		typ  string
		want string
	}{
		{"int", `5`, `catch: a value of type Int is not an error type`},
		{"string", `"Parser"`, `catch: a value of type Str is not an error type`},
		{"nil", `nothing`, `catch: a value of type Nil is not an error type`},
	} {
		t.Run("not_a_type_"+tc.name, func(t *testing.T) {
			out, err := run(typedCatchTypes+`
				var nothing
				try {
					try {
						print("body")
					} catch e is `+tc.typ+` {
						print("caught")
					}
				} catch e {
					print("outer")
				}
			`, nil)
			require.ErrorContains(t, err, tc.want)
			require.Empty(t, out)
		})
	}

	// A type that is not an error type is named. The program gets one from its
	// host.
	t.Run("not_an_error_type", func(t *testing.T) {
		out, err := run(`
			!param t
			try {
				print("body")
			} catch e is t {
				print("caught")
			}
		`, map[string]vm.Value{"t": vm.IntType})
		require.ErrorContains(t, err, "catch: Int is not an error type")
		require.Empty(t, out)
	})

	// The expressions are evaluated before the entries, so an error that they raise
	// is not caught by their own try, whatever its clauses.
	RunSubO(t, "error_in_a_type_expression_is_not_caught_by_its_try", typedCatchTypes+`
		func bad() {
			throw "from the type expression"
		}
		try {
			try {
				print("body")
			} catch e is bad() {
				print("wrong")
			} catch e {
				print("wrong")
			}
		} catch e {
			print("outer", e.message)
		}
	`, `outer from the type expression`)

	// A type expression is in the scope that encloses the statement: here `e` is the
	// variable of the program and not the catch variable of its own clause.
	RunSubO(t, "type_expression_is_not_in_the_scope_of_its_clause", typedCatchTypes+`
		var e = Parser
		try {
			throw IntParser("x")
		} catch e is e {
			print("caught", e.message)
		}
	`, `caught int parser: x`)

	// It is a child of the statement in every pass: a function literal in it gets its
	// loop rewritten, and captures the variable of the function around the try.
	RunSubO(t, "type_expression_with_a_closure_and_a_loop", typedCatchTypes+`
		func f(kind) {
			try {
				throw IntParser("x")
			} catch e is (func() {
				for t in [kind] {
					return t
				}
			})() {
				print("caught", e.message)
			}
		}
		f(Parser)
	`, `caught int parser: x`)
}

func TestTypedCatchCompileErrors(t *testing.T) {
	t.Run("second_word_is_not_is", func(t *testing.T) {
		_, err := compile(`
			try {
				print(1)
			} catch e from error.Error {
				print(2)
			}
		`)
		require.ErrorContains(t, err, `main.b3:4:14: expected "is" after the catch variable, found "from"`)
	})

	// The error is the one about `of`, whatever the rest of the clause is.
	for _, tc := range []struct{ name, clause, pos string }{
		{"of", `catch e of error.Error`, "3:11"},
		{"of_not", `catch e of not error.Error`, "3:11"},
		{"of_of_of", `catch of of of`, "3:12"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			output := captureStderr(t, func() {
				_, err = compile("try {\n\tprint(1)\n} " + tc.clause + " {\n}")
			})
			want := "main.b3:" + tc.pos + `: write "is" instead of "of"`
			require.EqualError(t, err, want)
			require.Equal(t, want+"\n", output)
		})
	}

	t.Run("is_not", func(t *testing.T) {
		_, err := compile(`
			try {
				print(1)
			} catch e is not error.Error {
				print(2)
			}
		`)
		require.ErrorContains(t, err, `main.b3:4:17: "is not" is not valid in a catch clause`)
	})

	t.Run("catch_all_is_not_last", func(t *testing.T) {
		_, err := compile(`
			try {
				print(1)
			} catch e {
				print(2)
			} catch e is error.Error {
				print(3)
			}
		`)
		require.ErrorContains(t, err, `main.b3:4:6: a catch-all clause must be the last clause of its try`)
	})

	// The instruction of a clause counts the entries before it in 16 bits.
	t.Run("too_many_clauses", func(t *testing.T) {
		clauses := func(n int) string {
			return "var T = error.new(\"t\")\ntry {\n}" + strings.Repeat(" catch e is T {\n}", n) + "\n"
		}
		_, err := compile(clauses(math.MaxUint16))
		require.NoError(t, err)
		_, err = compile(clauses(math.MaxUint16 + 1))
		require.ErrorContains(t, err, "too many catch clauses")
	})
}

// A break or a continue removes the entries of every clause of the try that it
// leaves. The try that is entered after it, in the next iteration or after the
// loop, catches by its own clauses.
func TestTypedCatchInLoops(t *testing.T) {
	RunSubO(t, "continue", typedCatchTypes+`
		try {
			for i in range(1, 6) {
				try {
					if i == 1 {
						continue
					}
					if i == 3 {
						throw IntParser("three")
					}
					if i == 4 {
						throw Other("four")
					}
					if i == 5 {
						throw Parser("five")
					}
					print("body", i)
				} catch e is IntParser {
					print("IntParser", i, e.message)
				} catch e is Other {
					print("Other", i, e.message)
				}
			}
			print("not reached")
		} catch e {
			print("outer", e.message)
		}
	`, `
body 2
IntParser 3 int parser: three
Other 4 other: four
outer parser: five
`)

	// The try is left by a break, and another try comes after the loop.
	RunSubO(t, "break", typedCatchTypes+`
		func f() {
			for i in range(1, 5) {
				try {
					if i == 3 {
						break
					}
					print("body", i)
				} catch e is Other {
					print("wrong")
				} catch e is Parser {
					print("wrong")
				}
			}
			try {
				throw IntParser("after")
			} catch e is Other {
				print("wrong")
			} catch e is Parser {
				print("caught", e.message)
			}
			print("end")
		}
		f()
	`, `
body 1
body 2
caught int parser: after
end
`)
}

// The entries of a generator travel with it, and the base of its try statement
// stays valid across a yield from inside the try block.
func TestTypedCatchInGenerators(t *testing.T) {
	RunSubO(t, "caught_after_yields", typedCatchTypes+`
		func gen() {
			try {
				yield 1
				yield 2
				throw IntParser("x")
			} catch e is Other {
				yield "wrong"
			} catch e is Parser {
				yield "caught " + e.message
			}
			yield "after"
		}
		for v in gen() {
			print(v)
		}
	`, `
1
2
caught int parser: x
after
`)

	// The try block ends after the generator was resumed. It catches nothing after
	// that: the error goes out of the generator, to the try of the consumer.
	RunSubO(t, "ended_after_yields", typedCatchTypes+`
		func gen() {
			try {
				yield 1
				yield 2
			} catch e is Other {
				yield "wrong"
			} catch e is Parser {
				yield "wrong"
			}
			throw IntParser("after")
		}
		try {
			for v in gen() {
				print(v)
			}
		} catch e is Parser {
			print("caught", e.message)
		}
	`, `
1
2
caught int parser: after
`)
}

// `of` is recognized by its position in a catch clause, to say that `is` goes
// there. It is not a reserved word.
func TestOfIsNotReserved(t *testing.T) {
	RunSubO(t, "variable_parameter_and_field", `
		var of = 1
		func f(of) {
			return of + 1
		}
		var obj = {of: 5}
		print(of, f(of), obj.of)
	`, `1 2 5`)

	RunSubO(t, "catch_variable", `
		try {
			throw "x"
		} catch of {
			print(of.message)
		}
	`, `x`)

	// The variable and the type are both called `of`.
	RunSubO(t, "typed_clause", typedCatchTypes+`
		var of = Parser
		try {
			throw IntParser("x")
		} catch of is of {
			print(of.message)
		}
	`, `int parser: x`)
}

// A return from inside a try block ends the frame, and the try block with it: an
// error that a defer raises as the function returns goes to the caller.
func TestReturnFromTryDoesNotCatchTheDefers(t *testing.T) {
	RunO(t, `
		func f() {
			defer func() {
				throw "from defer"
			}()
			try {
				return 1
			} catch e {
				print("caught by the try that was left:", e.message)
			}
		}
		try { f() } catch e { print("caller caught:", e.message) }
	`, "caller caught: from defer")
}
