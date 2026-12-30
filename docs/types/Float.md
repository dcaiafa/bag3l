---
name: Float
summary: Holds a number with a fraction, a 64-bit floating point number.
keywords: [float, double, decimal, real, number, fraction, convert, cast]
related: [float.parse, math.trunc, Int]
---

A `Float` is a number with a fraction, such as `3.14` or `-0.5`. It is a 64-bit
floating point number, so it holds most decimal fractions only approximately.
This page is about floats themselves.

## Literals

A float literal is decimal digits, a point, and decimal digits: `0.5`,
`3.14`, `100.0`. Digits are needed on both sides of the point, and there is no
exponent form: `.5`, `1.` and `1e3` are syntax errors. A minus sign in front is
the unary operator, so `-1.5` is the negation of `1.5`. To read a float with an
exponent from text, use `float.parse`, which accepts `"1e3"`.

When a `Float` is printed, a fraction of zero is left out, and a very large or
very small number is written with an exponent. `print` shows a `Float` of `3.0`
as `3`, and `1000000.0` as `1e+06`. Its type does not change, and neither does
its value. An f-string takes a format that sets how a number is written:

```b3
print(3.14)
print(3.0)
print(1000000.0)
print(f"{1000000.0%.2f}")
print(f"{3.14159%.2f}")
```
```output
3.14
3
1e+06
1000000.00
3.14
```

## Arithmetic

`+`, `-`, `*` and `/` on two `Float`s give a `Float`. When one side is an `Int`,
it is converted to a `Float` first, so the result is a `Float`, and `/` keeps the
fraction. This is also how to turn an `Int` into a `Float`: `n + 0.0`.

```b3
print(1.5 + 2)
print(7 / 2.0)
print(7 / 2)
print(2.0 * 3)
```
```output
3.5
3.5
3
6
```

The last line prints `6`, which is the `Float` `6.0`. Dividing by zero, a
`Float` or an `Int`, is a fault: the result is never an infinity.

A float stores a sum such as `0.1 + 0.2` with a small error, so comparing the
result of a calculation with `==` is rarely what you want. Compare the
difference with a small number instead:

```b3
var sum = 0.1 + 0.2

print(sum)
print(sum == 0.3)
print(sum - 0.3 < 0.000001)
```
```output
0.30000000000000004
false
true
```

## Comparison

`==`, `!=`, `<`, `<=`, `>` and `>=` compare the values of numbers, `Int` or
`Float`, so `1 == 1.0` is true. A `Float` is never equal to a value that is not a
number, and ordering it against one is a fault. A not-a-number value, which
`float.parse` makes from `"NaN"`, is different from everything, itself
included, and unordered:

```b3
import "float"

var nan = float.parse("NaN")

print(1 == 1.0)
print(2.5 > 2)
print(nan == nan)
print(nan != nan)
print(nan < 1)
```
```output
true
true
false
true
false
```

## Truthiness

Every `Float` counts as true in a condition, `0.0` included. Only `nil` and
`false` are false.

## Conversions

`Float(v)` converts a value to a `Float`:

- a `Float` is returned as it is;
- an `Int` is converted to a `Float`;
- a `Str` is read as [float.parse] reads it: what a float literal writes, and
  also an exponent (`"1e-2"`), `"inf"` and `"NaN"`. A string that has spaces
  around the number, or is not a number, raises an `error.Parse`, which `try`
  can catch; see [topic:errors#library-errors].

Any other value, `nil` and a `Bool` included, is a fault.

```b3
import "error"

print(Float(7) / 2)
print(Float("1e-2") * 100)

try {
  Float("1,5")
} catch e is error.Parse {
  print("not a number")
}
```
```output
3.5
1
not a number
```

The other way, [Int] drops the fraction, rounding toward zero. A `Float` that is
out of the range of an `Int`, infinite or not a number is a fault there.
[math.trunc] drops the fraction too and keeps the type: its result is a `Float`,
so it takes any. A `Float` is written as text by [Str], or by an f-string.

```b3
import "math"

print(Int(-3.9))
print(math.trunc(-3.9))
print("pi is about " + Str(3.14))
```
```output
-3
-3
pi is about 3.14
```
