---
name: List
summary: Holds an ordered sequence of values that a program can change.
keywords: [array, sequence, vector, collect, convert, tolist, to_list, materialize]
related: [list, len, sort, deep_equal, enumerate]
---

A `List` is an ordered sequence of values, such as `[1, "two", nil]`. Its
elements can be of any type, and a program can read, replace and add them. The
functions that build and change lists are in the [list] package; this page is
about the lists themselves.

## Literals

A list literal is a comma-separated sequence of expressions between brackets.
The elements can be of different types, and a literal can span several lines,
with a comma after the last element. A name followed by `...` inside a literal
puts the elements of that list in place, which is how a program joins lists.
`type_of` gives `List` for a list.

```b3
var items = [1, "two", nil, [3, 4]]

print(type_of(items))
print(len(items))
print(items)

var more = [0, items[3]..., 5]
print(more)
```
```output
List
4
[1 two <nil> [3 4]]
[0 3 4 5]
```

Printing a list shows its elements between brackets, without the quotes of the
strings.

## Indexing

`a[i]` is the element at position `i`, counting from 0. A negative position
counts from the end, so `a[-1]` is the last element. A position outside the
list is a fault, unless the index is written `a[i]?`, which gives nil.

An element is replaced with `a[i] = v`, and can be updated in place, as in
`a[i] += 1` or `a[i]++`. The position has to be one that the list already
has: assigning to a position past the end, or to a negative one, is a fault.
A list grows with [list.append], not by assignment.

```b3
var a = [10, 20, 30, 40, 50]

print(a[0])
print(a[-1])
print(a[10]?)

a[1] = 21
a[2] += 5
print(a)
```
```output
10
50
<nil>
[10 21 35 40 50]
```

## Slices

`a[begin:end]` is the list of the elements from `begin` up to, but not
including, `end`. Either index can be left out, and an `end` of `nil` is the
same as none. A negative `end` counts from the end of the list, an `end` past
the end is the end, and a `begin` that comes after `end` gives an empty list. A
negative `begin` is a fault, unlike a negative index, and so is a `begin` of
`nil`.

```b3
var a = [10, 20, 30, 40, 50]

print(a[1:3])
print(a[3:])
print(a[:-1])
print(a[2:100])
print(a[4:1])
```
```output
[20 30]
[40 50]
[10 20 30 40]
[30 40 50]
[]
```

## Adding elements

[list.append] adds elements at the end of the list, [list.append_iter] adds
what an iterator produces, and both return the list that they changed.
[list.find] gives the position of an element, or nil. `List(iter)` collects an
iterator into a new list.

```b3
import "list"

var a = [1, 2]
list.append(a, 3, 4)
print(a)
list.append_iter(a, range(10, 12))
print(a)
print(list.find(a, 10))
print(list.find(a, 99))
```
```output
[1 2 3 4]
[1 2 3 4 10 11]
4
<nil>
```

The `+` operator does not work on lists: adding two lists is a fault. Join
them with `...` in a literal, which makes a new list and leaves the others as
they were:

```b3
var a = [1, 2]
var b = [3]
var joined = [a..., b..., 4]

joined[0] = 9
print(joined)
print(a)
```
```output
[9 2 3 4]
[1 2]
```

## Lists are shared

A variable holds a reference to a list, not a copy of it. Assigning a list to
another variable, or passing it to a function, gives the same list: a change
made through one name shows through the others. The same goes for a list that
is inside another list or a map. `List(l)` makes a copy of the list `l`, which
is shallow: what is inside it is shared with the original.

## Equality

`==` tells whether two values are the very same list, not whether they have
the same elements, so two lists with equal elements are not `==`. [deep_equal]
compares the elements, and the elements of the elements. The functions that
look for an element, such as [list.find] and [has], match a list inside a list
the same way: only the same list matches.

```b3
import "list"

var a = [1, 2]
var b = a

list.append(b, 3, 4)
print(a)
print(a == b)
print([1, 2] == [1, 2])
print(deep_equal([1, 2], [1, 2]))
```
```output
[1 2 3 4]
true
false
true
```

## Iteration

A `for` loop over a list gives its elements in order. A list produces one value
at a time, so to get the position as well, loop over [enumerate]. A list can
also be given to the functions that take an iterator, as in `a | map(f)`, and
[len] gives its number of elements.

```b3
var names = ["ada", "grace", "edsger"]

for name in names {
  print(name)
}

for i, name in enumerate(names) {
  print(i, name)
}
```
```output
ada
grace
edsger
0 ada
1 grace
2 edsger
```
