---
name: Map
summary: Holds key-value pairs that a program can look up, add, change and remove.
keywords: [dictionary, object, hash, table, record, convert, tomap]
related: [maps, len, has, deep_equal]
---

A `Map` associates keys with values, such as `{name: "Ada", age: 36}`. A
program uses one as a dictionary, or as a record with named fields. It can look
a key up, add one, change a value and remove a key, and a map remembers the
order in which its keys were added. The functions that copy, merge and build
maps are in the [maps] package; this page is about the maps themselves.

## Literals

A map literal is a comma-separated list of `key: value` pairs between braces,
and `{}` is an empty map. A name before the colon is a string key: `name: "Ada"`
has the key `"name"`, and even a word of the language such as `for` or `if` can
be written this way. To use the value of an expression as the key, write it in
brackets: `[key]: value`. This is also how to write a key that is not a name,
such as a number or a string with a space. A literal can span several lines,
with a comma after the last pair. `type_of` gives `Map` for a map.

```b3
var key = "role"
var user = {
  name: "Ada",
  age: 36,
  [key]: "admin",
  [1 + 1]: "two",
}

print(user)
print(type_of(user))
print(len(user))
```
```output
{name: "Ada", age: 36, role: "admin", [2]: "two"}
Map
4
```

Printing a map shows its pairs between braces, with the keys that are not
plain names in brackets, and the string values in quotes.

## Keys

Any value can be a key, and the keys of one map can be of different types. A
string, a number, a boolean and nil are found again by value. A list or a map
is found only through the very same list or map, never through another one
that has the same elements. So is a value of a type that a program created,
whatever the `eq` of its type says: see [Type].

```b3
var m = {}

m[1] = "int"
m[true] = "bool"
m[nil] = "nil"
var list_key = [1]
m[list_key] = "list"

print(m[1])
print(m[true])
print(m[nil])
print(m[list_key])
print(m[[1]]?)
print(len(m))
```
```output
int
bool
nil
list
<nil>
4
```

## Reading and writing

For a string key that is a name, `m.key` and `m["key"]` are the same thing. Any
other key is written `m[k]`. Assigning to a key that the map has changes its
value, and assigning to one that it does not have adds it, at the end of the
order. A value can also be updated in place, as in `m.count += 1`.

Reading a key that the map does not have is a fault. Writing `?` after the
read, as in `m.key?` or `m["key"]?`, gives nil instead. The `?` covers the
whole chain of keys before it, so `m.profile.email?` is nil when `profile` is
missing too. [has] tells whether a key is there, and [len] gives the number of
keys.

```b3
var user = {name: "Ada", tags: {lang: "b3"}}

print(user.name)
print(user["name"])
print(user.tags.lang)

user.age = 36
user.age += 1
print(user.age)

print(user.email?)
print(user.profile.email?)
print(has(user, "email"))
```
```output
Ada
Ada
b3
37
<nil>
<nil>
false
```

## Removing keys

[maps.delete] removes a key, and does nothing when the key is not there. It
returns the map. Setting a key to nil does not remove it: the key stays, with
the value nil.

```b3
import "maps"

var m = {a: 1, b: 2}

m.a = nil
print(m)
print(has(m, "a"))

maps.delete(m, "a")
print(m)
print(has(m, "a"))
print(len(m))
```
```output
{a: <nil>, b: 2}
true
{b: 2}
false
1
```

## Order and iteration

A map keeps its keys in the order in which they were added. Changing the value
of a key leaves it where it was, and a key that was removed and then added
again goes to the end. A `for` loop over a map visits the pairs in that order:
`for key, value in m` gives both, and `for key in m` only the keys.

```b3
import "maps"

var m = {b: 1, a: 2}
m.c = 3
m.b = 10
maps.delete(m, "a")
m.a = 20

for key, value in m {
  print(key, value)
}

for key in m {
  print(key)
}
```
```output
b 10
c 3
a 20
b
c
a
```

## Maps are shared

A variable holds a reference to a map, not a copy of it. Assigning a map to
another variable, or passing it to a function, gives the same map, and a change
made through one name shows through the others. `Map(m)` and [maps.clone] make
a copy of the pairs, which is shallow: the values are shared with the original.

## Equality

`==` tells whether two values are the very same map, so two maps with the same
pairs are not `==`. [deep_equal] compares the pairs, and ignores the order in
which they were added.

```b3
var a = {x: 1}
var b = a
var c = {x: 1}

b.x = 2
print(a.x)
print(a == b)
print(a == c)
print(deep_equal({x: 2, y: 3}, {y: 3, x: 2}))
```
```output
2
true
false
true
```

## Combining maps

[maps.update] adds the pairs of another map to a map, and replaces the values
of the keys that they share. [maps.union] does the same on a copy and leaves
its argument alone. `Map(iter)` collects an iterator that gives a key and a
value at a time, and [maps.make] makes a set of the values of an iterator, or a
map of the pairs that a function gives for them.

```b3
import "maps"

var defaults = {color: "red", size: 1}
var custom = maps.union(defaults, {size: 3})
var copy = maps.clone(defaults)

maps.update(copy, {shape: "box"})
print(defaults)
print(custom)
print(copy)

var lengths = maps.make(["a", "bb"], func(s) { return [s, len(s)] })
print(lengths)
```
```output
{color: "red", size: 1}
{color: "red", size: 3}
{color: "red", size: 1, shape: "box"}
{a: 1, bb: 2}
```
