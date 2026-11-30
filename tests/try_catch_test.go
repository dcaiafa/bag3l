package tests

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestTryCatch(t *testing.T) {
	RunSubO(t, "same_frame", `
	print(1)
	try {
		print(2)
		int.into("x")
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
		int.into("x")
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
		print(e.error, x)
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
