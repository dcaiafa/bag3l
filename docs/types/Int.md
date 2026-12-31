---
name: Int
summary: Holds a whole number, a signed 64-bit integer.
keywords: [integer, number, whole number, char, character, convert, cast, truncate, toint]
related: [int.parse, mod, Float]
---

An `Int` is a whole number, such as `42` or `-7`, stored in 64 bits with a sign:
from -9223372036854775808 to 9223372036854775807. Numbers with a fraction are
`Float`s. This page is about the integers themselves.

## Literals

An integer literal is a run of decimal digits. A minus sign in front of it is
the unary operator, so `-7` is the negation of `7`. A literal does not take a
leading zero, a base prefix, an exponent or underscores: `007`, `0xff`, `1e3`
and `1_000` are syntax errors. To read a number in another base from text, use
[int.parse].

A literal must be in the range of an `Int`, or it is a compile error. The
compiler folds a minus in front of a literal into the literal, so
`-9223372036854775808`, the minimum `Int`, is valid, although
`9223372036854775808` alone is not.

A character literal, such as `'a'`, is an `Int` as well: the code point of the
character. It takes one character, or one of the escapes `\n`, `\r`, `\t`,
`\'` and `\\`.

```b3
print(42)
print(-7)
print('a')
print('\n')
print('é')
print('z' - 'a')
```
```output
42
-7
97
10
233
25
```

A character literal is a number, so it takes part in arithmetic and compares
equal to the bytes of a `Str`: `"abc"[0] == 'a'` is true.

## Arithmetic

`+`, `-` and `*` give an `Int` when both sides are `Int`s. `/` of two `Int`s is
an integer division: it drops the fraction, rounding toward zero. [mod] gives
the remainder, which has the sign of the dividend. Dividing by zero, with `/` or
with `mod`, is a fault.

```b3
print(7 / 2)
print(-7 / 2)
print(mod(7, 3))
print(mod(-7, 3))
print(2 + 3 * 4)
```
```output
3
-3
1
-1
14
```

The result of an operation that leaves the range of an `Int` wraps around,
without an error:

```b3
var max = 9223372036854775807

print(max + 1)
print(max * 2)
```
```output
-9223372036854775808
-2
```

When one side is a `Float`, the other is converted to a `Float` and the result
is a `Float`. That is also how to get a division with a fraction: `3 / 2` is `1`,
and `3 / 2.0` is `1.5`.

```b3
print(3 / 2)
print(3 / 2.0)
print(1 + 1.5)
```
```output
1
1.5
2.5
```

Assignment operators such as `+=` and the statements `i++` and `i--` work on
`Int`s the same way.

## Comparison

`==` and `!=` compare the values of numbers, whatever their type: `1 == 1.0` is
true. `<`, `<=`, `>` and `>=` order two numbers, `Int` or `Float`. An `Int` is
never equal to a value that is not a number, such as `"1"` or `true`, and
ordering it against one is a fault. The exception is the `Int` `0` with a
[time.Duration]: `0` is equal to the zero duration, and any duration can be
ordered against it.

```b3
print(1 == 1.0)
print(2 < 2.5)
print(1 == "1")
print(0 == false)
print(0 == nil)
```
```output
true
true
false
false
false
```

## Truthiness

Every `Int` counts as true in a condition, `0` included. Only `nil` and `false`
are false, so use `n == 0` to test for zero.

```b3
if 0 {
  print("0 is true")
}
```
```output
0 is true
```

## Conversions

`Int(v)` converts a value to an `Int`:

- an `Int` is returned as it is;
- a `Float` loses its fraction, rounding toward zero: `3.9` gives `3` and `-3.9`
  gives `-3`. One that is out of the range of an `Int`, infinite or not a number
  is a fault;
- a `Str` is read as a number in decimal, or in the base that a prefix says
  (`0x1f` is 31). A string that is not a number raises an `error.Parse`, which
  `try` can catch; see [topic:errors#library-errors].

Any other value, `nil` and a `Bool` included, is a fault.

```b3
import "error"

print(Int(3.9))
print(Int("42"))
print(Int("0x1f"))

try {
  Int("forty-two")
} catch e is error.Parse {
  print("not a number")
}
```
```output
3
42
31
not a number
```

To turn an `Int` into text, use [Str], or put it in an f-string, where a
format after the value sets how it is written:

```b3
var n = 255

print("n = " + Str(n))
print(f"{n} is {n%x} in hex, {n%08b} in binary")
```
```output
n = 255
255 is ff in hex, 11111111 in binary
```
