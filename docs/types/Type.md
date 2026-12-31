---
name: Type
summary: Represents a type, which is a value that a program tests other values against, and calls.
keywords: [types, class, kind, typeof, instanceof, parent, convert, conversion, "is", isinstance, "type of", trait, traits, custom type, operator overloading]
related: [type_of, unwrap, match, Any, Nil, Iterable, Callable, error.new]
---

A type is a value. [type_of] returns the type of a value, and the names of the
types, such as `Int` and `List`, are values too, so a program compares the two.
`Type` is the type of every type, its own included.

```b3
var v = [1, 2]

print(type_of(v) == List)
print(type_of(v) == Map)
print(Int, type_of(Int), type_of(Type))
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
[exec.Process], [file.File], [io.ReadWriter], [time.Time], [time.Duration] and
[time.Location], and the package [error] has the error types of the library. A
program creates types of its own as well (see below). `Any`, which signatures
use, is not a type: see [Any].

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
    return f"something else: {type_of(v)}"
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

`type_of(v) == T` asks whether `T` is the exact type of `v`. It differs from
`v is T` for an error whose type descends from `T`, and for a capability, which
most of the values that have it do not have as their type.

```b3
import "buf"
import "error"

var e = error.NotFound()
var b = buf.Buffer()

print(e is error.IO, type_of(e) == error.IO)
print(b is Reader, type_of(b) == Reader)
```
```output
true false
true false
```

A type is not its name: comparing `type_of(v)` with a string, as in
`type_of(v) == "Int"`, is an error that the compiler reports.

## Capabilities

Five types test what a value can do, and not only what its type is:

| Type | `v is T` is true for |
| --- | --- |
| [Iter] | iterators |
| [Iterable] | lists, maps, iterators, and the values of a type that a program created with `iterate` |
| [Reader] | files, processes, buffers, [io.ReadWriter] values, and the readers whose type is `Reader`, such as `io.in()` and `stream(it)` |
| [Writer] | files, buffers, `io.out()`, `io.err()`, and what [io.from_crlf] makes of a writer, [io.ReadWriter] values included |
| [Callable] | functions, types (also those that cannot be called), files, buffers, `io.out()`, `io.err()`, what [io.from_crlf] makes of a writer, and the values of a type that a program created with `call` |

A capability is about the kind of value and not its state: a file that was
opened only for reading is a `Writer`, and a closed iterator is an `Iter`. `nil`
has none. A parameter written with one of these names can take more than the
values that have the capability, as the page of each says. A value of a type
that a program created is never an `Iter`, a `Reader` or a `Writer`.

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

print(names[type_of(3)])
print(names[type_of("x")])
print(names[type_of(nil)]?)
```
```output
a number
a text
<nil>
```

## Text

The text of a type is the name that a program uses for it, which is what
`print`, `Str` and f-strings give. An error type that [error.new] made has no
name, and its text is the call that made it. The text of a type that a program
created is the name that [Type] was given.

```b3
import "error"
import "time"

var ParseFailed = error.new("failed to parse")

print(Int, f"{type_of(time.SECOND)}")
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

## Creating a type

`Type(name, traits)` creates a type, and a call of that type makes a value of
it. There is no other syntax for it. `traits` is a map of functions, the
**traits** of the type, one for each operation that its values support. A value
can do what its type has a trait for, and an operation that it has no trait for
is a fault, as `len(5)` is, except that every value has a text and can be
compared with `==`. The types of the language have traits in the same way. They
are given when a type is created, and do not change.

The name of the type, its payload and [unwrap] are described with the signature
`Type(name, traits)`, at the end of this page.

This type adds vectors, negates them, scales them and compares them:

```b3
var Vec = Type("Vec", {
  new: func(x, y) { return {x: x, y: y} },
  str: func(v) { return f"({v.x}, {v.y})" },
  index: func(v, key) { return unwrap(v)[key] },
  eq: func(a, b) { return a.x == b.x and a.y == b.y },
  add: func(a, b) { return Vec(a.x + b.x, a.y + b.y) },
  neg: func(v) { return Vec(-v.x, -v.y) },
  mul: func(a, b) {
    if a is Vec {
      return Vec(a.x * b, a.y * b)
    }
    return Vec(a * b.x, a * b.y)
  },
})

func dot(a, b) {
  return a.x * b.x + a.y * b.y
}

