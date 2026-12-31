---
name: Str
summary: Holds text as an immutable sequence of bytes, usually UTF-8.
keywords: [string, text, convert, "to string", tostring, format, stringify]
related: [str]
---

A `Str` is a string, such as `"héllo"`. It is an immutable sequence of bytes,
usually the UTF-8 text of a string literal. What a program does with strings,
from changing their case to splitting them into lines, is in the [str] package.
This page is about the strings themselves.

## Bytes, not characters

The length of a string, and every index into it, count bytes. `"héllo"` has five
characters and six bytes, because `é` takes two bytes in UTF-8.

```b3
var s = "héllo"

print(type_of(s))
print(len(s))
print(s[0] == 'h')
print(s[1])
print(s[-1] == 'o')
print(s[10]?)
```
```output
Str
6
true
195
true
<nil>
```

Indexing a string gives the byte at that position as an `Int`: `s[1]` is the
first of the two bytes of `é`, and a character literal such as `'h'` is the
`Int` of its byte. A negative position counts from the end. A position outside
the string is a fault, unless the index is written `s[i]?`, which gives nil.
`type_of` gives `Str` for a string.

## Slices

`s[begin:end]` is the part of a string from `begin` up to, but not including,
`end`. Either index can be left out, and an `end` of `nil` is the same as
none. A negative `end` counts from the end of the string, an `end` past the end
is the end, and a `begin` that comes after `end` gives an empty string. A
negative `begin` is a fault, and so is a `begin` of `nil`.

```b3
var s = "hello world"

print(s[0:5])
print(s[6:])
print(s[:-6])
print(s[6:100])
print(s[8:3] == "")
```
```output
hello
world
hello
world
true
```

The indexes are positions of bytes, so a slice can cut a multi-byte character
in two.

## Concatenation

`+` joins two strings. Both sides have to be strings: adding a string and a
number is a fault. Convert the number with `Str(v)`, or build the string with
an f-string, which puts the value of each `{expression}` in the text:

```b3
var name = "world"

print("hello, " + name)
print("n = " + Str(42))
print(f"{name} has {len(name)} letters")
```
```output
hello, world
n = 42
world has 5 letters
```

## Comparison

`==` and `!=` tell whether two strings hold the same bytes. `<`, `<=`, `>` and
`>=` order them byte by byte, so in UTF-8 every uppercase ASCII letter comes
before every lowercase one. A string is never equal to a value of another type,
and ordering it against one is a fault.

```b3
print("apple" < "banana")
print("B" < "a")
print("abc" == "abc")
print("1" == 1)
```
```output
true
true
true
false
```

## Strings do not change

A string is immutable: assigning to an index, as in `s[0] = 65`, is a fault.
The functions of [str] return a new string and leave their argument as it was:

```b3
import "str"

var s = "hello"
var t = str.to_upper(s)

print(s)
print(t)
```
```output
hello
HELLO
```

## As a reader

A string can be given wherever a builtin takes a reader. [str.lines] reads the
lines of one, and [file.write_to] writes one to a file.
