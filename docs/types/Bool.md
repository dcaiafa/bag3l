---
name: Bool
summary: Holds a truth value, either true or false.
keywords: [boolean, true, false, truthy, falsy, truthiness, condition, and, or, not]
related: [bool.into, has, in]
---

A `Bool` is a truth value: `true` or `false`, the only two literals of the
type. Comparisons make them (`3 < 4`), and so do `not` and many builtins, such
as [has]. This page also says which values count as true when a condition is not
a `Bool`.

## Truthiness

A condition, in an `if`, a `while`, a ternary or an operand of `not`, `and` and
`or`, does not have to be a `Bool`. Only two values are false: `false` and
`nil`. Every other value is true, and that includes `0`, `0.0`, the empty
string, the empty list and the empty map.

```b3
var values = [false, nil, true, 0, 0.0, "", [], {}]

for v in values {
  if v {
    print("true")
  } else {
    print("false")
  }
}
```
```output
false
false
true
true
true
true
true
true
```

A ternary expression is written `condition ?? a : b`. It gives `a` when the
condition is true and `b` when it is not, by the same rule:

```b3
func size(n) {
  return n >= 100 ?? "big" : n >= 10 ?? "medium" : "small"
}

print(size(5), size(50), size(500))
print(0 ?? "zero is true" : "zero is false")
```
```output
small medium big
zero is true
```

## Operators

`not` gives a `Bool`, whatever the type of its operand: `not nil` is `true` and
`not 0` is `false`.

`and` and `or` give one of their operands, not a `Bool`, and they do not
evaluate the right side when the left side is enough. `a and b` is `a` when `a`
is false, and `b` otherwise; `a or b` is `a` when `a` is true, and `b`
otherwise. That makes `or` a way to give a default to a value that may be `nil`.

```b3
var name = nil

print(not nil)
print(name or "anonymous")
print(1 and 2)
print(nil and 2)
print(false or nil)
```
```output
true
anonymous
2
<nil>
<nil>
```

One thing to watch is that `false` is replaced by the default too:
`false or "x"` is `"x"`. When `false` is a value that you want to keep, compare
with `nil` instead.

## Comparison

`==` and `!=` compare two `Bool`s. A `Bool` is never equal to a value of
another type, so `true == 1` and `false == nil` are both false. Ordering a
`Bool` with `<` or `>`, and doing arithmetic on one, is a fault.

```b3
print(true == true)
print(true != false)
print(true == 1)
print(false == nil)
```
```output
true
true
false
false
```

## Conversions

[bool.into] returns `false` for `false` and `true` for the values that count as
true. To apply the rule of truthiness to any value in an expression, write
`not (not v)`. A `Bool` is written as text by [str.into] and
by an f-string, as `true` or `false`, and it is a fault to convert one with
[int.into].

```b3
import "bool"
import "str"

print(bool.into(0))
print(bool.into(false))
print(not (not nil))
print("done: " + str.into(true))
```
```output
true
false
false
done: true
```