func main() {
  var v = Vec(1, 2)

  print(v + Vec(3, 4))
  print(2 * v, -v)
  print(v == Vec(1, 2))
  print(type_of(v), v is Vec)
  print(v | dot(v))
}
```
```output
(4, 6)
(2, 4) (-1, -2)
true
Vec true
5
```

A package gives such a type to the programs that import it by holding it in a
variable: see [topic:overview#types-of-your-own].

### The traits

| Name | Called as | Used by | Returns |
| --- | --- | --- | --- |
| `new` | `new(args...)` | a call of the type, `T(args...)` | the payload |
| `str` | `str(v)` | `print`, `Str(v)`, f-strings and formats | a `Str` |
| `call` | `call(v, args...)` | `v(args...)` | as many values as the call needs |
| `index` | `index(v, key)` | `v[key]`, `v.name` | the value |
| `set_index` | `set_index(v, key, value)` | `v[key] = value`, `v.name = value` | nothing |
| `slice` | `slice(v, begin, end)` | `v[begin:end]`; an omitted `begin` is 0, and an omitted `end` is `nil` | the value |
| `len` | `len(v)` | `len(v)` | an `Int` that is not negative |
| `has` | `has(v, key)` | `has(v, key)`, `v[key]?` | a `Bool` |
| `iterate` | `iterate(v)` | `for`, `[v...]`, `iterate(v)`, an `Iter` parameter | an `Iter`, a `List` or a `Map` |
| `reader` | `reader(v)` | a `Reader` parameter | a `Reader` or a `Str` |
| `close` | `close(v)` | `close(v)` | nothing |
| `eq` | `eq(a, b)` | `==`, `!=` | a `Bool` |
| `cmp` | `cmp(a, b)` | `<`, `<=`, `>`, `>=` | an `Int`: negative, zero or positive, as `a` is before, equal to or after `b` |
| `add`, `sub`, `mul`, `div` | `add(a, b)`, and the others alike | `+`, `-`, `*`, `/` | the value |
| `mod` | `mod(a, b)` | [mod] | the value |
| `neg` | `neg(v)` | `-v` | the value |

A result of another type is a fault that names the type and the trait, such as
`Vec: "len" must return an Int, not Str`. An error that one of these functions
raises leaves the operation as it is, with its type, so a `try` catches it.

- `v[key]` gives what `index` returns, `nil` included. So to say that a key is
  missing `index` has to fail, as `unwrap(v)[key]` does when the payload is a
  map. For `v[key]?`, a type with `has` is asked first, and the result is `nil`
  when `has` returns `false`. Without `has`, `v[key]?` calls `index` as
  `v[key]` does.
- A path such as `".name"`, which [sort], [unique], [mapreduce] and
  [accum.pick] take, reads a value of the type with `index`. The value has no
  key when `has` returns `false`, or when the type has no `index`. An error that
  `has` or `index` raises leaves the call, and is not taken for a missing key,
  so a type without `has` whose `index` fails for a key that it does not know
  makes the whole call fail.
- `iterate` is called each time an iterator is needed, so it should return a
  new one each time. That iterator is closed as any other is, and `v` is not.
- `reader` makes a reader of the value, as a builtin makes one of a `Str`. The
  builtin that asked for it closes that reader, and not `v`.
- `close` is only called by [close]. It is not called when the program ends, so
  use `defer close(v)`. A second `close(v)` calls it again.
- `str` is also called for a value inside a list or a map, and by the builtins
  that write the text of a value, such as [str.join] and
  [encoding/json.encode].
- A builtin that has several forms, such as [take], takes a value that fits
  more than one of them as a callable first, then as a sequence, then as a
  reader. So `take(v, 3)` gives an iterator when the type has `iterate` and
  `reader`.

A collection gets its `for` loop from a generator:

```b3
import "list"

var Stack = Type("Stack", {
  new: func() { return [] },
  len: func(s) { return len(unwrap(s)) },
  iterate: func(s) {
    var items = unwrap(s)
    var i = len(items) - 1
    while i >= 0 {
      yield items[i]
      i -= 1
    }
  },
})

var s = Stack()
list.append(unwrap(s), 1, 2, 3)

print(s, len(s), s is Iterable)
for x in s {
  print(x)
}
```
```output
<Stack> 3 true
3
2
1
```

### Operators

For `a + b`, and the other arithmetic operators, the type of `a` is asked first,
and the type of `b` only when that of `a` does not take the operands. The
function gets them in the order that they are written, so for `2 * v` the `mul`
of the type of `v` is called with `(2, v)`: `Int` does not take a `Vec`. Once a
function of a program is called, its result, or its error, is that of the
operator. A `nil` operand is a fault, and no function is called. `a += b` is `a
= a + b`.

`eq` and `cmp` are only called with two values of their type. `==` between such
a value and one of another type is `false`, and `!=` is `true`, without calling
anything, and ordering them is a fault. A value is equal to itself without a
call of `eq`. `cmp` does not give `==`: a type with an order normally has `eq`
too. [sort], [min] and [max] use `cmp`.

### What the values cannot do

- Without `eq`, `==` is identity: a value is equal to itself only. It is never a
  fault.
- The keys of a map, [has] on a list, [in], [unique] and [hist] compare these
  values by identity, whatever `eq` says. Two equal vectors are two keys.
- A condition takes every one of them as true, and never runs code of the type.
- There is no inheritance: `T.parent` is `nil`, and `v is T` is true only for a
  value of `T` itself, besides the capabilities.
- There are no methods. `v.f(x)` reads `f` from `v` with `index` and calls what
  it gives with `x`, and `v` is not passed. A package gives functions that take
  the value instead, as in `dot(v, w)` or `v | dot(w)`.
- A value cannot be an `Iter`, so `next(v)` is a fault: write
  `next(iterate(v))`. It cannot be a `Writer` either: a [buf.Buffer] collects
  what is written.
- A pattern of a list or a map does not look inside such a value: write
  `var v is Vec when v.x > 0`.

### A type that names itself

The functions of a type often make values of it, as the `add` of `Vec` does. A
variable of a package, or of a program with a `main` function, can be named in
its own value. In a script, and inside a function, a variable is not visible
before the end of its declaration, so declare it first and then assign the type
to it:

```b3
var Path
Path = Type("Path", {
  str: func(p) { return unwrap(p) },
  div: func(p, name) { return Path(f"{unwrap(p)}/{name}") },
})

print(Path("etc") / "bag3l" / "conf")
```
```output
etc/bag3l/conf
```
