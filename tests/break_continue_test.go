package tests

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBreakContinueOutsideLoop checks that a break or a continue with no loop to
// leave is an error that names the statement that is misplaced.
func TestBreakContinueOutsideLoop(t *testing.T) {
	for _, test := range []struct {
		name string
		prog string
		want string
	}{
		{
			"break",
			"break",
			"main.b3:1:1: 'break' can only be used from inside a 'while' or 'for' loop",
		},
		{
			"continue",
			"continue",
			"main.b3:1:1: 'continue' can only be used from inside a 'while' or 'for' loop",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := compile(test.prog)
			require.EqualError(t, err, test.want)
		})
	}
}

// A break or a continue that leaves a try block leaves the try statement: its
// clauses catch nothing that is raised afterwards, in the same frame.
func TestBreakContinueLeaveTheTry(t *testing.T) {
	for _, leave := range []string{"break", "continue"} {
		t.Run(leave, func(t *testing.T) {
			RunSubO(t, "while", `
				func f() {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							`+leave+`
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "boom"
				}
				try { f() } catch e { print("outer caught:", e.message) }
			`, "outer caught: boom")

			RunSubO(t, "for", `
				func f() {
					for x in [1] {
						try {
							`+leave+`
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "boom"
				}
				try { f() } catch e { print("outer caught:", e.message) }
			`, "outer caught: boom")

			RunSubO(t, "nested", `
				func f() {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							try {
								try {
									`+leave+`
								} catch e {
									print("caught by the inner try:", e.message)
								}
							} catch e {
								print("caught by the middle try:", e.message)
							}
						} catch e {
							print("caught by the outer try:", e.message)
						}
					}
					throw "boom"
				}
				try { f() } catch e { print("outer caught:", e.message) }
			`, "outer caught: boom")

			RunSubO(t, "several_clauses", `
				var A = error.new("A")
				var B = error.new("B")
				func f(err) {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							`+leave+`
						} catch e of A {
							print("caught by the A clause")
						} catch e of B {
							print("caught by the B clause")
						} catch e {
							print("caught by the catch-all clause")
						}
					}
					throw err
				}
				for err in [A("a"), B("b"), "c"] {
					try { f(err) } catch e { print("outer caught:", e.message) }
				}
			`, "outer caught: A: a\nouter caught: B: b\nouter caught: c")

			// The try around the loop is not left.
			RunSubO(t, "enclosing_try", `
				try {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							`+leave+`
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "boom"
				} catch e {
					print("enclosing caught:", e.message)
				}
			`, "enclosing caught: boom")

			// The entries of a try are already gone when one of its clauses runs.
			RunSubO(t, "in_clause_with_try_around_loop", `
				try {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							throw "first"
						} catch e {
							`+leave+`
						}
					}
					throw "second"
				} catch e {
					print("enclosing caught:", e.message)
				}
			`, "enclosing caught: second")

			RunSubO(t, "in_clause_with_try_in_loop", `
				func f() {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							try {
								throw "first"
							} catch e {
								`+leave+`
							}
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "second"
				}
				try {
					f()
					print("not reached")
				} catch e {
					print("outer caught:", e.message)
				}
			`, "outer caught: second")

			// Only the try statements inside the loop are left, from a clause as
			// well.
			RunSubO(t, "in_clause_with_try_around_and_in_loop", `
				var A = error.new("A")
				try {
					var i = 0
					while i < 1 {
						i = i + 1
						try {
							try {
								throw "first"
							} catch e of A {
							} catch e {
								try {
									`+leave+`
								} catch e {
									print("caught by the try in the clause:", e.message)
								}
							}
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "second"
				} catch e {
					print("enclosing caught:", e.message)
				}
			`, "enclosing caught: second")

			RunSubO(t, "generator", `
				func gen() {
					var i = 0
					while i < 2 {
						i = i + 1
						try {
							yield i
							`+leave+`
						} catch e {
							print("caught by the try that was left:", e.message)
						}
					}
					throw "boom"
				}
				try {
					for x in gen() {
						print("got", x)
					}
				} catch e {
					print("outer caught:", e.message)
				}
			`, map[string]string{
				"break":    "got 1\nouter caught: boom",
				"continue": "got 1\ngot 2\nouter caught: boom",
			}[leave])
		})
	}
}

// A continue that leaves a try block of a for loop leaves it too: an error that a
// later iteration raises outside the block is not caught by it.
func TestContinueLeavesTheTryForTheNextIteration(t *testing.T) {
	RunO(t, `
		func f() {
			for x in [1, 2] {
				if x == 2 {
					throw "boom"
				}
				try {
					continue
				} catch e {
					print("caught by the try that was left:", e.message)
				}
			}
		}
		try { f() } catch e { print("outer caught:", e.message) }
	`, "outer caught: boom")
}
