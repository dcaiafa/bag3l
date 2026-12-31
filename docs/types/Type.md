---
name: Type
summary: Represents a type, which is a value that a program tests other values against, and calls.
keywords: [types, class, kind, typeof, instanceof, parent, convert, conversion, "is", isinstance, "type of"]
related: [type, match, Any, Nil, Iterable, Callable, error.new]
---

A type is a value. [type] returns the type of a value, and the names of the
types, such as `Int` and `List`, are values too, so a program compares the two.
`Type` is the type of every type, its own included.

```b3
var v = [1, 2]

print(type(v) == List)
print(type(v) == Map)
print(Int, type(Int), type(Type))
```
```output
true
false
Int Type Type
```

## The types

The types of the language are builtins, which need no import: [Nil], [Bool],
[Int], [Float], [Str], [List], [Map], [Regex], [Func], `Type`, [Iter],
[Reader], [Writer], [Iterable] and [Callable]. No value has the type `Iterable`
or `Callable`. Packages have types of their own: [accum.Accum], [buf.Buffer],
[exec.Process], [file.File], [time.Time], [time.Duration] and [time.Location],
and the package [error] has the error types of the library. `Any`, which
signatures use, is not a type: see [Any].

As with any builtin, a program can declare a variable with the name of a type,
which hides the type, and cannot assign to the builtin.

## Testing a value

`v is T` tells whether `v` is a `T`, and `v is not T` is its negation. Both give
a `Bool`. `v is T` is true when the type of `v` is `T` or, for an error, descends
from `T`, and when `T` is a capability that `v` has (see below).

```b3
func describe(v) {
  if v is Int or v is Float {
    return "a number"
  }
  if v is not Str {
    return f"something else: {type(v)}"
  }
  return "text"
}

print(describe(1.5))
print(describe("tea"))
print(describe([1]))
```
```output
a number
text
something else: List
```

The right side is a name such as `Int` or `time.Time`, an index, a call or any
expression in parentheses. It has to give a type: anything else is a fault,
whatever `v` is. So `v is nil` is a fault, and not a test that is false: write
`v == nil` or `v is Nil`.

`is` has the precedence of the comparisons, and associates to the left: `a + b
is Int` tests the sum, and `a != v is Int` is `(a != v) is Int`. Since `not`
binds more tightly than `is`, `not v is T` is an error that the compiler
reports: write `v is not T`.

## The exact type

`type(v) == T` asks whether `T` is the exact type of `v`. It differs from `v is
T` for an error whose type descends from `T`, and for a capability, which most
of the values that have it do not have as their type.

```b3
import "buf"
import "error"

var e = error.NotFound()
var b = buf.Buffer()

print(e is error.IO, type(e) == error.IO)
print(b is Reader, type(b) == Reader)
```
```output
true false
true false
```

A type is not its name: comparing `type(v)` with a string, as in `type(v) ==
"Int"`, is an error that the compiler reports.

## Capabilities

Five types test what a value can do, and not only what its type is:

| Type | `v is T` is true for |
| --- | --- |
| [Iter] | iterators |
| [Iterable] | lists, maps and iterators |
| [Reader] | files, processes, buffers, and the readers whose type is `Reader`, such as `io.in()` and `stream(it)` |
| [Writer] | files, buffers, `io.out()`, `io.err()`, and what [io.from_crlf] makes of a writer |
| [Callable] | functions, types (also those that cannot be called), files, buffers, `io.out()`, `io.err()`, and what [io.from_crlf] makes of a writer |

A capability is about the kind of value and not its state: a file that was
opened only for reading is a `Writer`, and a closed iterator is an `Iter`. `nil`
has none. A parameter written with one of these names can take more than the
values that have the capability, as the page of each says.

```b3
print([1, 2] is Iterable, [1, 2] is Iter, iterate([1, 2]) is Iter)
print("tea" is Reader, stream(["tea"]) is Reader)
print(print is Callable, Int is Callable, Nil is Callable)
```
```output
true false true
false true
true true true
```

## Patterns

In a [match][topic:match], a pattern that is a type matches the values that are
of that type, and `var n is T` also names the value. A `catch` clause selects
errors by type as well: see [topic:errors#catching-errors].

```b3
func kind(v) {
  match v {
    Int, Float { return "a number" }
    var s is Str { return "text of " + Str(len(s)) + " bytes" }
    _ { return "something else" }
  }
}

print(kind(1))
print(kind("tea"))
print(kind(nil))
```
```output
a number
text of 3 bytes
something else
```

[topic:match#types] has the rules.

## Comparing

`==` tells whether two types are the very same one. A type can be the key of a
map, which makes a map a table by type. Types have no order.

```b3
var names = {[Int]: "a number", [Str]: "a text"}

print(names[type(3)])
print(names[type("x")])
print(names[type(nil)]?)
```
```output
a number
a text
<nil>
```

## Text

The text of a type is the name that a program uses for it, which is what
`print`, `Str` and f-strings give. An error type that [error.new] made has no
name, and its text is the call that made it.

```b3
import "error"
import "time"

var ParseFailed = error.new("failed to parse")

print(Int, f"{type(time.SECOND)}")
print(error.NotFound, ParseFailed)
```
```output
Int time.Duration
error.NotFound error.new("failed to parse")
```

## Fields

A type has two fields, which are read-only:

- `parent` is the parent type, or `nil`. Only error types have one, and
  `error.Error`, which all of them descend from, has none.
- `description` is the description of an error type. On any other type, reading
  it is a fault, as is reading any other field.

```b3
import "error"

print(error.NotFound.parent)
print(error.IO.parent)
print(error.IO.description)
print(error.Error.parent, Int.parent)
```
```output
error.IO
error.Error
I/O error
<nil> <nil>
```

## Calling a type

A call of a type converts a value to the type, or makes a new value of it:

| Call | Gives |
| --- | --- |
| `Bool(v)` | false for `nil` and `false`, true for any other value |
| `Int(v)` | an `Int`, from a number or the text of one |
| `Float(v)` | a `Float`, from a number or the text of one |
| `Str(v)` | the text that `print` writes for `v` |
| `List(iter)` | a new list of the values of `iter` |
| `Map(iter)` | a new map of the entries of `iter` |
| `Regex(s)` | the regex of the pattern `s` |
| `buf.Buffer(s)` | a new buffer that holds `s`, which can be left out |
| `accum.Accum()` | a new accumulator |
| `Type(name, traits)` | a new type; `traits` can be left out |
| `T(args...)` | a value of `T`, for a type `T` that `Type(name, traits)` made |
| `T(detail, data)` | an error, for an error type `T`; both arguments can be left out |

The page of each type says which values its call takes. No other type can be
called: a call of one is a fault, as in `type time.Time cannot be called`.

A type that can be called goes where a function does:

```b3
print(Int("42") + 1)
print(map(["1", "2"], Int) | List())
print(range(3) | List)
```
```output
43
[1 2]
[0 1 2]
```
