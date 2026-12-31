---
id: errors
title: Errors, try and catch
section: language
order: 30
summary: How a program raises errors, catches them by type, and what faults are.
keywords: [try, catch, throw, exception]
related: [overview, Type, match, error, error.new]
---

A program can fail in two ways. It can raise an **error**, which the program
catches with `try` and `catch` and recovers from. Or it can run into a
**fault**, which ends the program. This page covers both, starting with the
errors that a program creates itself.

## Error types

An **error type** is a [Type] that stands for a kind of error. [error.new]
creates one from a description, which is a string, and optionally a parent
type.

```b3
import "error"

var ParseError = error.new("failed to parse")
var IntParseError = error.new("failed to parse integer", ParseError)

print(IntParseError.description)
print(IntParseError.parent == ParseError)
print(ParseError.parent == error.Error)
print(error.new("failed to parse") == ParseError)
```
```output
failed to parse integer
true
true
false
```

The types form a tree. A type that is created without a parent descends from
`error.Error`, the root of every type. Two types are the same type only if they
are the same value: the description does not identify a type, so a second call
to `error.new("failed to parse")` creates a different type.

## Creating and throwing errors

Calling a type creates an **error**. The call takes an optional detail, a
string, and optional data, which can be any value: `T()`, `T(detail)` or
`T(detail, data)`. An error has a type, which `type_of(e)` gives, and two fields:

| Field | Value |
| --- | --- |
| `e.message` | the description of the type and the detail, joined by a colon; either is left out when it is empty |
| `e.data` | the data that the error was created with, or nil |

```b3
import "error"

var ParseError = error.new("failed to parse")
var e = ParseError("line 3", {line: 3})

print(e.message)
print(type_of(e) == ParseError)
print(e.data.line)
print(ParseError().message)
print(error.Error("just a detail").message)
```
```output
failed to parse: line 3
true
3
failed to parse
just a detail
```

`throw` raises an error. The statements after it do not run, and the error
goes to the caller of the function, and to the caller of that, until a `try`
catches it. `throw` also takes a string: `throw "nope"` is the same as
`throw error.Error("nope")`. A value that is neither an error nor a string is
a fault.

## Catching errors

A `try` statement runs a block. When the block raises an error, the `catch`
clauses that follow it are tried in order, and the first one that fits runs,
with the error in its variable. `catch e is T` catches an error whose type is
`T` or descends from `T`. `catch e`, or just `catch`, catches every error, and
so does `catch e is error.Error`, since every type descends from it. A clause
only names what it catches: there is no `catch e is not T`. `T` is evaluated
when the `try` is entered, and a `T` that is not an error type is a fault. A
`catch` starts on the same line as the `}` that ends the block before it.

```b3
import "error"

var ParseError = error.new("failed to parse")
var IntParseError = error.new("failed to parse integer", ParseError)
var OtherError = error.new("other")

func describe(thrown) {
  try {
    throw thrown
  } catch e is IntParseError {
    return "an integer parse error"
  } catch e is ParseError {
    return "a parse error"
  } catch e {
    return "something else"
  }
}

print(describe(IntParseError()))
print(describe(ParseError()))
print(describe(OtherError()))
print(describe("just a string"))
```
```output
an integer parse error
a parse error
something else
something else
```

An error that no clause catches goes on, unchanged, to the enclosing `try`, in
the same function or in a caller.

## Testing the type of an error

The operator `is` tests what a typed clause tests: when `T` is an error type,
`v is T` is true when `v` is an error whose type is `T` or descends from it, and
false for any other value, without failing. `v is not T` is its negation.
`type_of(e) == T` is true only when `T` is the type of `e` itself. [Type] has the
rest of `is`, and a `match` can select errors by their types too: see
[topic:match#types].

```b3
import "error"

var Low = error.new("low level failure")
var High = error.new("high level failure")

func work() {
  try {
    throw Low("disk on fire")
  } catch e is High {
    print("never printed")
  }
}

try {
  work()
} catch e {
  print("caught:", e.message)
  print(e is Low, e is High, type_of(e) == error.Error)
}
print("not an error" is not error.Error)
```
```output
caught: low level failure: disk on fire
true false false
true
```

## Library errors

The library raises errors too, for the failures that a program cannot rule out
beforehand: a file that is missing, input that is malformed, a command that
fails, a deadline that passes. They are errors of the types of the `error`
package, and a program catches them as it catches its own:

| Type | Raised when |
| --- | --- |
| [error.IO] | the file system, the operating system or a stream fails |
| [error.NotFound] | a file or directory does not exist |
| [error.Parse] | a builtin cannot parse its input |
| [error.Exec] | a command cannot start, exits with a non-zero status, or is killed |
| [error.Timeout] | a deadline passes |

```b3
import "error"

try {
  print(Int("12"))
  print(Int("twelve"))
} catch e is error.Parse {
  print("not a number")
}
```
```output
12
not a number
```

[error.NotFound] is a child of [error.IO]. A clause for `error.IO` catches
both, so a clause for `error.NotFound` has to come first to tell them apart.
[file.read_all] raises both: `error.NotFound` for a file that does not exist,
and `error.IO` for one that cannot be read. The library types are ordinary
types, so a program can throw them, and derive its own types from them:

```b3
import "error"

var ConfigMissing = error.new("config missing", error.NotFound)

try {
  throw error.IO("disk full")
} catch e is error.IO {
  print(e.message)
}

try {
  throw ConfigMissing("app.conf")
} catch e is error.IO {
  print(e.message)
}
```
```output
I/O error: disk full
config missing: app.conf
```

The message of an error that the library raises is the text of the failure that
the system or the library reported, and it can differ from one system to
another: catch by type, and do not match on the message. The `e.data` of an
`error.Exec` for a command that exited is its exit status.

## Faults

Some failures are not errors but **faults**: mistakes of the program itself.
Dividing by zero, reading a field of nil, giving a builtin an argument of the
wrong type or value, overflowing the stack, and throwing a value that is
neither an error nor a string are faults. No clause catches a fault, a clause
with no type and `catch e is error.Error` included: the program ends.

A fault still cleans up. The `defer` statements of the functions that it
leaves run, and the iterator of each `for` loop that it leaves is closed,
before the program ends.

```b3
import "error"

func divide(a, b) {
  defer print("cleaning up")
  return a / b
}

try {
  print(divide(1, 0))
} catch e is error.Error {
  print("never printed")
} catch e {
  print("neither is this")
}
```

This program prints `cleaning up`, and then ends with the fault
`divide by zero`: neither clause runs.

Whether a failure is an error or a fault depends on whether the program could
have ruled it out. A file may be missing however careful the program is, so
[file.read_all] raises an error for it. Giving it a number instead of a name is
a mistake of the program, and a fault.
