---
name: Nil
summary: Stands for no value, as in a missing item or an absent result.
keywords: ["nil", "null", none, nothing, missing, absent, optional, empty]
related: [type_of, has]
---

`nil` is the value that means "no value here". It is the only value of its
type, `Nil`, and it is the result of looking for something that is not there,
such as the first item of an empty list. Together with `false`, it is what
counts as false in a condition.

```b3
print(nil)
print(type_of(nil))
print(nil == nil)
print(nil or "default")
```
```output
<nil>
Nil
true
default
```

`print` and f-strings write `nil` as `<nil>`.

To test for `nil`, compare with it, or test for its type: `v == nil` and `v is
Nil` say the same.

```b3
var v

print(v == nil, v is Nil, type_of(v) == Nil)
```
```output
true true true
```

## Where nil comes from

- The literal `nil`, and `return nil`.
- A variable declared without a value: after `var x`, `x` is `nil`.
- An optional access, which is an index or a member access that ends in `?`:
  `m.key?` and `list[i]?` give `nil` where `m.key` and `list[i]` would be a
  fault, for a key that is not in the map and a position that is not in the list.
- A builtin that looks for something and finds nothing: `first([])` and
  `max([])` are `nil`.

```b3
var x
var m = {name: "bag3l"}
var list = [1, 2, 3]

print(x)
print(m.name?)
print(m.version?)
print(list[10]?)
print(first([]))
```
```output
<nil>
bag3l
<nil>
<nil>
<nil>
```

Two things that you might expect to be `nil` are not. Reading a key that a map
does not have, as in `m.version`, is a fault: write `m.version?` when the key
may be missing. And a function that ends without `return`, or with a bare
`return`, gives no value at all, so using its result, as in `var y = f()`, is a
fault; a function that has to give `nil` says `return nil`.

The `?` goes at the end of the whole chain. In the middle of one it is a syntax
error. A `nil` in the middle of the chain is not an error when the chain ends in
`?`: `m.a.b.c?` is `nil` when `m.a` is `nil`.

```b3
var m = {a: {b: 1}}

print(m.a.b?)
print(m.x.b?)
```
```output
1
<nil>
```

## What an operation does with nil

`nil` does not take part in arithmetic or ordering: `nil + 1` and `nil < 1`
are faults, and so are calling `nil` and indexing it without a `?`. These work:

- `==` and `!=` compare it. `nil` is equal only to `nil`, so `nil == false`,
  `nil == 0` and `nil == ""` are all false.
- A condition treats it as false, and `not nil` is `true`.
- `or` gives its right side for a `nil` on the left, which is the way to give a
  default to a value that may be missing. `nil and x` is `nil`.
- `len(nil)` is `0`.
- A slice whose end is `nil` goes to the end of the value: `a[1:nil]` is
  `a[1:]`. A begin of `nil` is a fault.
- A list or a map can hold it: `[nil, 1]` and `{a: nil}`.

A `nil` that a collection holds looks the same as one that is not there:
`m.a?` is `nil` in both cases. To tell them apart, use [has].

```b3
var m = {a: nil}

print(m.a?)
print(m.b?)
print(has(m, "a"))
print(has(m, "b"))
print(len(nil))
```
```output
<nil>
<nil>
true
false
0
```

The `or` default is also taken for `false`, which is not a missing value. When
the value can be `false`, compare with `nil` instead:

```b3
var options = {verbose: false}

print(options.verbose? or true)
print(options.verbose? == nil ?? true : options.verbose)
```
```output
true
false
```

The second line is a ternary expression, `condition ?? a : b`: it gives `a`
when the condition is true and `b` when it is not. The `??` is not an operator
that replaces `nil`, it only chooses by truthiness.

## Conversions

[Bool] and [Str] convert `nil`: `Bool(nil)` is `false`, and `Str(nil)` is
`<nil>`, which is also how an f-string writes it. The other types of the
language that can be called have nothing to make of it, so a call such as
`Int(nil)` or `List(nil)` is a fault. `Nil` itself cannot be called.
