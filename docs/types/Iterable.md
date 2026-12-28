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

## The type

No value has the type `Iterable`: `type` gives `List`, `Map` or `Iter` for an
iterable. `Iterable` is a type that names what values can do, and not what they
are.

```b3
var items = [1, 2]

print(type(items), type(items) == Iterable)
print(type(iterate(items)))
```
```output
List false
Iter
```
