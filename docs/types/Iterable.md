---
name: Iterable
summary: Stands for a value that gives a sequence of values, such as a list, a map or an iterator.
keywords: [sequence, collection, loop]
related: [Iter, List, Map, iterate, type_of, Type]
---

An iterable is a value that gives a sequence of values. These are iterables:

- a [List], which gives its elements;
- a [Map], which gives its keys and values, a pair at a time;
- an iterator, of the type [Iter], which gives what it produces;
- a value of a type that a program created with the [trait][Type] `iterate`,
  which gives what the iterator of the trait produces.

`nil` is not one, although a `for` loop and a parameter written `Iter?` take it
as an empty sequence. A string and a reader are not iterables either:
[str.lines] gives the lines of one as an iterator.

A parameter written [Iter] in a signature takes any iterable, and [iterate]
gives the iterator that an iterable stands for.

## Testing for one

No value has the type `Iterable`: `type_of` gives `List`, `Map`, `Iter` or the
type that a program created for an iterable. `Iterable` is a type that names what
values can do, and `v is Iterable` tells whether `v` is one of them, which is the
question to ask whether a `for` loop, an `Iter` parameter or [iterate] takes `v`,
`nil` apart.

```b3
var items = [1, 2]

print(type_of(items), items is Iterable)
print(iterate(items) is Iterable, {a: 1} is Iterable)
print("ab" is Iterable, nil is Iterable)
```
```output
List true
true true
false false
```

## Iterable and Iter

Every iterator is an `Iterable`, but not every iterable is an [Iter]: `[1, 2]
is Iter` is false. The difference matters to a function that goes over its
argument twice. A `List` or a `Map` gives a new iterator each time, as the
`iterate` of a type that a program created should, and an iterator only itself,
which is used up after the first pass. Such a function can collect an iterator
first:

```b3
func twice(v) {
  if v is Iter {
    v = List(v)
  }
  for x in v {
    print(x)
  }
  for x in v {
    print(x)
  }
}

twice(range(2))
```
```output
0
1
0
1
```

A type that has `iterate` makes its values iterables, and not iterators:

```b3
var Countdown = Type("Countdown", {
  iterate: func(c) {
    var n = unwrap(c)
    while n > 0 {
      yield n
      n -= 1
    }
  },
})

var c = Countdown(2)

print(c is Iterable, c is Iter, type_of(c))
for n in c {
  print(n)
}
print(List(c))
```
```output
true false Countdown
2
1
[2 1]
```
