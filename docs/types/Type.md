---
name: Type
summary: Represents a type, which is a value that a program compares, looks up and calls.
keywords: [types, class, kind, typeof, parent]
related: [type, Any, Nil, Callable, error.new]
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
or `Callable`. Packages have types of their own, such as [time.Time] and
[buf.Buffer], and the package [error] has the error types of the library. `Any`,
which signatures use, is not a type: see [Any].

As with any builtin, a program can declare a variable with the name of a type,
which hides the type, and cannot assign to the builtin.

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
| `T(detail, data)` | an error, for an error type `T`; both arguments can be left out |

The page of each type says which values its call takes. A call of any other
type is a fault, as in `type time.Time cannot be called`.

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
