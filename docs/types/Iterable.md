---
name: Iterable
summary: Stands for a value that gives a sequence of values, such as a list, a map or an iterator.
keywords: [sequence, collection, loop]
related: [Iter, List, Map, iterate, type, Type]
---

An iterable is a value that gives a sequence of values. These are iterables:

- a [List], which gives its elements;
- a [Map], which gives its keys and values, a pair at a time;
- an iterator, of the type [Iter], which gives what it produces.

`nil` is not one, although a `for` loop and a parameter written `Iter?` take it
as an empty sequence. A string and a reader are not iterables either:
[str.lines] gives the lines of one as an iterator.

A parameter written [Iter] in a signature takes any iterable, and [iterate]
gives the iterator that an iterable stands for.

## Testing for one

No value has the type `Iterable`: `type` gives `List`, `Map` or `Iter` for an
iterable. `Iterable` is a type that names what values can do, and `v is
Iterable` tells whether `v` is one of them, which is the question to ask whether
a `for` loop, an `Iter` parameter or [iterate] takes `v`, `nil` apart.

```b3
var items = [1, 2]

print(type(items), items is Iterable)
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
argument twice. A `List` or a `Map` gives a new iterator each time, and an
iterator only itself, which is used up after the first pass. Such a function
can collect an iterator first:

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
