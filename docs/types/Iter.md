---
name: Iter
summary: Represents a sequence of values that is produced one at a time, as it is asked for.
keywords: [iterator, generator, yield, for, loop, pipeline, sequence, lazy, stream]
related: [Iterable, range, map, filter, take, first, iterate, next, close, dont_close, List, str.lines]
---

An iterator is a sequence of values that is produced one at a time, when
something asks for the next one. It never has to hold the whole sequence, so it
can be long, or endless. `for` loops, pipelines and most of the builtins of the
language work on iterators: [range] makes one, [map] and [filter] turn one into
another, and [first], [sum] and [List] consume one.

An iterator is used once. Each value that a loop or a builtin takes from it is
gone from it, and when it ends it is closed (see "Closing an iterator" below).
Where a signature says `Iter`, it takes an iterator, or one of the values in the
next section.

## What an `Iter` parameter accepts

A parameter of type `Iter` takes:

- an iterator, which is used as it is;
- a `List`, which gives its elements in order, from the first one each time;
- a `Map`, which gives its keys and values, a pair at a time;
- a value of a type that a program created with the [trait][Type] `iterate`,
  which gives the iterator that the trait makes, a new one each time;
- `nil`, as an empty sequence, only where the signature says `Iter?`.

Any other value is a fault. A string, in particular, is not a sequence: [str.lines]
turns the text of a string, or of any reader, into an iterator of lines. A
reader is not one either; [stream] goes the other way, from an iterator to a
[Reader].

```b3
var scores = {ann: 3, bob: 5}

print(List([10, 20]))
print(count(scores))
print(List(range(3)))

for name, score in scores {
  print(name, score)
}
```
```output
[10 20]
2
[0 1 2]
ann 3
bob 5
```

[iterate] gives the iterator that a value stands for, so that a program can
hold it, and [next] takes one value from it.

## `is Iter`

`v is Iter` is true for an iterator only, such as a generator or what [range]
and [map] return. A parameter takes more than that: a `List` and a `Map` are
not iterators, and neither is `nil` or a value of a type that a program created,
also one that has `iterate`. To ask whether a `for` loop or an `Iter`
parameter takes a value, use [Iterable]. A closed iterator is still an `Iter`.

```b3
var items = [1, 2]

print(items is Iter, iterate(items) is Iter)
print(range(3) is Iter, type_of(range(3)) == Iter)
print(nil is Iter)
```
```output
false true
true true
false
```

## Generators

A function that has a `yield` statement is a generator. Calling it does not run
its body: it returns an iterator, and the body runs, up to the next `yield`,
each time a value is asked for. A `return` with no value, or the end of the
body, ends the sequence.

```b3
func countdown(n) {
  print("start")
  while n > 0 {
    yield n
    n -= 1
  }
  print("done")
}

var it = countdown(2)
print("created")

for n in it {
  print(n)
}
```
```output
created
start
2
1
done
```

`yield` can give several values at a time, and the loop that reads them names
each one:

```b3
func pairs(words) {
  var i = 0
  for w in words {
    yield i, w
    i += 1
  }
}

for i, w in pairs(["a", "b"]) {
  print(i, w)
}
```
```output
0 a
1 b
```

A loop can name fewer variables than the iterator gives values, and then it
ignores the rest, as `for key in scores` does for a `Map`. Naming more is a
fault: a `List` gives one value at a time, so `for i, x in [5, 6]` fails. Use
[enumerate] to number the elements of a sequence.

## Loops

`for x in v { ... }` runs its body once for each value that `v` gives, where `v`
is anything that an `Iter` parameter accepts. `break` leaves the loop, and
`continue` goes on to the next value. A loop over `nil` does nothing.

A loop closes the iterator when it ends, and also when it is left early, by
`break` or by an error.

## Pipelines

The operator `|` passes the value on its left to the call on its right as the
first argument: `a | f(b)` is `f(a, b)`, and `a | f` is `f(a)`. That puts each
step of a chain of iterators in the order in which it happens. A step that is a
lambda is written in parentheses, and a step such as `.name` reads a field of
the value.

```b3
var squares = range(10) | map(&n -> n * n) | filter(&n -> mod(n, 2) == 0)
print(List(squares))

print(range(4) | sum)
print([3, 1, 2] | max)
print(range(5) | take(3) | List)
```
```output
[0 4 16 36 64]
6
3
[0 1 2]
```

An iterator that is made and never consumed does nothing: `map` and the other
builtins that return an iterator are lazy, and run only as much as the consumer
asks for.

## Taking values by hand

`next(it)` takes the next value of an iterator, and a `true` after it. When the
iterator has ended it returns `false` after as many nils as there are values to
read, and closes it. `next` takes an iterator and not a `List`, a `Map` or a
value of a type that a program created: use [iterate] to get one.

```b3
var it = iterate([1, 2, 3])
var a, _ = next(it)
var b, _ = next(it)
print(a, b)
print(List(it))

var short = iterate([7])
var v, ok = next(short)
print(v, ok)
v, ok = next(short)
print(v, ok)
```
```output
1 2
[3]
7 true
<nil> false
```

## Closing an iterator

An iterator can hold something that has to be released: a generator can have
`defer` statements that close a file or undo a change, and an iterator that
reads a file holds it open. Closing the iterator releases it. That
runs the `defer` statements of a generator, and closes the reader that
[str.lines] is reading.

An iterator is closed when:

- it ends, because it has no more values;
- a `for` loop over it ends or is left early;
- a builtin that stops before the end is done with it, as [first] and [take] do;
- the program calls [close] on it.

A closed iterator cannot be used again. A loop, a builtin or `next` that is
given one fails with an "iterator is closed" fault, which no `try` catches.

```b3
func numbers() {
  defer func() { print("closed") }()
  yield 1
  yield 2
  yield 3
}

for n in numbers() {
  print(n)
  if n == 2 {
    break
  }
}
print("after the loop")
print(first(numbers()))
```
```output
1
2
closed
after the loop
closed
1
```

A builtin that closes the iterator it is given is a problem when the program
wants to take some of the values and leave the rest for later. [dont_close]
returns an iterator over the same values that does not close the original one
when it is closed:

```b3
func numbers() {
  defer func() { print("closed") }()
  yield 1
  yield 2
  yield 3
}

var it = numbers()
print(List(take(dont_close(it), 1)))
print(List(it))
```
```output
[1]
closed
[2 3]
```

`take` here closes the iterator of `dont_close`, and that leaves `it` open: the
last line reads the rest of it, and `it` is closed when it ends.
