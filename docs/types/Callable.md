---
name: Callable
summary: Represents a value that a program can call with arguments, such as a function.
keywords: [function, closure, lambda, callback, call, func]
related: [map, filter, args, narg, do, reduce]
---

A callable is a value that is followed by parentheses to call it: `f(1, 2)`. A
function is the common one, but not the only one. Where a signature says
`Callable`, as the `fn` parameter of [map] and [filter] does, the builtin calls
the value that it is given as it needs to.

## Functions

There are three ways to write a function. A `func` statement gives it a name, a
`func` expression is a value that can be stored or passed on, and a lambda, which
starts with `&`, is a short function whose body is one expression:

```b3
func add(a, b) {
  return a + b
}

var double = func(x) {
  return x * 2
}
var triple = &x -> x * 3
var sum2 = &a, b -> a + b

print(add(1, 2))
print(double(4))
print(triple(4))
print(sum2(1, 2))
print(List(map([1, 2], triple)))
print(type_of(add), type_of(double), type_of(triple), type_of(len))
```
```output
3
8
12
3
[3 6]
Func Func Func Func
```

The builtins are functions too, so `type_of` gives [Func] for them as well, and a
program can pass one where it passes its own: `map(["ab", "c"], len)`. A lambda
as a step of a pipeline is written in parentheses.

## Arguments and results

A function does not check how many arguments it gets: those that it does not
declare are dropped, and the parameters that get none are `nil`. [narg] tells
how many arguments a call passed, and [args] gives them as a list. A list can
be spread into the arguments of a call by following it with `...`. A builtin, on
the other hand, checks its arguments: too many, too few, or one of the wrong type
is a fault.

A function can return several values, which the caller takes with several
variables. A function that returns nothing can be called as a statement, but
using its value is a fault.

```b3
func summary(a, b) {
  return a + b, a * b
}

var s, p = summary(3, 4)
print(s, p)

func show(a, b) {
  print(a, b)
}

show(1)
show(1, 2, 3)

func total() {
  var t = 0
  for n in args() {
    t += n
  }
  return t
}

var nums = [4, 5, 6]
print(total(nums...))
```
```output
7 12
1 <nil>
1 2
15
```

## Closures

A function keeps the variables that it uses from the scope where it was written,
and shares them with every other function that uses them. A function that makes
a function gives each one variables of its own:

```b3
func counter() {
  var n = 0
  return func() {
    n += 1
    return n
  }
}

var a = counter()
var b = counter()
print(a())
print(a())
print(b())
```
```output
1
2
1
```

## Callbacks

A builtin that takes a `Callable` calls it with the values that it has: [map],
[filter] and [do] call it once for each value of an iterator, with the values that
the iterator gives at a time. A `Map` gives a key and a value, so a lambda that
takes two parameters can read both:

```b3
var scores = {ann: 3, bob: 5}
var lines = scores | map(&name, n -> f"{name}={n}")
print(List(lines))
print(range(3) | map(&n -> n + 1) | List)
```
```output
[ann=3 bob=5]
[1 2 3]
```

## Other callable values

A function is not the only value that can be called:

- A [Writer], such as a buffer or a file, is called with a reader, and writes
  what the reader gives. An [io.ReadWriter] is called in the same way. A buffer
  or a file can be passed as the callback of `map`, which then writes each value
  to it, because it is a callable.
- A type such as `Int` or [buf.Buffer] converts a value, or makes a new one,
  when it is called: `map(["1", "2"], Int)`. See [Type].
- An error type, such as the result of [error.new], creates an error when it is
  called, with a detail string and, if the program wants one, a value:
  `NotFound("no such thing")`.
- A value of a type that a program created, when the type has the
  [trait][Type] `call`. The trait gets the value and then the arguments.

```b3
import "buf"
import "error"

var out = buf.Buffer()
print(List(map(["a", "b"], out)))
print(read(out))

var NotFound = error.new("not found")
print(NotFound("no such thing").message)
```
```output
[1 1]
ab
not found: no such thing
```

```b3
var Greeter = Type("Greeter", {
  call: func(g, name) { return f"{unwrap(g)}, {name}" },
})

var hi = Greeter("hi")

print(hi("Ada"))
print(List(map(["Bob", "Cy"], hi)))
```
```output
hi, Ada
[hi, Bob hi, Cy]
```

An iterator is not a `Callable`, so `it()` is a fault: [next] takes its next
value. Calling any other value, such as a number, a string or a list, is a fault
too.

## `is Callable`

`v is Callable` is true for functions, for types, for writers, which are files,
buffers, the writers of [io.out] and [io.err] and what [io.from_crlf] makes of
a writer (an [io.ReadWriter] included), and for the values of a type that a
program created with `call`. It does not say that a call succeeds. Every type is
a `Callable`, also one that cannot be called, such as `time.Time`: a parameter
written `Callable` takes it, and the call, whether the program or the builtin
makes it, is a fault, such as `type time.Time cannot be called`.

```b3
import "io"
import "time"

var Silent = Type("Silent")
var values = [print, Int, io.out(), time.Time, io.err(), iterate([1]), "f", Silent(1)]

for v in values {
  print(v is Callable)
}
```
```output
true
true
true
true
true
false
false
false
```
